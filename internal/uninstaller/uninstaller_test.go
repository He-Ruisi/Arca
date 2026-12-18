package uninstaller

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"arca/internal/model"
	"arca/internal/store"
)

type stubRunner struct {
	ranExe         string
	ranArgs        string
	terminatedDirs []string
	existingKeys   map[string]bool
	deletedKeys    []string
}

func (r *stubRunner) RunAndTrackProcessTree(_ context.Context, exePath, args string, _ bool) error {
	r.ranExe = exePath
	r.ranArgs = args
	return nil
}

func (r *stubRunner) UninstallUWP(context.Context, string) error { return nil }

func (r *stubRunner) TerminateProcessesInDir(dir string) (int, error) {
	r.terminatedDirs = append(r.terminatedDirs, dir)
	return 1, nil
}

func (r *stubRunner) DeleteRegistryKey(fullKeyPath string) error {
	r.deletedKeys = append(r.deletedKeys, fullKeyPath)
	delete(r.existingKeys, fullKeyPath)
	return nil
}

func (r *stubRunner) RegistryKeyExists(fullKeyPath string) bool {
	return r.existingKeys[fullKeyPath]
}

type stubRecycleBin struct {
	moved [][]string
}

func (rb *stubRecycleBin) MoveToRecycleBin(paths []string) error {
	rb.moved = append(rb.moved, append([]string(nil), paths...))
	return nil
}

func TestScanLeftovers_RespectsProtectedRootsAndFindsHighConfidence(t *testing.T) {
	tmp := t.TempDir()
	installDir := filepath.Join(tmp, "Program Files", "AcmeTool")
	appDataRoot := filepath.Join(tmp, "AppData")
	appDataMatch := filepath.Join(appDataRoot, "AcmeCorp", "AcmeTool")
	for _, dir := range []string{installDir, appDataMatch} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "x.dat"), []byte("1234"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	regKey := `HKEY_CURRENT_USER\Software\AcmeCorp\AcmeTool`
	runner := &stubRunner{existingKeys: map[string]bool{regKey: true}}

	app := model.MergedApp{
		RawName:         "AcmeTool 1.2",
		DisplayName:     "AcmeTool 1.2",
		Publisher:       "AcmeCorp",
		InstallLocation: installDir,
	}

	items := scanLeftoversWithRoots(context.Background(), app, runner, []string{appDataRoot})
	if len(items) != 3 {
		t.Fatalf("got %d leftover items, want 3: %+v", len(items), items)
	}
	for _, it := range items {
		if !it.Selected {
			t.Fatalf("expected high-confidence item to be pre-selected: %+v", it)
		}
	}

	// Protected Windows dir must never appear as leftover.
	bad := scanLeftoversWithRoots(context.Background(), model.MergedApp{
		RawName:         "Windows",
		InstallLocation: `C:\Windows`,
	}, runner, nil)
	if len(bad) != 0 {
		t.Fatalf("expected protected root to be ignored, got %+v", bad)
	}
}

func TestForceRemove_And_CleanLeftovers_UpdateStore(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "uninstall-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	regKey := `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\DemoApp`
	installDir := filepath.Join(t.TempDir(), "DemoApp")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertScannedApps(ctx, "builtin_registry", []model.ScannedApp{
		{
			AppID:           "demo-1",
			SourceType:      "registry",
			SourceID:        "builtin_registry",
			RawName:         "DemoApp",
			InstallLocation: installDir,
			RegistryKeyPath: regKey,
			UninstallString: `MsiExec.exe /I{1111}`,
		},
	}); err != nil {
		t.Fatal(err)
	}

	runner := &stubRunner{existingKeys: map[string]bool{regKey: true}}
	rb := &stubRecycleBin{}
	svc := NewService(runner, rb, st)

	apps, err := st.ListMergedApps(ctx, model.AppFilter{})
	if err != nil || len(apps) != 1 {
		t.Fatal(err)
	}
	if err := svc.RunStandardUninstall(ctx, apps[0]); err != nil {
		t.Fatalf("RunStandardUninstall() error = %v", err)
	}
	if runner.ranExe != "MsiExec.exe" || runner.ranArgs != "/X{1111}" {
		t.Fatalf("unexpected parsed MSI uninstall: %q %q", runner.ranExe, runner.ranArgs)
	}

	if err := svc.ForceRemove(ctx, apps[0]); err != nil {
		t.Fatalf("ForceRemove() error = %v", err)
	}
	if len(runner.terminatedDirs) != 1 || len(rb.moved) != 1 || len(runner.deletedKeys) != 1 {
		t.Fatalf("expected terminate + recycle + deleteKey, got term=%v moved=%v keys=%v", runner.terminatedDirs, rb.moved, runner.deletedKeys)
	}

	remaining, err := st.ListMergedApps(ctx, model.AppFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected uninstalled app to leave v_apps_merged, got %d", len(remaining))
	}
}

