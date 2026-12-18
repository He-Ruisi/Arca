package win32

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseUninstallCommand(t *testing.T) {
	tests := []struct {
		raw      string
		wantExe  string
		wantArgs string
	}{
		{
			raw:      `"C:\Program Files\Git\unins000.exe" /SILENT`,
			wantExe:  `C:\Program Files\Git\unins000.exe`,
			wantArgs: `/SILENT`,
		},
		{
			raw:      `MsiExec.exe /I{12345678-1234-1234-1234-1234567890AB}`,
			wantExe:  `MsiExec.exe`,
			wantArgs: `/X{12345678-1234-1234-1234-1234567890AB}`,
		},
		{
			raw:      `msiexec.exe /i {ABCD} /qb`,
			wantExe:  `msiexec.exe`,
			wantArgs: `/X {ABCD} /qb`,
		},
		{
			raw:      `C:\Tools\App\uninstall.exe`,
			wantExe:  `C:\Tools\App\uninstall.exe`,
			wantArgs: ``,
		},
	}

	for _, tc := range tests {
		exe, args := ParseUninstallCommand(tc.raw)
		if exe != tc.wantExe || args != tc.wantArgs {
			t.Fatalf("ParseUninstallCommand(%q) = (%q, %q), want (%q, %q)", tc.raw, exe, args, tc.wantExe, tc.wantArgs)
		}
	}
}

func TestWindowsRecycleBin_RejectsProtectedAndMovesTempFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	rb := NewRecycleBin()
	if err := rb.MoveToRecycleBin([]string{`C:\Windows`}); err == nil {
		t.Fatal("expected protected path C:\\Windows to be rejected")
	}

	tmp := filepath.Join(t.TempDir(), "arca-recycle-test.txt")
	if err := os.WriteFile(tmp, []byte("safe test"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rb.MoveToRecycleBin([]string{tmp}); err != nil {
		t.Fatalf("MoveToRecycleBin() error = %v", err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("expected temp file to be moved to recycle bin, stat err=%v", err)
	}
}

