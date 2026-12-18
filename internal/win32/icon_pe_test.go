package win32

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseDisplayIconPath(t *testing.T) {
	tests := []struct {
		raw      string
		wantPath string
		wantIdx  int
	}{
		{raw: `"C:\Program Files\7-Zip\7zFM.exe",-101`, wantPath: `C:\Program Files\7-Zip\7zFM.exe`, wantIdx: -101},
		{raw: `C:\Tools\App.exe,0`, wantPath: `C:\Tools\App.exe`, wantIdx: 0},
		{raw: `"C:\Tools\App.ico"`, wantPath: `C:\Tools\App.ico`, wantIdx: 0},
	}
	for _, tc := range tests {
		p, idx := ParseDisplayIconPath(tc.raw)
		if p != tc.wantPath || idx != tc.wantIdx {
			t.Fatalf("ParseDisplayIconPath(%q) = (%q, %d), want (%q, %d)", tc.raw, p, idx, tc.wantPath, tc.wantIdx)
		}
	}
}

func TestFindFallbackExeInDir(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"unins000.exe", "updater.exe", "MyApp.exe"} {
		if err := os.WriteFile(filepath.Join(dir, rel), make([]byte, 4096), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := FindFallbackExeInDir(dir, "MyApp 2.0")
	if filepath.Base(got) != "MyApp.exe" {
		t.Fatalf("FindFallbackExeInDir() = %q, want MyApp.exe", got)
	}
}

func TestEstimateDirSizeKB(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.bin"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	if kb := EstimateDirSizeKB(context.Background(), dir, 100); kb < 4 {
		t.Fatalf("EstimateDirSizeKB() = %d, want >= 4", kb)
	}
	if kb := EstimateDirSizeKB(context.Background(), `C:\Windows`, 100); kb != 0 {
		t.Fatalf("expected protected dir size to return 0, got %d", kb)
	}
}

func TestWindowsIconAndPE_Smoke(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	notepad := `C:\Windows\System32\notepad.exe`
	if _, err := os.Stat(notepad); err != nil {
		t.Skip("notepad.exe unavailable")
	}

	pe, err := NewPEInspector().ReadVersionInfo(notepad)
	if err != nil {
		t.Fatalf("ReadVersionInfo() error = %v", err)
	}
	if pe.FileVersion == "" && pe.FileDescription == "" {
		t.Fatalf("expected non-empty PE version info for notepad.exe, got %+v", pe)
	}

	outPNG := filepath.Join(t.TempDir(), "notepad.png")
	if err := NewIconExtractor().ExtractPNG(notepad, notepad, "", outPNG); err != nil {
		t.Fatalf("ExtractPNG() error = %v", err)
	}
	f, err := os.Open(outPNG)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("png.Decode() error = %v", err)
	}
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatalf("unexpected decoded png bounds: %v", img.Bounds())
	}
}

