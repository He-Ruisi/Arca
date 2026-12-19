package win32

import (
	"os"
	"runtime"
	"testing"
)

func TestWindowsWindowController_Smoke(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	wc := NewWindowController()
	windows := wc.ListVisibleWindows()
	selfPID := uint32(os.Getpid())
	for _, w := range windows {
		if w.PID == selfPID {
			t.Fatalf("expected self PID %d to be excluded from visible windows", selfPID)
		}
		if w.Title == "" || w.HWND == 0 {
			t.Fatalf("invalid window entry: %+v", w)
		}
	}
}

