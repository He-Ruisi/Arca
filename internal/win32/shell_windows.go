//go:build windows

package win32

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"arca/internal/shellapp"
)

var (
	shell32DLL        = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW = shell32DLL.NewProc("ShellExecuteW")
)

const swShowNormal = 1

// WindowsShellLauncher implements ShellLauncher using Windows ShellExecuteW, Explorer, and Regedit.
type WindowsShellLauncher struct{}

// NewShellLauncher returns a ShellLauncher backed by Win32 Shell APIs.
func NewShellLauncher() ShellLauncher {
	return &WindowsShellLauncher{}
}

// Launch starts exePath with workingDir defaulting to the executable's parent directory.
// URL targets bypass filepath cleaning so schemes such as https:// are preserved verbatim.
func (l *WindowsShellLauncher) Launch(exePath, args, workingDir string, runAsAdmin bool) error {
	trimmed := strings.Trim(strings.TrimSpace(exePath), `"`)
	if trimmed == "" {
		return errors.New("executable path is empty")
	}
	verb := "open"
	if runAsAdmin {
		verb = "runas"
	}
	if isURLTarget(trimmed) {
		return shellExecute(verb, trimmed, strings.TrimSpace(args), "")
	}
	cleanExe := cleanPathValue(trimmed)
	if cleanExe == "" {
		return errors.New("executable path is empty")
	}
	dir := cleanPathValue(workingDir)
	if dir == "" {
		dir = filepath.Dir(cleanExe)
	}
	return shellExecute(verb, cleanExe, strings.TrimSpace(args), dir)
}

func isURLTarget(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	idx := strings.IndexByte(s, ':')
	if idx < 2 {
		return false
	}
	scheme := strings.ToLower(s[:idx])
	for i := 0; i < len(scheme); i++ {
		ch := scheme[i]
		isAlpha := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit && ch != '+' && ch != '-' && ch != '.' {
			return false
		}
	}
	return strings.HasPrefix(s[idx:], "://") ||
		scheme == "mailto" ||
		scheme == "ms-settings"
}

// LaunchUWP activates a Microsoft Store / UWP application by AUMID or shell:AppsFolder path.
func (l *WindowsShellLauncher) LaunchUWP(aumidOrShellPath, args string) error {
	target := strings.TrimSpace(aumidOrShellPath)
	if target == "" {
		return errors.New("UWP application identifier is empty")
	}
	if !shellapp.IsPath(target) {
		target = shellapp.PathPrefix + target
	}
	_, err := shellapp.Activate(target, args)
	return err
}

// OpenFileLocation opens Windows Explorer and selects path (or opens the folder if path is a directory).
func (l *WindowsShellLauncher) OpenFileLocation(path string) error {
	clean := cleanPathValue(path)
	if clean == "" {
		return errors.New("location path is empty")
	}
	info, err := os.Stat(clean)
	if err != nil {
		parent := filepath.Dir(clean)
		if pInfo, pErr := os.Stat(parent); pErr == nil && pInfo.IsDir() {
			cmd := exec.Command("explorer.exe")
			cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`explorer.exe "%s"`, parent)}
			return cmd.Start()
		}
		return err
	}
	cmd := exec.Command("explorer.exe")
	if info.IsDir() {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`explorer.exe "%s"`, clean)}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`explorer.exe /select,"%s"`, clean)}
	}
	return cmd.Start()
}

// JumpToRegistryKey sets Regedit's LastKey and launches regedit.exe elevated.
func (l *WindowsShellLauncher) JumpToRegistryKey(regKeyPath string) error {
	target := strings.TrimSpace(regKeyPath)
	if target == "" {
		return errors.New("registry key path is empty")
	}
	key, _, err := registry.CreateKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Applets\Regedit`,
		registry.SET_VALUE,
	)
	if err != nil {
		return fmt.Errorf("open regedit LastKey: %w", err)
	}
	if err := key.SetStringValue("LastKey", target); err != nil {
		_ = key.Close()
		return fmt.Errorf("write regedit LastKey: %w", err)
	}
	_ = key.Close()

	return shellExecute("runas", "regedit.exe", "-m", "")
}

func shellExecute(verb, file, args, dir string) error {
	verbPtr, err := syscall.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if args != "" {
		argsPtr, err = syscall.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}
	var dirPtr *uint16
	if dir != "" {
		dirPtr, err = syscall.UTF16PtrFromString(dir)
		if err != nil {
			return err
		}
	}

	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(argsPtr)),
		uintptr(unsafe.Pointer(dirPtr)),
		swShowNormal,
	)
	if ret <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("ShellExecuteW(%s %q) failed (code %d): %w", verb, file, ret, callErr)
		}
		return fmt.Errorf("ShellExecuteW(%s %q) failed (code %d)", verb, file, ret)
	}
	return nil
}

