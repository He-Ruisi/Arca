package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/win32"
)

type fakeWindowController struct {
	windows  []win32.RunningWindow
	fg       win32.RunningWindow
	hasFG    bool
	hidden   []uintptr
	restored []uintptr
	topMost  map[uintptr]bool
}

func (f *fakeWindowController) ListVisibleWindows() []win32.RunningWindow { return f.windows }
func (f *fakeWindowController) ForegroundWindow() (win32.RunningWindow, bool) {
	return f.fg, f.hasFG
}
func (f *fakeWindowController) ToggleAlwaysOnTop(hwnd uintptr) (bool, error) {
	if f.topMost == nil {
		f.topMost = make(map[uintptr]bool)
	}
	f.topMost[hwnd] = !f.topMost[hwnd]
	return f.topMost[hwnd], nil
}
func (f *fakeWindowController) HideWindow(hwnd uintptr) error {
	f.hidden = append(f.hidden, hwnd)
	return nil
}
func (f *fakeWindowController) RestoreWindow(hwnd uintptr) error {
	f.restored = append(f.restored, hwnd)
	return nil
}
func (f *fakeWindowController) IsWindowValid(uintptr) bool { return true }

func TestRuntimeService_MatchHideRollbackAndRules(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "runtime-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	wc := &fakeWindowController{
		windows: []win32.RunningWindow{
			{HWND: 0x1234, PID: 42, Title: "Notepad", ExePath: `C:\Windows\System32\notepad.exe`, ProcessName: "notepad.exe"},
		},
		fg:    win32.RunningWindow{HWND: 0x1234, PID: 42, Title: "Notepad", ExePath: `C:\Windows\System32\notepad.exe`},
		hasFG: true,
	}
	svc := NewRuntimeService(wc, nil, st)
	svc.Refresh()

	matched, ok := svc.MatchApp(`C:\Windows\System32\notepad.exe`)
	if !ok || matched.HWND != 0x1234 {
		t.Fatalf("expected notepad match, got ok=%t %+v", ok, matched)
	}

	// Failed handoff must restore the hidden window immediately.
	svc.SetHideToTrayHandler(func(win32.RunningWindow) error { return errors.New("tray failed") })
	if err := svc.HideForegroundToTray(); err == nil {
		t.Fatal("expected handoff error")
	}
	if len(wc.hidden) != 1 || len(wc.restored) != 1 {
		t.Fatalf("expected hide + rollback restore, got hidden=%v restored=%v", wc.hidden, wc.restored)
	}

	top, err := svc.ToggleAlwaysOnTop(0x1234)
	if err != nil || !top {
		t.Fatalf("ToggleAlwaysOnTop = (%t, %v), want (true, nil)", top, err)
	}

	ctx := context.Background()
	if err := svc.SaveRule(ctx, model.WindowRule{ID: "r1", Name: "Rule", MatchProcess: "notepad.exe", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	rules, err := svc.ListRules(ctx)
	if err != nil || len(rules) != 1 {
		t.Fatalf("ListRules = (%v, %v)", rules, err)
	}
}

