//go:build windows

package win32

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32DLL                    = windows.NewLazySystemDLL("kernel32.dll")
	procCreateJobObjectW           = kernel32DLL.NewProc("CreateJobObjectW")
	procAssignProcessToJobObject   = kernel32DLL.NewProc("AssignProcessToJobObject")
	procQueryInformationJobObject  = kernel32DLL.NewProc("QueryInformationJobObject")
	procShellExecuteExW            = shell32DLL.NewProc("ShellExecuteExW")
	procQueryFullProcessImageNameW = kernel32DLL.NewProc("QueryFullProcessImageNameW")
)

const (
	jobObjectBasicAccountingInformation = 1
	seeMaskNoCloseProcess               = 0x00000040
	errorElevationRequired              = syscall.Errno(740)
)

type jobBasicAccountingInfo struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

// WindowsUninstallRunner implements UninstallRunner using Win32 Job Objects and Toolhelp32.
type WindowsUninstallRunner struct{}

// NewUninstallRunner returns an UninstallRunner backed by Win32 APIs.
func NewUninstallRunner() UninstallRunner {
	return &WindowsUninstallRunner{}
}

// RunAndTrackProcessTree starts the uninstaller inside a Win32 Job Object and waits until
// the root process and all spawned child uninstaller processes exit.
func (r *WindowsUninstallRunner) RunAndTrackProcessTree(ctx context.Context, exePath, args string, elevate bool) error {
	cleanExe := cleanPathValue(exePath)
	if cleanExe == "" {
		return errors.New("uninstaller path is empty")
	}

	jobHandle, _, jobErr := procCreateJobObjectW.Call(0, 0)
	if jobHandle == 0 {
		return fmt.Errorf("create job object: %w", jobErr)
	}
	job := windows.Handle(jobHandle)
	defer func() { _ = windows.CloseHandle(job) }()

	if !elevate {
		err := runWithCreateProcessAndJob(ctx, job, cleanExe, args)
		if err == nil {
			return nil
		}
		if !errors.Is(err, errorElevationRequired) {
			return err
		}
	}

	return runWithShellExecuteAndJob(ctx, job, cleanExe, args)
}

func runWithCreateProcessAndJob(ctx context.Context, job windows.Handle, exePath, args string) error {
	cmdLine := fmt.Sprintf(`"%s"`, exePath)
	if strings.TrimSpace(args) != "" {
		cmdLine += " " + strings.TrimSpace(args)
	}
	cmdPtr, err := syscall.UTF16PtrFromString(cmdLine)
	if err != nil {
		return err
	}
	dirPtr, err := syscall.UTF16PtrFromString(filepath.Dir(exePath))
	if err != nil {
		return err
	}

	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation

	err = windows.CreateProcess(
		nil,
		cmdPtr,
		nil,
		nil,
		false,
		windows.CREATE_SUSPENDED,
		nil,
		dirPtr,
		&si,
		&pi,
	)
	if err != nil {
		return err
	}
	defer func() {
		_ = windows.CloseHandle(pi.Thread)
		_ = windows.CloseHandle(pi.Process)
	}()

	_, _, _ = procAssignProcessToJobObject.Call(uintptr(job), uintptr(pi.Process))
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		return err
	}

	return waitForJobAndProcess(ctx, job, pi.Process)
}

func runWithShellExecuteAndJob(ctx context.Context, job windows.Handle, exePath, args string) error {
	verbPtr, _ := syscall.UTF16PtrFromString("runas")
	filePtr, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if strings.TrimSpace(args) != "" {
		argsPtr, err = syscall.UTF16PtrFromString(strings.TrimSpace(args))
		if err != nil {
			return err
		}
	}
	dirPtr, _ := syscall.UTF16PtrFromString(filepath.Dir(exePath))

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verbPtr,
		lpFile:       filePtr,
		lpParameters: argsPtr,
		lpDirectory:  dirPtr,
		nShow:        swShowNormal,
	}
	ok, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if ok == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("ShellExecuteExW(%q) failed: %w", exePath, callErr)
		}
		return fmt.Errorf("ShellExecuteExW(%q) failed", exePath)
	}
	if sei.hProcess == 0 {
		return nil
	}
	defer func() { _ = windows.CloseHandle(sei.hProcess) }()

	// Best effort: attach elevated process to Job Object so child trees are tracked too.
	_, _, _ = procAssignProcessToJobObject.Call(uintptr(job), uintptr(sei.hProcess))
	return waitForJobAndProcess(ctx, job, sei.hProcess)
}

func waitForJobAndProcess(ctx context.Context, job, proc windows.Handle) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		event, err := windows.WaitForSingleObject(proc, 200)
		if err == nil && event == windows.WAIT_OBJECT_0 {
			break
		}
	}

	// Wait until any descendant processes attached to the Job Object also finish.
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var info jobBasicAccountingInfo
		ok, _, _ := procQueryInformationJobObject.Call(
			uintptr(job),
			jobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&info)),
			unsafe.Sizeof(info),
			0,
		)
		if ok == 0 || info.ActiveProcesses == 0 {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// UninstallUWP removes a packaged Microsoft Store app using PowerShell Remove-AppxPackage.
func (r *WindowsUninstallRunner) UninstallUWP(ctx context.Context, packageFullName string) error {
	pkg := strings.TrimSpace(packageFullName)
	if pkg == "" {
		return errors.New("UWP PackageFullName is empty")
	}
	escaped := strings.ReplaceAll(pkg, "'", "''")
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden",
		"-Command", fmt.Sprintf("Remove-AppxPackage -Package '%s'", escaped),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("Remove-AppxPackage failed: %s: %w", msg, err)
		}
		return err
	}
	return nil
}

// TerminateProcessesInDir terminates running processes whose executable resides inside dir.
func (r *WindowsUninstallRunner) TerminateProcessesInDir(dir string) (int, error) {
	cleanDir := cleanPathValue(dir)
	if cleanDir == "" || IsUnsafeRootDir(cleanDir) {
		return 0, errors.New("refusing to terminate processes in unsafe or empty directory")
	}
	absDir, err := filepath.Abs(cleanDir)
	if err != nil {
		return 0, err
	}
	prefix := strings.ToLower(strings.TrimRight(absDir, `\/`)) + `\`

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(snap) }()

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return 0, err
	}

	selfPID := uint32(os.Getpid())
	terminated := 0
	for {
		if entry.ProcessID != 0 && entry.ProcessID != selfPID {
			if exePath := queryProcessImagePath(entry.ProcessID); exePath != "" {
				if strings.HasPrefix(strings.ToLower(exePath), prefix) {
					h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, entry.ProcessID)
					if err == nil {
						if windows.TerminateProcess(h, 1) == nil {
							terminated++
						}
						_ = windows.CloseHandle(h)
					}
				}
			}
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return terminated, nil
}

func queryProcessImagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(h) }()

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	ok, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(h),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 || size == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// RegistryKeyExists checks whether a full HKEY_* registry key path exists.
func (r *WindowsUninstallRunner) RegistryKeyExists(fullKeyPath string) bool {
	root, subPath, access, ok := splitRegistryKeyPath(fullKeyPath)
	if !ok {
		return false
	}
	k, err := registry.OpenKey(root, subPath, access|registry.READ)
	if err != nil {
		return false
	}
	_ = k.Close()
	return true
}

// DeleteRegistryKey recursively deletes a specific application registry key, refusing protected roots.
func (r *WindowsUninstallRunner) DeleteRegistryKey(fullKeyPath string) error {
	root, subPath, access, ok := splitRegistryKeyPath(fullKeyPath)
	if !ok {
		return fmt.Errorf("invalid or protected registry key path: %s", fullKeyPath)
	}
	return deleteRegistryTree(root, subPath, access)
}

func deleteRegistryTree(root registry.Key, subPath string, access uint32) error {
	k, err := registry.OpenKey(root, subPath, access|registry.READ|registry.WRITE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	children, err := k.ReadSubKeyNames(-1)
	_ = k.Close()
	if err == nil {
		for _, child := range children {
			if err := deleteRegistryTree(root, subPath+`\`+child, access); err != nil {
				return err
			}
		}
	}
	err = registry.DeleteKey(root, subPath)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func splitRegistryKeyPath(full string) (registry.Key, string, uint32, bool) {
	trimmed := strings.TrimSpace(full)
	idx := strings.IndexByte(trimmed, '\\')
	if idx <= 0 {
		return 0, "", 0, false
	}
	hive := strings.ToUpper(trimmed[:idx])
	sub := strings.Trim(trimmed[idx+1:], `\`)
	parts := strings.Split(sub, `\`)
	// Refuse deleting top-level Software / Software\Microsoft etc.
	if len(parts) < 2 {
		return 0, "", 0, false
	}
	lowerSub := strings.ToLower(sub)
	if lowerSub == "software" || lowerSub == `software\microsoft` || lowerSub == `software\wow6432node` || lowerSub == `software\microsoft\windows\currentversion\uninstall` {
		return 0, "", 0, false
	}

	var root registry.Key
	var access uint32
	switch hive {
	case "HKEY_LOCAL_MACHINE", "HKLM":
		root = registry.LOCAL_MACHINE
		if strings.Contains(lowerSub, `wow6432node\`) {
			access = registry.WOW64_32KEY
		} else {
			access = registry.WOW64_64KEY
		}
	case "HKEY_CURRENT_USER", "HKCU":
		root = registry.CURRENT_USER
	default:
		return 0, "", 0, false
	}
	return root, sub, access, true
}

