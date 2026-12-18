package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/win32"
)

type fakeRegistryScanner struct {
	entries []win32.RegistryUninstallEntry
}

func (f *fakeRegistryScanner) ScanUninstallEntries(context.Context) ([]win32.RegistryUninstallEntry, error) {
	return f.entries, nil
}

type fakeIconExtractor struct{}

func (f *fakeIconExtractor) ExtractPNG(_, _, _, destPNGPath string) error {
	return os.WriteFile(destPNGPath, []byte("png-bytes"), 0o644)
}

type fakePEInspector struct {
	info win32.PEVersionInfo
}

func (f *fakePEInspector) ReadVersionInfo(string) (win32.PEVersionInfo, error) {
	return f.info, nil
}

func TestCatalogService_ScanListAndOverride(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "arca-service-test.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer func() { _ = st.Close() }()

	scanner := &fakeRegistryScanner{
		entries: []win32.RegistryUninstallEntry{
			{
				RegistryKeyPath: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Everything`,
				DisplayName:     "Everything",
				DisplayVersion:  "1.4.1",
				Publisher:       "voidtools",
				DisplayIcon:     `"C:\Program Files\Everything\Everything.exe",0`,
				InstallLocation: `C:\Program Files\Everything`,
				UninstallString: `"C:\Program Files\Everything\Uninstall.exe"`,
				EstimatedSizeKB: 4200,
			},
		},
	}

	svc := NewCatalogService(st, scanner)
	ctx := context.Background()

	count, err := svc.ScanRegistry(ctx)
	if err != nil {
		t.Fatalf("ScanRegistry() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("ScanRegistry() count = %d, want 1", count)
	}

	apps, err := svc.ListApps(ctx, model.AppFilter{})
	if err != nil {
		t.Fatalf("ListApps() error = %v", err)
	}
	if len(apps) != 1 || apps[0].DisplayName != "Everything" {
		t.Fatalf("unexpected ListApps() result: %+v", apps)
	}

	customName := "极速文件搜索"
	if err := svc.SaveOverride(ctx, model.UserOverride{
		AppID:      apps[0].AppID,
		CustomName: &customName,
		IsFavorite: true,
	}); err != nil {
		t.Fatalf("SaveOverride() error = %v", err)
	}

	// Re-scan with updated upstream version; override must stay intact.
	scanner.entries[0].DisplayVersion = "1.5.0"
	if _, err := svc.ScanRegistry(ctx); err != nil {
		t.Fatalf("rescan error = %v", err)
	}

	apps, err = svc.ListApps(ctx, model.AppFilter{OnlyFavorites: true})
	if err != nil {
		t.Fatalf("ListApps(favorites) error = %v", err)
	}
	if len(apps) != 1 || apps[0].DisplayName != customName || apps[0].Version != "1.5.0" {
		t.Fatalf("expected override + updated version, got %+v", apps)
	}
}

func TestCatalogService_EnrichesIconsAndPEWithoutLosingOverrides(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "arca-enrich-test.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer func() { _ = st.Close() }()

	scanner := &fakeRegistryScanner{
		entries: []win32.RegistryUninstallEntry{
			{
				RegistryKeyPath: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\App1`,
				DisplayName:     "SampleApp",
				DisplayIcon:     `"C:\Apps\SampleApp.exe",0`,
				UninstallString: `"C:\Apps\Uninstall.exe"`,
			},
		},
	}
	svc := NewCatalogService(st, scanner)
	cacheDir := t.TempDir()
	svc.SetEnrichers(cacheDir, &fakeIconExtractor{}, &fakePEInspector{
		info: win32.PEVersionInfo{
			FileDescription: "Fast Sample Tool",
			FileVersion:     "2.1.0",
			CompanyName:     "Arca Labs",
		},
	})

	if _, err := svc.ScanRegistry(context.Background()); err != nil {
		t.Fatalf("ScanRegistry() error = %v", err)
	}
	apps, err := svc.ListApps(context.Background(), model.AppFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 {
		t.Fatalf("got %d apps, want 1", len(apps))
	}
	app := apps[0]
	if app.DisplayDescription != "Fast Sample Tool" || app.Publisher != "Arca Labs" || app.Version != "2.1.0" {
		t.Fatalf("expected PE metadata enrichment, got %+v", app)
	}
	if app.IconCacheFile == "" {
		t.Fatal("expected IconCacheFile to be populated")
	}
	if _, err := os.Stat(svc.IconCachePath(app.IconCacheFile)); err != nil {
		t.Fatalf("expected cached icon file on disk: %v", err)
	}
}

type fakeUWPScanner struct {
	apps []model.ScannedApp
}

func (f *fakeUWPScanner) ScanUWP(context.Context) ([]model.ScannedApp, error) {
	return f.apps, nil
}

func TestCatalogService_ScanAllIncludesPortableAndUWP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "arca-scanall-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	portableDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(portableDir, "MyTool.exe"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewCatalogService(st, &fakeRegistryScanner{})
	svc.SetUWPScanner(&fakeUWPScanner{
		apps: []model.ScannedApp{
			{
				AppID:             "uwp-calc",
				SourceType:        "uwp",
				SourceID:          "builtin_uwp",
				RawName:           "Calculator",
				ExePath:           `shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`,
				UWPAppUserModelID: `Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`,
			},
		},
	})

	src, err := svc.AddPortableDir(context.Background(), portableDir)
	if err != nil {
		t.Fatalf("AddPortableDir() error = %v", err)
	}
	total, err := svc.ScanAll(context.Background())
	if err != nil {
		t.Fatalf("ScanAll() error = %v", err)
	}
	if total != 2 {
		t.Fatalf("ScanAll() total = %d, want 2", total)
	}

	apps, err := svc.ListApps(context.Background(), model.AppFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("ListApps() = %d, want 2", len(apps))
	}

	if err := svc.DeleteScanSource(context.Background(), src.ID); err != nil {
		t.Fatalf("DeleteScanSource() error = %v", err)
	}
	apps, err = svc.ListApps(context.Background(), model.AppFilter{SourceType: "portable"})
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 0 {
		t.Fatalf("expected portable apps removed after deleting source, got %d", len(apps))
	}
}

