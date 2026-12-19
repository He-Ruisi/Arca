package nirsoft

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/stringutil"
	"arca/internal/win32"
)

// Service manages the pure-metadata NirSoft Geek Store, on-demand ZIP downloads,
// local installation tracking, launching, and safe Recycle Bin removal.
type Service struct {
	store          *store.Store
	shell          win32.ShellLauncher
	iconExtractor  win32.IconExtractor
	recycleBin     win32.RecycleBin
	managedRootDir string
	iconCacheDir   string
	httpClient     *http.Client
	catalog        []model.NirSoftTool
}

// NewService creates a NirSoft Service using the embedded pure-metadata catalog.
func NewService(st *store.Store, shell win32.ShellLauncher, icons win32.IconExtractor, rb win32.RecycleBin, managedRootDir, iconCacheDir string) (*Service, error) {
	tools, err := LoadEmbeddedCatalog()
	if err != nil {
		return nil, fmt.Errorf("load embedded nirsoft catalog: %w", err)
	}
	return &Service{
		store:          st,
		shell:          shell,
		iconExtractor:  icons,
		recycleBin:     rb,
		managedRootDir: managedRootDir,
		iconCacheDir:   iconCacheDir,
		httpClient:     &http.Client{Timeout: 30 * time.Second},
		catalog:        tools,
	}, nil
}

// SetHTTPClient overrides the HTTP client (used in tests).
func (s *Service) SetHTTPClient(client *http.Client) {
	if s != nil && client != nil {
		s.httpClient = client
	}
}

// SetCatalog overrides the catalog slice (used in tests).
func (s *Service) SetCatalog(tools []model.NirSoftTool) {
	if s != nil {
		s.catalog = append([]model.NirSoftTool(nil), tools...)
	}
}

// ManagedRootDir returns the managed NirSoft installation directory (for Defender exclusions).
func (s *Service) ManagedRootDir() string {
	if s == nil {
		return ""
	}
	return s.managedRootDir
}

// IconCachePath returns the disk PNG path for a cached icon filename.
func (s *Service) IconCachePath(cacheFile string) string {
	if s == nil || s.iconCacheDir == "" || cacheFile == "" {
		return ""
	}
	return filepath.Join(s.iconCacheDir, cacheFile)
}

// Categories returns the distinct sorted categories present in the NirSoft catalog.
func (s *Service) Categories() []string {
	if s == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, t := range s.catalog {
		if t.Category != "" && !seen[t.Category] {
			seen[t.Category] = true
			out = append(out, t.Category)
		}
	}
	sort.Strings(out)
	return out
}

// ListTools merges the metadata catalog with local install state and filters by query/category.
func (s *Service) ListTools(ctx context.Context, query, category string) ([]model.NirSoftToolView, error) {
	if s == nil {
		return nil, errors.New("nirsoft service unavailable")
	}
	var installedMap map[string]model.NirSoftInstalled
	if s.store != nil {
		var err error
		installedMap, err = s.store.ListNirSoftInstalled(ctx)
		if err != nil {
			return nil, err
		}
	}

	catFilter := strings.TrimSpace(category)
	q := strings.TrimSpace(query)
	out := make([]model.NirSoftToolView, 0, len(s.catalog))

	for _, tool := range s.catalog {
		if catFilter != "" && catFilter != "all" && tool.Category != catFilter {
			continue
		}
		if q != "" {
			fields := make([]string, 0, 5+len(tool.Tags))
			fields = append(fields, tool.ZhName, tool.Name, tool.ZhDesc, tool.Category, tool.Slug)
			fields = append(fields, tool.Tags...)
			if !stringutil.MatchesQuery(q, fields...) {
				continue
			}
		}
		view := model.NirSoftToolView{Tool: tool}
		if rec, ok := installedMap[tool.Slug]; ok {
			if _, statErr := os.Stat(rec.ExePath); statErr == nil {
				view.Installed = true
				view.InstalledInfo = rec
				view.HasUpdate = tool.Version != "" && rec.InstalledVersion != tool.Version
				cacheFile := win32.IconCacheFilename(rec.AppID)
				if _, err := os.Stat(filepath.Join(s.iconCacheDir, cacheFile)); err == nil {
					view.IconCacheFile = cacheFile
				}
			}
		}
		out = append(out, view)
	}
	return out, nil
}

// DownloadAndInstall fetches the official ZIP archive for slug, validates & extracts it
// into the managed directory, extracts its icon, and integrates it with scanned_apps.
func (s *Service) DownloadAndInstall(ctx context.Context, slug string) (model.NirSoftToolView, error) {
	if s == nil || s.store == nil {
		return model.NirSoftToolView{}, errors.New("nirsoft service unavailable")
	}
	tool, ok := s.findTool(slug)
	if !ok {
		return model.NirSoftToolView{}, fmt.Errorf("unknown nirsoft tool: %s", slug)
	}
	dlURL, arch := selectDownloadURL(tool)
	if dlURL == "" {
		return model.NirSoftToolView{}, fmt.Errorf("no download URL for %s", slug)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return model.NirSoftToolView{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Arca/1.0")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return model.NirSoftToolView{}, fmt.Errorf("download %s: %w", tool.Name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return model.NirSoftToolView{}, fmt.Errorf("download %s returned HTTP %d", tool.Name, resp.StatusCode)
	}

	zipBytes, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return model.NirSoftToolView{}, fmt.Errorf("read %s archive: %w", tool.Name, err)
	}
	sum := sha256.Sum256(zipBytes)
	shaHex := hex.EncodeToString(sum[:])

	installDir := filepath.Join(s.managedRootDir, tool.Slug)
	if err := extractZipSafe(zipBytes, installDir); err != nil {
		return model.NirSoftToolView{}, err
	}

	exePath := resolveExtractedExe(installDir, tool.ExeName)
	if exePath == "" {
		return model.NirSoftToolView{}, fmt.Errorf("no executable found in %s package", tool.Name)
	}

	appID := win32.BuildAppID("nirsoft", tool.Slug)
	cacheFile := ""
	if s.iconExtractor != nil && s.iconCacheDir != "" {
		candidate := win32.IconCacheFilename(appID)
		dest := filepath.Join(s.iconCacheDir, candidate)
		if err := s.iconExtractor.ExtractPNG(exePath, exePath, installDir, dest); err == nil {
			cacheFile = candidate
		}
	}

	sizeKB := win32.EstimateDirSizeKB(ctx, installDir, 500)
	if err := s.store.UpsertSingleScannedApp(ctx, model.ScannedApp{
		AppID:           appID,
		SourceType:      "nirsoft",
		SourceID:        "builtin_nirsoft",
		RawName:         tool.ZhName,
		Publisher:       "NirSoft",
		Version:         tool.Version,
		Description:     tool.ZhDesc,
		ExePath:         exePath,
		InstallLocation: installDir,
		WorkingDir:      installDir,
		IconSource:      exePath,
		IconCacheFile:   cacheFile,
		EstimatedSizeKB: sizeKB,
		AutoCategoryID:  "geek",
	}); err != nil {
		return model.NirSoftToolView{}, err
	}

	rec := model.NirSoftInstalled{
		ToolSlug:         tool.Slug,
		AppID:            appID,
		InstalledVersion: tool.Version,
		Arch:             arch,
		InstallDir:       installDir,
		ExePath:          exePath,
		SHA256:           shaHex,
		IsAVSensitive:    tool.IsAVSensitive,
	}
	if err := s.store.UpsertNirSoftInstalled(ctx, rec); err != nil {
		return model.NirSoftToolView{}, err
	}

	return model.NirSoftToolView{
		Tool:          tool,
		Installed:     true,
		HasUpdate:     false,
		InstalledInfo: rec,
		IconCacheFile: cacheFile,
	}, nil
}

// Launch starts an installed NirSoft tool and records its launch count in SQLite.
func (s *Service) Launch(ctx context.Context, slug string, runAsAdmin bool) error {
	if s == nil || s.shell == nil || s.store == nil {
		return errors.New("nirsoft launcher unavailable")
	}
	installedMap, err := s.store.ListNirSoftInstalled(ctx)
	if err != nil {
		return err
	}
	rec, ok := installedMap[slug]
	if !ok {
		return fmt.Errorf("%s is not installed", slug)
	}
	if err := s.shell.Launch(rec.ExePath, "", rec.InstallDir, runAsAdmin); err != nil {
		return err
	}
	if rec.AppID != "" {
		_ = s.store.RecordLaunch(ctx, rec.AppID)
	}
	return nil
}

// OpenLocation opens Explorer at the installed tool's directory.
func (s *Service) OpenLocation(ctx context.Context, slug string) error {
	if s == nil || s.shell == nil || s.store == nil {
		return errors.New("nirsoft service unavailable")
	}
	installedMap, err := s.store.ListNirSoftInstalled(ctx)
	if err != nil {
		return err
	}
	rec, ok := installedMap[slug]
	if !ok {
		return fmt.Errorf("%s is not installed", slug)
	}
	return s.shell.OpenFileLocation(rec.ExePath)
}

// Remove moves the tool's managed directory to the Recycle Bin and marks its app record missing.
func (s *Service) Remove(ctx context.Context, slug string) error {
	if s == nil || s.store == nil || s.recycleBin == nil {
		return errors.New("nirsoft removal unavailable")
	}
	installedMap, err := s.store.ListNirSoftInstalled(ctx)
	if err != nil {
		return err
	}
	rec, ok := installedMap[slug]
	if !ok {
		return nil
	}
	if rec.InstallDir != "" && !win32.IsUnsafeRootDir(rec.InstallDir) {
		if err := s.recycleBin.MoveToRecycleBin([]string{rec.InstallDir}); err != nil {
			return err
		}
	}
	if err := s.store.DeleteNirSoftInstalled(ctx, slug); err != nil {
		return err
	}
	if rec.AppID != "" {
		return s.store.MarkAppMissing(ctx, rec.AppID)
	}
	return nil
}

// ToMergedApp adapts an installed NirSoftToolView into a MergedApp for Workbench integration.
func ToMergedApp(v model.NirSoftToolView) model.MergedApp {
	return model.MergedApp{
		AppID:               v.InstalledInfo.AppID,
		SourceType:          "nirsoft",
		SourceID:            "builtin_nirsoft",
		DisplayName:         v.Tool.ZhName,
		RawName:             v.Tool.Name,
		Publisher:           "NirSoft",
		Version:             v.InstalledInfo.InstalledVersion,
		DisplayDescription:  v.Tool.ZhDesc,
		CategoryID:          "geek",
		ExePath:             v.InstalledInfo.ExePath,
		InstallLocation:     v.InstalledInfo.InstallDir,
		WorkingDir:          v.InstalledInfo.InstallDir,
		EffectiveWorkingDir: v.InstalledInfo.InstallDir,
		IconCacheFile:       v.IconCacheFile,
	}
}

func (s *Service) findTool(slug string) (model.NirSoftTool, bool) {
	for _, t := range s.catalog {
		if t.Slug == slug {
			return t, true
		}
	}
	return model.NirSoftTool{}, false
}

func selectDownloadURL(t model.NirSoftTool) (url, arch string) {
	if runtime.GOARCH == "amd64" && t.URL64 != "" {
		return t.URL64, "x64"
	}
	if t.URL32 != "" {
		return t.URL32, "x86"
	}
	return t.URL64, "x64"
}

func extractZipSafe(zipBytes []byte, destDir string) error {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return fmt.Errorf("invalid zip archive: %w", err)
	}
	cleanRoot := filepath.Clean(destDir)
	if win32.IsUnsafeRootDir(cleanRoot) {
		return fmt.Errorf("refusing to extract into protected path: %s", cleanRoot)
	}
	if err := os.MkdirAll(cleanRoot, 0o755); err != nil {
		return err
	}
	prefix := cleanRoot + string(filepath.Separator)

	for _, f := range zr.File {
		targetPath := filepath.Clean(filepath.Join(cleanRoot, f.Name))
		if targetPath != cleanRoot && !strings.HasPrefix(targetPath, prefix) {
			return fmt.Errorf("unsafe zip entry path: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 64*1024*1024))
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
	}
	return nil
}

func resolveExtractedExe(installDir, preferredExe string) string {
	if preferredExe != "" {
		candidate := filepath.Join(installDir, preferredExe)
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate
		}
	}
	return win32.FindFallbackExeInDir(installDir, "")
}

