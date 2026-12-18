package store

import (
	"context"
	"path/filepath"
	"testing"

	"arca/internal/model"
)

func strPtr(s string) *string { return &s }

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "arca-test.db"))
	if err != nil {
		t.Fatalf("Open() failed: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpen_AppliesSchemaAndSeeds(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	sources, err := s.ListScanSources(ctx)
	if err != nil {
		t.Fatalf("ListScanSources() error = %v", err)
	}
	if len(sources) < 2 {
		t.Fatalf("expected seeded builtin scan sources, got %d", len(sources))
	}

	cats, err := s.ListCategories(ctx)
	if err != nil {
		t.Fatalf("ListCategories() error = %v", err)
	}
	if len(cats) < 10 {
		t.Fatalf("expected seeded default categories, got %d", len(cats))
	}
}

func TestUpsertScannedApps_PreservesUserOverrides(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	initial := []model.ScannedApp{
		{
			AppID:           "app-1",
			SourceType:      "registry",
			SourceID:        "builtin_registry",
			RawName:         "7-Zip 24.08 (x64)",
			Version:         "24.08",
			Description:     "Original archiver",
			ExePath:         `C:\Program Files\7-Zip\7zFM.exe`,
			WorkingDir:      `C:\Program Files\7-Zip`,
			EstimatedSizeKB: 5120,
			AutoCategoryID:  "system",
		},
	}
	if err := s.UpsertScannedApps(ctx, "builtin_registry", initial); err != nil {
		t.Fatalf("initial UpsertScannedApps() error = %v", err)
	}

	if err := s.UpsertUserOverride(ctx, model.UserOverride{
		AppID:             "app-1",
		CustomName:        strPtr("我的解压神器"),
		CustomDescription: strPtr("日常高频使用"),
		CategoryID:        strPtr("geek"),
		CustomArgs:        "-open",
		CustomWorkingDir:  `D:\Workspace`,
		RunAsAdmin:        true,
		IsFavorite:        true,
	}); err != nil {
		t.Fatalf("UpsertUserOverride() error = %v", err)
	}
	if err := s.RecordLaunch(ctx, "app-1"); err != nil {
		t.Fatalf("RecordLaunch() error = %v", err)
	}

	// Rescan updates raw version/name/description from machine source.
	rescan := []model.ScannedApp{
		{
			AppID:           "app-1",
			SourceType:      "registry",
			SourceID:        "builtin_registry",
			RawName:         "7-Zip 25.00 (x64)",
			Version:         "25.00",
			Description:     "Updated upstream description",
			ExePath:         `C:\Program Files\7-Zip\7zFM.exe`,
			WorkingDir:      `C:\Program Files\7-Zip`,
			EstimatedSizeKB: 6000,
			AutoCategoryID:  "other",
		},
	}
	if err := s.UpsertScannedApps(ctx, "builtin_registry", rescan); err != nil {
		t.Fatalf("rescan UpsertScannedApps() error = %v", err)
	}

	apps, err := s.ListMergedApps(ctx, model.AppFilter{})
	if err != nil {
		t.Fatalf("ListMergedApps() error = %v", err)
	}
	if len(apps) != 1 {
		t.Fatalf("got %d apps, want 1", len(apps))
	}
	got := apps[0]
	if got.RawName != "7-Zip 25.00 (x64)" || got.Version != "25.00" {
		t.Fatalf("expected scanned fields to update, got raw_name=%q version=%q", got.RawName, got.Version)
	}
	if got.DisplayName != "我的解压神器" {
		t.Fatalf("DisplayName = %q, want user override preserved", got.DisplayName)
	}
	if got.DisplayDescription != "日常高频使用" {
		t.Fatalf("DisplayDescription = %q, want user override preserved", got.DisplayDescription)
	}
	if got.CategoryID != "geek" {
		t.Fatalf("CategoryID = %q, want %q", got.CategoryID, "geek")
	}
	if got.CustomArgs != "-open" || got.EffectiveWorkingDir != `D:\Workspace` || !got.RunAsAdmin || !got.IsFavorite {
		t.Fatalf("user overrides lost after rescan: %+v", got)
	}
	if got.LaunchCount != 1 || got.LastLaunchedAt == nil {
		t.Fatalf("launch stats lost after rescan: count=%d last=%v", got.LaunchCount, got.LastLaunchedAt)
	}
}

func TestUpsertScannedApps_MissingAndRestoreLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	app := model.ScannedApp{
		AppID:      "portable-1",
		SourceType: "portable",
		SourceID:   "dir-tools",
		RawName:    "Everything",
		ExePath:    `D:\Tools\Everything.exe`,
	}
	if err := s.UpsertScanSource(ctx, model.ScanSource{
		ID: "dir-tools", SourceType: "portable_dir", Name: "Tools", Path: `D:\Tools`, Recursive: true, Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertScanSource() error = %v", err)
	}
	if err := s.UpsertScannedApps(ctx, "dir-tools", []model.ScannedApp{app}); err != nil {
		t.Fatalf("UpsertScannedApps() error = %v", err)
	}
	if err := s.UpsertUserOverride(ctx, model.UserOverride{AppID: "portable-1", CustomName: strPtr("极速搜索")}); err != nil {
		t.Fatalf("UpsertUserOverride() error = %v", err)
	}

	// Empty rescan marks it missing so v_apps_merged omits it.
	if err := s.UpsertScannedApps(ctx, "dir-tools", nil); err != nil {
		t.Fatalf("empty rescan error = %v", err)
	}
	apps, err := s.ListMergedApps(ctx, model.AppFilter{})
	if err != nil {
		t.Fatalf("ListMergedApps() error = %v", err)
	}
	if len(apps) != 0 {
		t.Fatalf("expected missing app to be excluded, got %d", len(apps))
	}

	// Restoring in next scan brings back its user override.
	if err := s.UpsertScannedApps(ctx, "dir-tools", []model.ScannedApp{app}); err != nil {
		t.Fatalf("restore rescan error = %v", err)
	}
	apps, err = s.ListMergedApps(ctx, model.AppFilter{})
	if err != nil {
		t.Fatalf("ListMergedApps() error = %v", err)
	}
	if len(apps) != 1 || apps[0].DisplayName != "极速搜索" {
		t.Fatalf("expected restored app with user override, got %+v", apps)
	}

	if err := s.DeleteScanSource(ctx, "dir-tools"); err != nil {
		t.Fatalf("DeleteScanSource() error = %v", err)
	}
}

func TestListMergedApps_FilterAndSort(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	apps := []model.ScannedApp{
		{AppID: "a1", SourceType: "registry", SourceID: "builtin_registry", RawName: "Alpha", EstimatedSizeKB: 100, AutoCategoryID: "dev"},
		{AppID: "a2", SourceType: "uwp", SourceID: "builtin_uwp", RawName: "Beta", EstimatedSizeKB: 500, AutoCategoryID: "system"},
		{AppID: "a3", SourceType: "registry", SourceID: "builtin_registry", RawName: "HiddenApp", EstimatedSizeKB: 900, AutoCategoryID: "dev"},
	}
	if err := s.UpsertScannedApps(ctx, "builtin_registry", []model.ScannedApp{apps[0], apps[2]}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertScannedApps(ctx, "builtin_uwp", []model.ScannedApp{apps[1]}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertUserOverride(ctx, model.UserOverride{AppID: "a3", IsHidden: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordLaunch(ctx, "a2"); err != nil {
		t.Fatal(err)
	}

	got, err := s.ListMergedApps(ctx, model.AppFilter{SortBy: model.SortByMostUsed})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].AppID != "a2" {
		t.Fatalf("unexpected filter/sort result: %+v", got)
	}

	uwpOnly, err := s.ListMergedApps(ctx, model.AppFilter{SourceType: "uwp"})
	if err != nil {
		t.Fatal(err)
	}
	if len(uwpOnly) != 1 || uwpOnly[0].AppID != "a2" {
		t.Fatalf("unexpected uwp filter result: %+v", uwpOnly)
	}

	withHidden, err := s.ListMergedApps(ctx, model.AppFilter{IncludeHidden: true, SearchQuery: "hidden"})
	if err != nil {
		t.Fatal(err)
	}
	if len(withHidden) != 1 || withHidden[0].AppID != "a3" {
		t.Fatalf("unexpected search/includeHidden result: %+v", withHidden)
	}
}

