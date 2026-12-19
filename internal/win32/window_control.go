package win32

// RunningWindow describes a visible top-level application window.
type RunningWindow struct {
	HWND        uintptr
	PID         uint32
	Title       string
	ExePath     string
	ProcessName string
	AlwaysOnTop bool
}

// WindowController enumerates and controls live Windows desktop windows.
type WindowController interface {
	ListVisibleWindows() []RunningWindow
	ForegroundWindow() (RunningWindow, bool)
	ToggleAlwaysOnTop(hwnd uintptr) (bool, error)
	HideWindow(hwnd uintptr) error
	RestoreWindow(hwnd uintptr) error
	IsWindowValid(hwnd uintptr) bool
}

