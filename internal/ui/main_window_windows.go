//go:build windows

package ui

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"arca/internal/branding"
	"arca/internal/config"
	"arca/internal/i18n"
	"arca/internal/launcher"
	"arca/internal/nirsoft"
	"arca/internal/service"
	"arca/internal/shellapp"
	"arca/internal/uninstaller"
)

type Callbacks struct {
	OnSave           func(config.Settings)
	OnToggleTrayBox  func(string, bool) error
	OnOpenLogs       func()
	OnCleanupRestore func()
	OnRemoveLogon    func()
	OnLaunchNow      func(config.ManagedAppEntry)
	OnStopNow        func(config.ManagedAppEntry)
	// OnProgramRunning runs on a worker; it must not access UI-owned state.
	OnProgramRunning          func(config.ManagedAppEntry) bool
	OnProgramWindowVisible    func(config.ManagedAppEntry) bool
	OnSetProgramWindowVisible func(config.ManagedAppEntry, bool)
	OnOpenProgramLocation     func(config.ManagedAppEntry)
	OnCheckUpdate             func()
	OnOpenRepository          func()
	OnExit                    func()
	OnRunSilently             func()
	OnHideToTray              func()
	Catalog                   *service.CatalogService
	Workbench                 *service.WorkbenchService
	Runtime                   *service.RuntimeService
	NirSoft                   *nirsoft.Service
	Launcher                  *launcher.Service
	Uninstaller               *uninstaller.Service
}

// MainWindow owns the mygo desktop and an invisible owner for the existing
// native tray icons. Only mygo renders controls; the tray owner exists even
// before the first settings window and has no fonts, file icons or renderer.
type MainWindow struct {
	mw                *walk.MainWindow
	settings          config.Settings
	callbacks         Callbacks
	desktop           desktopState
	launchNowBusy     map[string]bool
	programWindowBusy map[string]bool
	programStatuses   map[string]*programStatus
	checkingUpdate    bool
	allowClose        bool
	closing           atomic.Bool // suppress worker dialogs as soon as exit is requested
	starting          []func()
	queueMu           sync.Mutex
	queue             []func()
	disposed          bool
	iconsCancel       context.CancelFunc
}

// Keep the existing default/target window size for layout tests and large
// screens, while scaling down gracefully on smaller displays or high DPI.
const (
	mainWindowMinWidth    = 1200
	mainWindowMinHeight   = 850
	mainWindowFloorWidth  = 860
	mainWindowFloorHeight = 560
)

// computeAdaptiveWindowSize computes initial and minimum client sizes that fit
// comfortably inside the target display work area.
func computeAdaptiveWindowSize(workW, workH int) (initW, initH, minW, minH int) {
	if workW <= 0 || workH <= 0 {
		return mainWindowMinWidth, mainWindowMinHeight, mainWindowMinWidth, mainWindowMinHeight
	}
	maxW := max(1, int(float64(workW)*0.90))
	maxH := max(1, int(float64(workH)*0.88))

	initW = min(mainWindowMinWidth, maxW)
	floorW := mainWindowFloorWidth
	if workW > 24 {
		floorW = min(mainWindowFloorWidth, workW-24)
	} else {
		floorW = workW
	}
	if initW < floorW {
		initW = floorW
	}
	initW = min(initW, workW)

	initH = min(mainWindowMinHeight, maxH)
	floorH := mainWindowFloorHeight
	if workH > 48 {
		floorH = min(mainWindowFloorHeight, workH-48)
	} else {
		floorH = workH
	}
	if initH < floorH {
		initH = floorH
	}
	initH = min(initH, workH)

	minW = min(initW, max(min(mainWindowFloorWidth, initW), int(float64(workW)*0.68)))
	minH = min(initH, max(min(mainWindowFloorHeight, initH), int(float64(workH)*0.68)))
	return initW, initH, minW, minH
}

const dispatchMessage = win.WM_APP + 0x51

var dispatcherWindows sync.Map
var commonControls = windows.NewLazySystemDLL("comctl32.dll")
var defSubclass = commonControls.NewProc("DefSubclassProc")
var setSubclass = commonControls.NewProc("SetWindowSubclass")
var dispatchProc = syscall.NewCallback(func(hwnd win.HWND, message uint32, wParam, lParam, subclassID, refData uintptr) uintptr {
	if message == dispatchMessage {
		if value, ok := dispatcherWindows.Load(hwnd); ok {
			value.(*MainWindow).drain()
		}
		return 0
	}
	result, _, _ := defSubclass.Call(uintptr(hwnd), uintptr(message), wParam, lParam)
	return result
})

func NewBackgroundWindow(initial config.Settings, callbacks Callbacks) (*MainWindow, error) {
	return NewMainWindow(initial, callbacks)
}
func NewMainWindow(initial config.Settings, callbacks Callbacks) (*MainWindow, error) {
	w := &MainWindow{settings: initial, callbacks: callbacks}
	w.settings.ManagedApps = append([]config.ManagedAppEntry(nil), initial.ManagedApps...)
	return w, nil
}

// Mygo must initialize common controls before any tray-owner window exists.
// Sharing its activation context also avoids two frameworks owning nested
// application-wide initialization lifetimes.
func (w *MainWindow) initOwner() error {
	owner, err := walk.NewMainWindow()
	if err != nil {
		return err
	}
	w.queueMu.Lock()
	w.mw = owner
	w.queueMu.Unlock()
	dispatcherWindows.Store(owner.Handle(), w)
	if ok, _, _ := setSubclass.Call(uintptr(owner.Handle()), dispatchProc, dispatchMessage, 0); ok == 0 {
		dispatcherWindows.Delete(owner.Handle())
		owner.Dispose()
		return fmt.Errorf("install main-thread dispatcher")
	}
	owner.SetTitle("Arca tray owner")
	return nil
}

// Synchronize is asynchronous even on the UI thread. Native menus must finish
// dispatching before callbacks destroy an icon or its owner. One message
// drains a batch; background work never needs a polling timer to wake the UI.
func (w *MainWindow) Synchronize(f func()) {
	w.queueMu.Lock()
	if w.disposed {
		w.queueMu.Unlock()
		return
	}
	first := len(w.queue) == 0
	w.queue = append(w.queue, f)
	var hwnd win.HWND
	if w.mw != nil {
		hwnd = w.mw.Handle()
	}
	w.queueMu.Unlock()
	if first && hwnd != 0 {
		win.PostMessage(hwnd, dispatchMessage, 0, 0)
	}
}

func (w *MainWindow) synchronize(f func()) { w.Synchronize(f) }
func (w *MainWindow) drain() {
	w.queueMu.Lock()
	pending := w.queue
	w.queue = nil
	w.queueMu.Unlock()
	for _, f := range pending {
		f()
	}
	if w.desktop.window != nil {
		w.desktop.window.Invalidate()
	}
}
func (w *MainWindow) OnStarting(f func()) { w.starting = append(w.starting, f) }

func (w *MainWindow) Run() int {
	defer func() {
		if w.iconsCancel != nil {
			w.iconsCancel()
		}
		w.queueMu.Lock()
		w.disposed = true
		w.queue = nil
		w.queueMu.Unlock()
		if w.mw != nil {
			dispatcherWindows.Delete(w.mw.Handle())
			w.mw.Dispose()
		}
	}()
	// Keep the exact OS build and renderer choice beside library diagnostics;
	// a title-bar-only screenshot cannot identify either compatibility path.
	osVersion := windows.RtlGetVersion()
	// This mostly-static utility is faster and smaller with mygo's dirty-rect
	// CPU renderer, but that path draws a blank client area on Windows 10
	// (issues #5 and #6), so only Windows 11 asks for it. An explicit MYGO_GPU
	// from the environment still wins on every build.
	renderer, err := configureRenderer(osVersion.BuildNumber, os.LookupEnv, os.Setenv)
	if err != nil {
		log.Printf("configure native renderer: %v", err)
		return 1
	}
	log.Printf("desktop: Windows=%d.%d.%d arch=%s MYGO_GPU=%q", osVersion.MajorVersion, osVersion.MinorVersion, osVersion.BuildNumber, runtime.GOARCH, renderer)
	mygo.App.SetName("Arca")
	// Use the same data directory for installed and portable copies. MyGo's
	// window state keeps normal bounds separately from maximize/minimize state.
	dataDir, err := config.AppDirWithError()
	if err == nil {
		err = os.MkdirAll(dataDir, 0o755)
	}
	if err != nil {
		log.Printf("window state directory: %v", err)
		return 1
	}
	mygo.App.SetPath(mygo.PathUserData, dataDir)
	mygo.App.OnWindowAllClosed(func() {})
	var initErr error
	mygo.App.WhenReady(func() {
		if initErr = w.initOwner(); initErr != nil {
			mygo.App.Quit()
			return
		}
		for _, f := range w.starting {
			f()
		}
		w.starting = nil
		win.PostMessage(w.mw.Handle(), dispatchMessage, 0, 0)
	})
	if err := mygo.App.Run(); err != nil {
		log.Printf("desktop: %v", err)
		return 1
	}
	if initErr != nil {
		log.Printf("tray owner: %v", initErr)
		return 1
	}
	return 0
}

func (w *MainWindow) ShowMainWindow() {
	w.Synchronize(func() {
		if w.closing.Load() {
			return
		}
		if w.desktop.window == nil {
			// Releasing the whole surface when hidden keeps GPU and text
			// caches out of the long-lived, background-only tray session.
			w.desktop.pageTab = pageWorkbench
			primaryWork := mygo.Screen.PrimaryDisplay().WorkArea
			initW, initH, minW, minH := computeAdaptiveWindowSize(primaryWork.Width, primaryWork.Height)
			w.desktop.window = mygo.NewWindow(mygo.WindowOptions{
				Title:             i18n.For(w.settings.Language).WindowTitle,
				Width:             initW,
				Height:            initH,
				UseContentSize:    true,
				TitleBarStyle:     mygo.TitleBarHidden,
				TitleBarHeight:    windowTitleBarHeight,
				HideWindowButtons: true,
				StateKey:          "main",
				Hidden:            true,
				Content:           native.View(w.nativeView),
			})
			window := w.desktop.window
			// Minimum size includes the current Windows title bar and borders;
			// the layout's measurements describe only the client area.
			bounds, content := window.Bounds(), window.ContentBounds()
			frameW := max(0, bounds.Width-content.Width)
			frameH := max(0, bounds.Height-content.Height)
			display := mygo.Screen.DisplayMatching(bounds)
			work := display.WorkArea
			if work.Width <= 0 || work.Height <= 0 {
				work = primaryWork
			}
			if work.Width > 0 && work.Height > 0 {
				_, _, minW, minH = computeAdaptiveWindowSize(max(1, work.Width-frameW), max(1, work.Height-frameH))
			}
			window.SetMinimumSize(minW+frameW, minH+frameH)
			if !window.IsMaximized() {
				maxAllowedW, maxAllowedH := content.Width, content.Height
				if work.Width > 0 && work.Height > 0 {
					maxAllowedW = max(minW, work.Width-frameW)
					maxAllowedH = max(minH, work.Height-frameH)
				}
				targetW := min(max(minW, content.Width), maxAllowedW)
				targetH := min(max(minH, content.Height), maxAllowedH)
				if targetW != content.Width || targetH != content.Height {
					window.SetContentSize(targetW, targetH)
					bounds = window.Bounds()
				}
				if work.Width > 0 && work.Height > 0 &&
					(bounds.X < work.X || bounds.Y < work.Y ||
						bounds.X+bounds.Width > work.X+work.Width ||
						bounds.Y+bounds.Height > work.Y+work.Height) {
					window.Center()
				}
			}
			if icon, err := branding.AppIcon(); err == nil {
				hwnd := win.HWND(window.NativeHandle())
				if err = w.mw.SetIcon(icon); err == nil {
					win.SendMessage(hwnd, win.WM_SETICON, 1, win.SendMessage(w.mw.Handle(), win.WM_GETICON, 1, 0))
					win.SendMessage(hwnd, win.WM_SETICON, 0, win.SendMessage(w.mw.Handle(), win.WM_GETICON, 0, 0))
				}
			}
			window.OnClose(func(e *mygo.CloseEvent) {
				if w.allowClose {
					return
				}
				e.PreventDefault()
				w.Synchronize(func() {
					w.HideMainWindow()
					if w.callbacks.OnHideToTray != nil {
						w.callbacks.OnHideToTray()
					}
				})
			})
			w.loadNativeIcons()
		}
		w.desktop.window.Show()
		// Windows may apply the launcher's STARTF_USESHOWWINDOW/SW_HIDE to
		// the first Show call. An explicit request to open the UI must still
		// show it; newer MyGo Restore only affects minimized windows.
		if !w.desktop.window.IsVisible() {
			w.desktop.window.Show()
		}
		w.desktop.window.Restore()
		w.desktop.window.Focus()
	})
}

func (w *MainWindow) HideMainWindow() {
	w.commitNativeEdits()
	w.programStatuses = nil
	if w.iconsCancel != nil {
		w.iconsCancel()
		w.iconsCancel = nil
	}
	if window := w.desktop.window; window != nil {
		first, _ := w.desktop.list.Visible()
		w.desktop.window = nil
		window.Destroy()
		w.desktop.icons = nil
		w.clearCatalogIcons()
		w.clearWorkbenchIcons()
		w.clearNirSoftIcons()
		w.desktop.numberCommits = nil
		w.desktop.frameNumberCommits = nil
		w.desktop.frameBlurCommits = nil
		w.desktop.exitPressed = false
		w.resetNativeList(first)
	}
}

func (w *MainWindow) RequestExplicitClose() {
	// Worker errors may already be queued ahead of the close callback.
	// Publish the terminal state now, not when that callback finally runs.
	if !w.closing.CompareAndSwap(false, true) {
		return
	}
	w.Synchronize(func() {
		w.allowClose = true
		if w.desktop.window != nil {
			w.desktop.window.Destroy()
			w.desktop.window = nil
		}
		// Persist valid pending values after dismissing the window. An error
		// cannot reopen a dialog, and the app deadline bounds a stalled save.
		w.commitNativeEdits()
		mygo.App.Quit()
	})
}

// Native is exclusively the never-shown owner of native tray menus/icons.
func (w *MainWindow) Native() *walk.MainWindow { return w.mw }
func (w *MainWindow) IsVisible() bool {
	return w.desktop.window != nil && w.desktop.window.IsVisible()
}
func (w *MainWindow) SetEnabled(on bool) {
	if w.desktop.window != nil {
		win.EnableWindow(win.HWND(w.desktop.window.NativeHandle()), on)
	}
}
func (w *MainWindow) Settings() config.Settings {
	s := w.settings
	s.ManagedApps = append([]config.ManagedAppEntry(nil), s.ManagedApps...)
	return s
}
func (w *MainWindow) save() {
	if w.callbacks.OnSave != nil {
		w.callbacks.OnSave(w.Settings())
	}
}
func (w *MainWindow) TurnOffRunAtLogon() {
	if w.settings.RunAtLogon {
		w.settings.RunAtLogon = false
		w.save()
	}
}
func (w *MainWindow) SetCollectedTrayIcon(id string, on bool) {
	for i := range w.settings.ManagedApps {
		if w.settings.ManagedApps[i].ID == id {
			w.settings.ManagedApps[i].CollectTrayIcon = on
			break
		}
	}
}
func (w *MainWindow) SetLanguage(language string) {
	w.Synchronize(func() {
		w.settings.Language = string(i18n.Resolve(language))
		if w.desktop.window != nil {
			w.desktop.window.SetTitle(i18n.For(language).WindowTitle)
		}
	})
}

// FinishLaunchNow releases the initiating program even if selection or row
// order changed while it was starting. Autorun never owns this button state.
func (w *MainWindow) FinishLaunchNow(id string) {
	w.Synchronize(func() {
		delete(w.launchNowBusy, id)
		delete(w.programStatuses, id)
	})
}

func (w *MainWindow) FinishStopNow(id string) {
	w.FinishLaunchNow(id)
}

// FinishProgramWindow restores only the initiating program's window action.
func (w *MainWindow) FinishProgramWindow(id string) {
	w.Synchronize(func() { delete(w.programWindowBusy, id) })
}

func (w *MainWindow) SetCheckUpdateBusy(busy bool) { w.Synchronize(func() { w.checkingUpdate = busy }) }

func (w *MainWindow) ShowInfo(title, body string)  { w.showMessage(title, body, mygo.MessageInfo) }
func (w *MainWindow) ShowError(title, body string) { w.showMessage(title, body, mygo.MessageError) }
func (w *MainWindow) showMessage(title, body string, kind mygo.MessageType) {
	w.Synchronize(func() {
		if w.closing.Load() {
			log.Printf("dialog suppressed during shutdown: %s: %s", title, body)
			return
		}
		if _, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.desktop.window, Title: title, Message: body, Type: kind}); err != nil {
			log.Printf("show dialog: %v", err)
		}
	})
}
func (w *MainWindow) Confirm(title, body string) bool {
	if w.closing.Load() {
		return false
	}
	yes, no := "是", "否"
	if w.settings.Language == "en-US" {
		yes, no = "Yes", "No"
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.desktop.window, Title: title, Message: body, Type: mygo.MessageQuestion, Buttons: []string{yes, no}, DefaultButton: 1, CancelButton: 1})
	if err != nil {
		log.Printf("show confirmation: %v", err)
		return false
	}
	return result.Button == 0
}
func (w *MainWindow) ConfirmContext(ctx context.Context, title, body string) bool {
	if w.closing.Load() {
		return false
	}
	answer := make(chan bool, 1)
	w.Synchronize(func() {
		if ctx.Err() == nil {
			answer <- w.Confirm(title, body)
		}
	})
	select {
	case yes := <-answer:
		return yes
	case <-ctx.Done():
		return false
	}
}

// File icon loading belongs to a worker, never the render function. One small
// bitmap per path is shared by visible rows and dropped with the desktop.
func (w *MainWindow) loadNativeIcons() {
	if w.iconsCancel != nil {
		w.iconsCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.iconsCancel = cancel
	window := w.desktop.window
	paths := make([]string, 0, len(w.settings.ManagedApps))
	icons := make(map[string]*native.Bitmap)
	for _, entry := range w.settings.ManagedApps {
		paths = append(paths, entry.ExePath)
		if icon := w.desktop.icons[entry.ExePath]; icon != nil {
			icons[entry.ExePath] = icon
		}
	}
	go func() {
		for _, path := range paths {
			if ctx.Err() != nil {
				return
			}
			if _, ok := icons[path]; ok {
				continue
			}
			icon, err := shellapp.Icon(path, 64)
			if err != nil {
				log.Printf("read program icon %q: %v", path, err)
				continue
			}
			icons[path] = native.NewBitmap(icon)
		}
		w.Synchronize(func() {
			defer cancel()
			if w.desktop.window == window && ctx.Err() == nil {
				w.desktop.icons = icons
			}
		})
	}()
}
