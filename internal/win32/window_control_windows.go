//go:build windows

package win32

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32DLL                  = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows            = user32DLL.NewProc("EnumWindows")
	procIsWindowVisible        = user32DLL.NewProc("IsWindowVisible")
	procIsWindow               = user32DLL.NewProc("IsWindow")
	procGetWindowTextLengthW   = user32DLL.NewProc("GetWindowTextLengthW")
	procGetWindowTextW         = user32DLL.NewProc("GetWindowTextW")
	procGetClassNameW          = user32DLL.NewProc("GetClassNameW")
	procGetWindowThreadProcess = user32DLL.NewProc("GetWindowThreadProcessId")
	procGetWindow              = user32DLL.NewProc("GetWindow")
	procGetWindowLongPtrW      = user32DLL.NewProc("GetWindowLongPtrW")
	procGetForegroundWindow    = user32DLL.NewProc("GetForegroundWindow")
	procSetWindowPos           = user32DLL.NewProc("SetWindowPos")
	procShowWindow             = user32DLL.NewProc("ShowWindow")
	procSetForegroundWindow    = user32DLL.NewProc("SetForegroundWindow")
)

const (
	gwOwner        = 4
	wsExToolWindow = 0x00000080
	wsExTopMost    = 0x00000008
	swHide         = 0
	swRestore      = 9
	swpNoSize      = 0x0001
	swpNoMove      = 0x0002
	swpNoActivate  = 0x0010
)

var (
	gwlExStyle = int32(-20)

	enumWinMu      sync.Mutex
	enumWinHandles []uintptr
	enumWinCB      = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		enumWinHandles = append(enumWinHandles, hwnd)
		return 1
	})
)

var ignoredShellClasses = map[string]bool{
	"Progman":                     true,
	"WorkerW":                     true,
	"Shell_TrayWnd":               true,
	"Shell_SecondaryTrayWnd":      true,
	"Windows.UI.Core.CoreWindow":  true,
	"ApplicationFrameWindow":      false, // UWP hosts real apps inside ApplicationFrameWindow
}

// WindowsWindowController implements WindowController via Win32 user32 APIs.
type WindowsWindowController struct{}

// NewWindowController returns a WindowController backed by Win32 user32.dll.
func NewWindowController() WindowController {
	return &WindowsWindowController{}
}

// ListVisibleWindows returns visible top-level desktop windows excluding shell noise and Arca itself.
func (c *WindowsWindowController) ListVisibleWindows() []RunningWindow {
	enumWinMu.Lock()
	enumWinHandles = enumWinHandles[:0]
	_, _, _ = procEnumWindows.Call(enumWinCB, 0)
	handles := append([]uintptr(nil), enumWinHandles...)
	enumWinMu.Unlock()

	selfPID := uint32(os.Getpid())
	procCache := make(map[uint32]string)
	out := make([]RunningWindow, 0, len(handles))

	for _, hwnd := range handles {
		rw, ok := inspectTopLevelWindow(hwnd, selfPID, procCache)
		if ok {
			out = append(out, rw)
		}
	}
	return out
}

// ForegroundWindow returns the active foreground window if it is a controllable non-Arca window.
func (c *WindowsWindowController) ForegroundWindow() (RunningWindow, bool) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return RunningWindow{}, false
	}
	selfPID := uint32(os.Getpid())
	procCache := make(map[uint32]string)
	return inspectTopLevelWindow(hwnd, selfPID, procCache)
}

// ToggleAlwaysOnTop toggles WS_EX_TOPMOST on hwnd and returns the new topmost state.
func (c *WindowsWindowController) ToggleAlwaysOnTop(hwnd uintptr) (bool, error) {
	if !c.IsWindowValid(hwnd) {
		return false, errors.New("window handle is no longer valid")
	}
	topMost := isWindowTopMost(hwnd)
	insertAfter := ^uintptr(0) // HWND_TOPMOST (-1)
	wantTop := true
	if topMost {
		insertAfter = ^uintptr(1) // HWND_NOTOPMOST (-2)
		wantTop = false
	}
	ok, _, err := procSetWindowPos.Call(
		hwnd,
		insertAfter,
		0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate,
	)
	if ok == 0 {
		return topMost, err
	}
	return wantTop, nil
}

// HideWindow hides hwnd from screen and taskbar.
func (c *WindowsWindowController) HideWindow(hwnd uintptr) error {
	if !c.IsWindowValid(hwnd) {
		return errors.New("window handle is no longer valid")
	}
	_, _, _ = procShowWindow.Call(hwnd, swHide)
	return nil
}

// RestoreWindow restores and focuses hwnd.
func (c *WindowsWindowController) RestoreWindow(hwnd uintptr) error {
	if !c.IsWindowValid(hwnd) {
		return errors.New("window handle is no longer valid")
	}
	_, _, _ = procShowWindow.Call(hwnd, swRestore)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	return nil
}

// IsWindowValid reports whether hwnd still refers to a live window.
func (c *WindowsWindowController) IsWindowValid(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	ret, _, _ := procIsWindow.Call(hwnd)
	return ret != 0
}

func inspectTopLevelWindow(hwnd uintptr, selfPID uint32, procCache map[uint32]string) (RunningWindow, bool) {
	if hwnd == 0 {
		return RunningWindow{}, false
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return RunningWindow{}, false
	}
	owner, _, _ := procGetWindow.Call(hwnd, gwOwner)
	if owner != 0 {
		return RunningWindow{}, false
	}
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(gwlExStyle))
	if exStyle&wsExToolWindow != 0 {
		return RunningWindow{}, false
	}
	className := readWindowClass(hwnd)
	if skip, known := ignoredShellClasses[className]; known && skip {
		return RunningWindow{}, false
	}
	title := readWindowTitle(hwnd)
	if title == "" {
		return RunningWindow{}, false
	}

	var pid uint32
	_, _, _ = procGetWindowThreadProcess.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == selfPID {
		return RunningWindow{}, false
	}

	exePath, cached := procCache[pid]
	if !cached {
		exePath = queryProcessImagePath(pid)
		procCache[pid] = exePath
	}
	procName := ""
	if exePath != "" {
		procName = filepath.Base(exePath)
	}
	if strings.EqualFold(procName, "TextInputHost.exe") {
		return RunningWindow{}, false
	}

	return RunningWindow{
		HWND:        hwnd,
		PID:         pid,
		Title:       title,
		ExePath:     exePath,
		ProcessName: procName,
		AlwaysOnTop: exStyle&wsExTopMost != 0,
	}, true
}

func isWindowTopMost(hwnd uintptr) bool {
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(gwlExStyle))
	return exStyle&wsExTopMost != 0
}

func readWindowTitle(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 || length > 512 {
		return ""
	}
	buf := make([]uint16, length+1)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buf[:n]))
}

func readWindowClass(hwnd uintptr) string {
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

