package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"arca/internal/model"
)

func TestScanPortableDir_FiltersNoiseAndDepth(t *testing.T) {
	root := t.TempDir()
	// Valid depth 1
	if err := os.WriteFile(filepath.Join(root, "Everything.exe"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	// Noise executables
	for _, noise := range []string{"unins000.exe", "setup_v2.exe", "updater.exe", "installer.exe"} {
		if err := os.WriteFile(filepath.Join(root, noise), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Valid depth 2
	sub := filepath.Join(root, "Sysinternals")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "procexp64.exe"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	// Skipped dir
	gitDir := filepath.Join(root, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "tool.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Too deep (depth 3 when maxDepth=2)
	deep := filepath.Join(sub, "nested")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "deep.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	apps, err := ScanPortableDir(context.Background(), model.ScanSource{
		ID:        "src-1",
		Name:      "Tools",
		Path:      root,
		Recursive: true,
		MaxDepth:  2,
	})
	if err != nil {
		t.Fatalf("ScanPortableDir() error = %v", err)
	}
	if len(apps) != 2 {
		t.Fatalf("got %d apps, want 2: %+v", len(apps), apps)
	}
}

func TestScanPortableDir_RejectsProtectedRoot(t *testing.T) {
	_, err := ScanPortableDir(context.Background(), model.ScanSource{
		ID:   "bad",
		Path: `C:\Windows`,
	})
	if err == nil {
		t.Fatal("expected protected root directory to be rejected")
	}
}

func TestParseAppxPackagesJSON(t *testing.T) {
	single := []byte(`{"PackageFamilyName":"Microsoft.WindowsCalculator_8wekyb3d8bbwe","PackageFullName":"Microsoft.WindowsCalculator_11.2401_x64","Version":"11.2401.0.0"}`)
	m1 := parseAppxPackagesJSON(single)
	if len(m1) != 1 || m1["microsoft.windowscalculator_8wekyb3d8bbwe"].Version != "11.2401.0.0" {
		t.Fatalf("single object parse failed: %+v", m1)
	}

	arr := []byte(`[{"PackageFamilyName":"AppA_123","Version":"1.0"},{"PackageFamilyName":"AppB_456","Version":"2.0"}]`)
	m2 := parseAppxPackagesJSON(arr)
	if len(m2) != 2 || m2["appb_456"].Version != "2.0" {
		t.Fatalf("array parse failed: %+v", m2)
	}
}

