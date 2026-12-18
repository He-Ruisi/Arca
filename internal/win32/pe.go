package win32

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// PEVersionInfo holds version resource strings embedded in a Windows PE executable.
type PEVersionInfo struct {
	FileDescription string
	ProductName     string
	FileVersion     string
	CompanyName     string
}

// PEInspector reads version metadata from PE executables.
type PEInspector interface {
	ReadVersionInfo(exePath string) (PEVersionInfo, error)
}

// EstimateDirSizeKB calculates the approximate size of dir in kilobytes, bounded by maxFiles
// and skipping protected system root directories.
func EstimateDirSizeKB(ctx context.Context, dir string, maxFiles int) int64 {
	clean := cleanPathValue(dir)
	if clean == "" || IsUnsafeRootDir(clean) {
		return 0
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return 0
	}
	if maxFiles <= 0 {
		maxFiles = 1500
	}

	var totalBytes int64
	files := 0
	_ = filepath.WalkDir(clean, func(path string, d os.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil || d.IsDir() {
			return nil
		}
		files++
		if files > maxFiles {
			return filepath.SkipAll
		}
		if fi, err := d.Info(); err == nil {
			totalBytes += fi.Size()
		}
		return nil
	})
	if totalBytes <= 0 {
		return 0
	}
	return max(1, totalBytes/1024)
}

// IsUnsafeRootDir reports whether dir is a protected OS or user root directory.
func IsUnsafeRootDir(dir string) bool {
	norm := strings.ToLower(strings.TrimRight(filepath.Clean(dir), `\/`))
	if norm == "" || len(norm) <= 2 && strings.HasSuffix(norm, ":") {
		return true
	}
	protected := []string{
		`c:\windows`,
		`c:\program files`,
		`c:\program files (x86)`,
		`c:\users`,
		`c:\programdata`,
	}
	for _, p := range protected {
		if norm == p {
			return true
		}
	}
	for _, env := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "APPDATA", "LOCALAPPDATA", "ProgramData"} {
		if val := strings.TrimSpace(os.Getenv(env)); val != "" {
			if norm == strings.ToLower(strings.TrimRight(filepath.Clean(val), `\/`)) {
				return true
			}
		}
	}
	return false
}

