package win32

import (
	"context"
	"path/filepath"
	"strings"
)

// UninstallRunner executes uninstallers with process-tree tracking and cleans registry keys.
type UninstallRunner interface {
	RunAndTrackProcessTree(ctx context.Context, exePath, args string, elevate bool) error
	UninstallUWP(ctx context.Context, packageFullName string) error
	TerminateProcessesInDir(dir string) (int, error)
	DeleteRegistryKey(fullKeyPath string) error
	RegistryKeyExists(fullKeyPath string) bool
}

// ParseUninstallCommand splits an UninstallString into executable path and arguments,
// automatically rewriting MSI install invocations (/I) into uninstall (/X).
func ParseUninstallCommand(raw string) (exe string, args string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ""
	}
	s = expandWindowsEnvVars(s)

	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			exe = strings.TrimSpace(s[1 : 1+end])
			args = strings.TrimSpace(s[2+end:])
		} else {
			exe = strings.Trim(s, `"`)
		}
	} else {
		lower := strings.ToLower(s)
		if exeIdx := strings.Index(lower, ".exe "); exeIdx >= 0 {
			exe = strings.TrimSpace(s[:exeIdx+4])
			args = strings.TrimSpace(s[exeIdx+5:])
		} else if exeIdx := strings.Index(lower, ".exe"); exeIdx >= 0 && exeIdx+4 == len(lower) {
			exe = s
		} else if sp := strings.IndexByte(s, ' '); sp > 0 {
			exe = strings.TrimSpace(s[:sp])
			args = strings.TrimSpace(s[sp+1:])
		} else {
			exe = s
		}
	}

	if exe != "" {
		exe = filepath.Clean(exe)
	}
	if strings.EqualFold(filepath.Base(exe), "msiexec.exe") && args != "" {
		args = rewriteMSIInstallFlag(args)
	}
	return exe, args
}

func rewriteMSIInstallFlag(args string) string {
	// Convert `/I{GUID}` or `/i {GUID}` to `/X{GUID}`
	fields := strings.Fields(args)
	for i, f := range fields {
		lower := strings.ToLower(f)
		if lower == "/i" || lower == "-i" {
			fields[i] = "/X"
		} else if strings.HasPrefix(lower, "/i{") || strings.HasPrefix(lower, "-i{") {
			fields[i] = "/X" + f[2:]
		}
	}
	return strings.Join(fields, " ")
}

