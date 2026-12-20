package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"arca/internal/model"
	"arca/internal/scanner"
	"arca/internal/store"
	"arca/internal/stringutil"
	"arca/internal/win32"
)

const enrichWorkers = 6

// CatalogService coordinates local application discovery, SQLite persistence, and UI queries.
type CatalogService struct {
	store         *store.Store
	scanner       win32.RegistryScanner
	uwpScanner    scanner.UWPScanner
	iconCacheDir  string
	iconExtractor win32.IconExtractor
	peInspector   win32.PEInspector
	winget        win32.WingetClient
}

// NewCatalogService creates a CatalogService backed by SQLite store and registry scanner.
func NewCatalogService(st *store.Store, regScanner win32.RegistryScanner) *CatalogService {
	return &CatalogService{
		store:   st,
		scanner: regScanner,
	}
}

// SetUWPScanner configures the Microsoft Store / UWP application scanner.
func (s *CatalogService) SetUWPScanner(uwp scanner.UWPScanner) {
	if s == nil {
		return
	}
	s.uwpScanner = uwp
}

// SetEnrichers configures icon PNG extraction and PE metadata inspection for scans.
func (s *CatalogService) SetEnrichers(iconCacheDir string, icons win32.IconExtractor, pe win32.PEInspector) {
	if s == nil {
		return
	}
	s.iconCacheDir = iconCacheDir
	s.iconExtractor = icons
	s.peInspector = pe
}

// IconCachePath returns the full local disk path for an icon cache filename.
func (s *CatalogService) IconCachePath(cacheFile string) string {
	if s == nil || s.iconCacheDir == "" || cacheFile == "" {
		return ""
	}
	return filepath.Join(s.iconCacheDir, cacheFile)
}

// ListApps queries merged application records combining scanned metadata and user overrides.
// SearchQuery supports substring matching as well as Chinese pinyin initials.
func (s *CatalogService) ListApps(ctx context.Context, filter model.AppFilter) ([]model.MergedApp, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("catalog store unavailable")
	}
	q := strings.TrimSpace(filter.SearchQuery)
	if q == "" {
		return s.store.ListMergedApps(ctx, filter)
	}
	dbFilter := filter
	dbFilter.SearchQuery = ""
	apps, err := s.store.ListMergedApps(ctx, dbFilter)
	if err != nil {
		return nil, err
	}
	matched := make([]model.MergedApp, 0, len(apps))
	for _, app := range apps {
		if stringutil.MatchesQuery(q, app.DisplayName, app.RawName, app.Publisher, app.ExePath, app.DisplayDescription) {
			matched = append(matched, app)
		}
	}
	return matched, nil
}

// ListCategories returns all configured application categories.
func (s *CatalogService) ListCategories(ctx context.Context) ([]model.Category, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("catalog store unavailable")
	}
	return s.store.ListCategories(ctx)
}

// ListScanSources returns all configured scan sources.
func (s *CatalogService) ListScanSources(ctx context.Context) ([]model.ScanSource, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("catalog store unavailable")
	}
	return s.store.ListScanSources(ctx)
}

// AddPortableDir validates and adds a custom portable software directory to scan_sources.
func (s *CatalogService) AddPortableDir(ctx context.Context, dirPath string) (model.ScanSource, error) {
	if s == nil || s.store == nil {
		return model.ScanSource{}, errors.New("catalog store unavailable")
	}
	clean := filepath.Clean(strings.TrimSpace(dirPath))
	if clean == "" || clean == "." {
		return model.ScanSource{}, errors.New("empty directory path")
	}
	if win32.IsUnsafeRootDir(clean) {
		return model.ScanSource{}, errors.New("cannot add protected system root directory")
	}
	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = clean
	}
	src := model.ScanSource{
		ID:         "portable_" + win32.BuildAppID("portable_dir", clean),
		SourceType: "portable_dir",
		Name:       name,
		Path:       clean,
		Recursive:  true,
		MaxDepth:   3,
		Enabled:    true,
	}
	if err := s.store.UpsertScanSource(ctx, src); err != nil {
		return model.ScanSource{}, err
	}
	return src, nil
}

// DeleteScanSource disables/clears apps from a custom source and removes the source entry.
func (s *CatalogService) DeleteScanSource(ctx context.Context, id string) error {
	if s == nil || s.store == nil {
		return errors.New("catalog store unavailable")
	}
	if id == "builtin_registry" || id == "builtin_uwp" {
		return errors.New("cannot delete built-in scan source")
	}
	if err := s.store.UpsertScannedApps(ctx, id, nil); err != nil {
		return err
	}
	return s.store.DeleteScanSource(ctx, id)
}

// ScanRegistry scans the Windows uninstall registry keys, enriches icons/PE metadata concurrently,
// and persists results into scanned_apps.
func (s *CatalogService) ScanRegistry(ctx context.Context) (int, error) {
	if s == nil || s.store == nil || s.scanner == nil {
		return 0, errors.New("catalog scanner unavailable")
	}
	raw, err := s.scanner.ScanUninstallEntries(ctx)
	if err != nil {
		return 0, err
	}
	apps := make([]model.ScannedApp, 0, len(raw))
	for _, entry := range raw {
		apps = append(apps, win32.NormalizeRegistryEntry(entry))
	}
	s.enrichScannedApps(ctx, apps)
	if err := s.store.UpsertScannedApps(ctx, "builtin_registry", apps); err != nil {
		return 0, err
	}
	return len(apps), nil
}

// ScanAll scans all enabled sources (registry, UWP, and custom portable directories).
func (s *CatalogService) ScanAll(ctx context.Context) (int, error) {
	if s == nil || s.store == nil {
		return 0, errors.New("catalog store unavailable")
	}
	sources, err := s.store.ListScanSources(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var firstErr error
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		switch src.SourceType {
		case "registry":
			if s.scanner == nil {
				continue
			}
			n, err := s.ScanRegistry(ctx)
			total += n
			if err != nil && firstErr == nil {
				firstErr = err
			}
		case "uwp":
			if s.uwpScanner == nil {
				continue
			}
			apps, err := s.uwpScanner.ScanUWP(ctx)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			s.enrichScannedApps(ctx, apps)
			if err := s.store.UpsertScannedApps(ctx, src.ID, apps); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			total += len(apps)
		case "portable_dir":
			apps, err := scanner.ScanPortableDir(ctx, src)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			s.enrichScannedApps(ctx, apps)
			if err := s.store.UpsertScannedApps(ctx, src.ID, apps); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			total += len(apps)
		}
	}
	if total == 0 && firstErr != nil {
		return 0, firstErr
	}
	return total, nil
}

func (s *CatalogService) enrichScannedApps(ctx context.Context, apps []model.ScannedApp) {
	if len(apps) == 0 {
		return
	}
	jobs := make(chan int, len(apps))
	for i := range apps {
		jobs <- i
	}
	close(jobs)

	workers := min(enrichWorkers, len(apps))
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				s.enrichApp(ctx, &apps[idx])
			}
		}()
	}
	wg.Wait()
}

func (s *CatalogService) enrichApp(ctx context.Context, app *model.ScannedApp) {
	if app.ExePath == "" && app.InstallLocation != "" {
		if fallback := win32.FindFallbackExeInDir(app.InstallLocation, app.RawName); fallback != "" {
			app.ExePath = fallback
			if app.WorkingDir == "" {
				app.WorkingDir = filepath.Dir(fallback)
			}
		}
	}

	if s.peInspector != nil && app.ExePath != "" && app.SourceType != "uwp" {
		if pe, err := s.peInspector.ReadVersionInfo(app.ExePath); err == nil {
			if app.Description == "" {
				if pe.FileDescription != "" {
					app.Description = pe.FileDescription
				} else if pe.ProductName != "" {
					app.Description = pe.ProductName
				}
			}
			if app.Version == "" && pe.FileVersion != "" {
				app.Version = pe.FileVersion
			}
			if app.Publisher == "" && pe.CompanyName != "" {
				app.Publisher = pe.CompanyName
			}
		}
	}

	if s.iconExtractor != nil && s.iconCacheDir != "" {
		cacheFile := win32.IconCacheFilename(app.AppID)
		dest := filepath.Join(s.iconCacheDir, cacheFile)
		if err := s.iconExtractor.ExtractPNG(app.IconSource, app.ExePath, app.InstallLocation, dest); err == nil {
			app.IconCacheFile = cacheFile
		}
	}

	if app.EstimatedSizeKB == 0 && app.InstallLocation != "" && app.SourceType != "uwp" {
		app.EstimatedSizeKB = win32.EstimateDirSizeKB(ctx, app.InstallLocation, 1500)
	}
}

// SaveOverride persists user customizations into user_overrides.
func (s *CatalogService) SaveOverride(ctx context.Context, override model.UserOverride) error {
	if s == nil || s.store == nil {
		return errors.New("catalog store unavailable")
	}
	return s.store.UpsertUserOverride(ctx, override)
}
