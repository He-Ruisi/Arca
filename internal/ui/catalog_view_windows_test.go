//go:build windows

package ui

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"arca/internal/config"
	"arca/internal/i18n"
	"arca/internal/model"
	"arca/internal/service"
	"arca/internal/store"
	"arca/internal/win32"
)

type stubCatalogRegistryScanner struct {
	entries []win32.RegistryUninstallEntry
}

func (s *stubCatalogRegistryScanner) ScanUninstallEntries(context.Context) ([]win32.RegistryUninstallEntry, error) {
	return s.entries, nil
}

func TestCatalogTab_RendersScannedAppsAndSearch(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "catalog-ui-test.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer func() { _ = st.Close() }()

	svc := service.NewCatalogService(st, &stubCatalogRegistryScanner{
		entries: []win32.RegistryUninstallEntry{
			{
				RegistryKeyPath: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\7Zip`,
				DisplayName:     "7-Zip 24.08 (x64)",
				DisplayVersion:  "24.08",
				Publisher:       "Igor Pavlov",
				DisplayIcon:     `"C:\Program Files\7-Zip\7zFM.exe",0`,
				InstallLocation: `C:\Program Files\7-Zip`,
				UninstallString: `"C:\Program Files\7-Zip\Uninstall.exe"`,
				EstimatedSizeKB: 5120,
			},
			{
				RegistryKeyPath: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Everything`,
				DisplayName:     "Everything",
				DisplayVersion:  "1.4.1",
				Publisher:       "voidtools",
				DisplayIcon:     `"C:\Program Files\Everything\Everything.exe",0`,
				InstallLocation: `C:\Program Files\Everything`,
				UninstallString: `"C:\Program Files\Everything\Uninstall.exe"`,
				EstimatedSizeKB: 3072,
			},
		},
	})
	if _, err := svc.ScanRegistry(context.Background()); err != nil {
		t.Fatalf("ScanRegistry() error = %v", err)
	}

	w, err := NewMainWindow(config.DefaultSettings(), Callbacks{Catalog: svc})
	if err != nil {
		t.Fatalf("NewMainWindow() error = %v", err)
	}
	m := i18n.For(w.settings.Language)
	tt := native.NewTester(w.nativeView, mainWindowMinWidth, mainWindowMinHeight)

	if err := tt.Click(m.CatalogTab); err != nil {
		t.Fatalf("Click(%q) error = %v", m.CatalogTab, err)
	}
	if w.desktop.pageTab != pageCatalog {
		t.Fatalf("pageTab = %d, want %d", w.desktop.pageTab, pageCatalog)
	}

	// Simulate synchronous population as completed by loadCatalogAsync.
	apps, err := svc.ListApps(context.Background(), model.AppFilter{SortBy: model.SortByName})
	if err != nil {
		t.Fatalf("ListApps() error = %v", err)
	}
	cats, err := svc.ListCategories(context.Background())
	if err != nil {
		t.Fatalf("ListCategories() error = %v", err)
	}
	w.desktop.catalog.loading = false
	w.desktop.catalog.apps = apps
	w.desktop.catalog.categories = cats
	w.desktop.catalog.selected = 0
	w.resetCatalogList(0)

	tt.Frame()
	if !tt.HasText("7-Zip 24.08 (x64)") || !tt.HasText("Everything") {
		t.Fatal("expected scanned apps to render in catalog list")
	}
	if !tt.HasText(m.CatalogDetailsTitle) || !tt.HasText("Igor Pavlov") {
		t.Fatal("expected selected app details to render")
	}

	// Switching back to Programs tab keeps existing WinTray view working,
	// and clicking AddInstalledApps routes directly to Local Apps.
	if err := tt.Click(m.ProgramsTab); err != nil {
		t.Fatalf("Click(%q) error = %v", m.ProgramsTab, err)
	}
	if w.desktop.pageTab != pagePrograms {
		t.Fatalf("pageTab = %d, want %d", w.desktop.pageTab, pagePrograms)
	}
	if err := tt.Click(m.AddInstalledApps); err != nil {
		t.Fatalf("Click(%q) error = %v", m.AddInstalledApps, err)
	}
	if w.desktop.pageTab != pageCatalog {
		t.Fatalf("AddInstalledApps routed to pageTab = %d, want %d", w.desktop.pageTab, pageCatalog)
	}
}

func TestCatalogIcon_LazyLoadsPNGIntoBitmapCache(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "catalog-icon-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	cacheDir := t.TempDir()
	cacheFile := "test-icon.png"
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	f, err := os.Create(filepath.Join(cacheDir, cacheFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	svc := service.NewCatalogService(st, &stubCatalogRegistryScanner{})
	svc.SetEnrichers(cacheDir, nil, nil)

	w, err := NewMainWindow(config.DefaultSettings(), Callbacks{Catalog: svc})
	if err != nil {
		t.Fatal(err)
	}

	// First call schedules async decode and returns nil immediately (non-blocking).
	if bmp := w.catalogIcon(cacheFile); bmp != nil {
		t.Fatal("expected first catalogIcon call to return nil while decoding async")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.drain()
		if bmp := w.catalogIcon(cacheFile); bmp != nil {
			w.clearCatalogIcons()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for async PNG bitmap to populate cache")
}
