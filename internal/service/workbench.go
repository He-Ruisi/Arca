package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/stringutil"
	"arca/internal/win32"
)

var (
	reHTMLTitle   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMetaTag     = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	reLinkTag     = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reAttrName    = regexp.MustCompile(`(?is)\b(?:name|property)\s*=\s*["']([^"']+)["']`)
	reAttrContent = regexp.MustCompile(`(?is)\bcontent\s*=\s*["']([^"']*)["']`)
	reAttrRel     = regexp.MustCompile(`(?is)\brel\s*=\s*["']([^"']+)["']`)
	reAttrHref    = regexp.MustCompile(`(?is)\bhref\s*=\s*["']([^"']+)["']`)
)

// WorkbenchService manages workspaces, categorized shortcuts (app/url/folder),
// auto-parsing of URLs/files/folders, icon/favicon caching, and one-click launching.
type WorkbenchService struct {
	store         *store.Store
	shell         win32.ShellLauncher
	iconExtractor win32.IconExtractor
	peInspector   win32.PEInspector
	iconCacheDir  string
}

// NewWorkbenchService constructs a WorkbenchService.
func NewWorkbenchService(st *store.Store, shell win32.ShellLauncher, icons win32.IconExtractor, iconCacheDir string) *WorkbenchService {
	return &WorkbenchService{
		store:         st,
		shell:         shell,
		iconExtractor: icons,
		iconCacheDir:  iconCacheDir,
	}
}

// SetPEInspector configures optional PE metadata inspection for dropped/added executables.
func (s *WorkbenchService) SetPEInspector(pe win32.PEInspector) {
	if s != nil {
		s.peInspector = pe
	}
}

// IconCachePath returns the local disk PNG path for a workbench icon filename.
func (s *WorkbenchService) IconCachePath(cacheFile string) string {
	if s == nil || s.iconCacheDir == "" || cacheFile == "" {
		return ""
	}
	return filepath.Join(s.iconCacheDir, cacheFile)
}

// ListWorkspaces returns all configured workspaces.
func (s *WorkbenchService) ListWorkspaces(ctx context.Context) ([]model.Workspace, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("workbench store unavailable")
	}
	return s.store.ListWorkspaces(ctx)
}

// CreateWorkspace creates a new workspace with the given name.
func (s *WorkbenchService) CreateWorkspace(ctx context.Context, name string) (model.Workspace, error) {
	if s == nil || s.store == nil {
		return model.Workspace{}, errors.New("workbench store unavailable")
	}
	clean := strings.TrimSpace(name)
	if clean == "" {
		return model.Workspace{}, errors.New("workspace name is empty")
	}
	existing, _ := s.store.ListWorkspaces(ctx)
	maxOrder := 10
	for _, ws := range existing {
		if ws.SortOrder >= maxOrder {
			maxOrder = ws.SortOrder + 10
		}
	}
	ws := model.Workspace{
		ID:        fmt.Sprintf("ws_%d", time.Now().UnixNano()),
		Name:      clean,
		SortOrder: maxOrder,
	}
	if err := s.store.UpsertWorkspace(ctx, ws); err != nil {
		return model.Workspace{}, err
	}
	return ws, nil
}

// RenameWorkspace updates the display name of an existing workspace.
func (s *WorkbenchService) RenameWorkspace(ctx context.Context, id, name string) error {
	if s == nil || s.store == nil {
		return errors.New("workbench store unavailable")
	}
	clean := strings.TrimSpace(name)
	if clean == "" {
		return errors.New("workspace name is empty")
	}
	existing, err := s.store.ListWorkspaces(ctx)
	if err != nil {
		return err
	}
	for _, ws := range existing {
		if ws.ID == id {
			ws.Name = clean
			return s.store.UpsertWorkspace(ctx, ws)
		}
	}
	return fmt.Errorf("workspace %q not found", id)
}

// DeleteWorkspace removes a workspace, refusing to delete the last remaining workspace.
func (s *WorkbenchService) DeleteWorkspace(ctx context.Context, id string) error {
	if s == nil || s.store == nil {
		return errors.New("workbench store unavailable")
	}
	existing, err := s.store.ListWorkspaces(ctx)
	if err != nil {
		return err
	}
	if len(existing) <= 1 {
		return errors.New("cannot delete the last remaining workspace")
	}
	return s.store.DeleteWorkspace(ctx, id)
}

// ListItems returns shortcuts in workspaceID filtered by query (supporting pinyin initials).
func (s *WorkbenchService) ListItems(ctx context.Context, workspaceID, query string) ([]model.WorkbenchItem, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("workbench store unavailable")
	}
	items, err := s.store.ListWorkbenchItems(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return items, nil
	}
	out := make([]model.WorkbenchItem, 0, len(items))
	for _, item := range items {
		if stringutil.MatchesQuery(q, item.Name, item.Description, item.Category, item.Target) {
			out = append(out, item)
		}
	}
	return out, nil
}

// QuickAdd detects whether rawInput is a URL, a .url shortcut file, a local folder, or a local
// file/executable, automatically parses its name/description/icon, and saves it immediately.
func (s *WorkbenchService) QuickAdd(ctx context.Context, workspaceID, rawInput string, onEnriched func()) (model.WorkbenchItem, error) {
	if s == nil || s.store == nil {
		return model.WorkbenchItem{}, errors.New("workbench store unavailable")
	}
	trimmed := strings.TrimSpace(strings.Trim(strings.TrimSpace(rawInput), `"`))
	if trimmed == "" {
		return model.WorkbenchItem{}, errors.New("empty shortcut input")
	}
	if workspaceID == "" {
		workspaceID = "default"
	}

	if fi, err := os.Stat(trimmed); err == nil {
		if fi.IsDir() {
			return s.SaveItem(ctx, model.WorkbenchItem{
				WorkspaceID: workspaceID,
				Category:    "常用目录",
				ItemType:    model.ItemTypeFolder,
				Name:        folderDisplayName(trimmed),
				Description: trimmed,
				Target:      filepath.Clean(trimmed),
			}, onEnriched)
		}
		if strings.EqualFold(filepath.Ext(trimmed), ".url") {
			if targetURL := parseInternetShortcutURL(trimmed); targetURL != "" {
				stem := strings.TrimSuffix(filepath.Base(trimmed), filepath.Ext(trimmed))
				return s.quickAddURL(ctx, workspaceID, targetURL, stem, onEnriched)
			}
		}
		return s.quickAddLocalFile(ctx, workspaceID, trimmed, onEnriched)
	}

	if looksLikeURL(trimmed) {
		return s.quickAddURL(ctx, workspaceID, trimmed, "", onEnriched)
	}

	return model.WorkbenchItem{}, fmt.Errorf("unrecognized path or URL: %s", trimmed)
}

// AddDroppedPaths adds multiple dropped local files, shortcuts, or folders to workspaceID.
func (s *WorkbenchService) AddDroppedPaths(ctx context.Context, workspaceID string, paths []string, onEnriched func()) (int, error) {
	added := 0
	var firstErr error
	for _, p := range paths {
		if _, err := s.QuickAdd(ctx, workspaceID, p, onEnriched); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		added++
	}
	if added == 0 && firstErr != nil {
		return 0, firstErr
	}
	return added, nil
}

func (s *WorkbenchService) quickAddLocalFile(ctx context.Context, workspaceID, filePath string, onEnriched func()) (model.WorkbenchItem, error) {
	clean := filepath.Clean(filePath)
	ext := filepath.Ext(clean)
	name := strings.TrimSuffix(filepath.Base(clean), ext)
	desc := clean

	if strings.EqualFold(ext, ".exe") && s.peInspector != nil {
		if pe, err := s.peInspector.ReadVersionInfo(clean); err == nil {
			if pe.ProductName != "" && len([]rune(pe.ProductName)) <= 32 {
				name = pe.ProductName
			}
			if pe.FileDescription != "" {
				desc = pe.FileDescription
			}
		}
	}

	return s.SaveItem(ctx, model.WorkbenchItem{
		WorkspaceID: workspaceID,
		Category:    "常用应用",
		ItemType:    model.ItemTypeApp,
		Name:        name,
		Description: desc,
		Target:      clean,
		WorkingDir:  filepath.Dir(clean),
	}, onEnriched)
}

func (s *WorkbenchService) quickAddURL(ctx context.Context, workspaceID, rawURL, preferredName string, onEnriched func()) (model.WorkbenchItem, error) {
	normalized := normalizeURLTarget(rawURL)
	initialName := strings.TrimSpace(preferredName)
	if initialName == "" {
		initialName = hostDisplayName(normalized)
	}
	item := model.WorkbenchItem{
		ID:          fmt.Sprintf("wb_%d", time.Now().UnixNano()),
		WorkspaceID: workspaceID,
		Category:    "常用网址",
		ItemType:    model.ItemTypeURL,
		Name:        initialName,
		Description: normalized,
		Target:      normalized,
	}
	if err := s.store.UpsertWorkbenchItem(ctx, item); err != nil {
		return model.WorkbenchItem{}, err
	}
	s.enrichURLAsync(item, initialName, onEnriched)
	return item, nil
}

// SaveItem validates, normalizes, persists, and schedules icon caching for a workbench shortcut.
func (s *WorkbenchService) SaveItem(ctx context.Context, item model.WorkbenchItem, onIconReady func()) (model.WorkbenchItem, error) {
	if s == nil || s.store == nil {
		return model.WorkbenchItem{}, errors.New("workbench store unavailable")
	}
	item.Name = strings.TrimSpace(item.Name)
	item.Target = strings.TrimSpace(item.Target)
	item.Category = strings.TrimSpace(item.Category)
	item.Description = strings.TrimSpace(item.Description)
	if item.Name == "" {
		return model.WorkbenchItem{}, errors.New("shortcut name is empty")
	}
	if item.Target == "" {
		return model.WorkbenchItem{}, errors.New("shortcut target is empty")
	}
	if item.WorkspaceID == "" {
		item.WorkspaceID = "default"
	}
	if item.Category == "" {
		item.Category = "常用"
	}
	if item.ItemType == "" {
		item.ItemType = model.ItemTypeApp
	}
	if item.ItemType == model.ItemTypeURL {
		item.Target = normalizeURLTarget(item.Target)
	}
	if item.ID == "" {
		item.ID = fmt.Sprintf("wb_%d", time.Now().UnixNano())
	}

	if err := s.store.UpsertWorkbenchItem(ctx, item); err != nil {
		return model.WorkbenchItem{}, err
	}

	if item.IconCacheFile == "" && s.iconCacheDir != "" {
		if item.ItemType == model.ItemTypeURL {
			s.enrichURLAsync(item, item.Name, onIconReady)
		} else {
			s.fetchLocalIconAsync(item, onIconReady)
		}
	}
	return item, nil
}

// AddFromMergedApp adds a discovered local application into the target workspace.
func (s *WorkbenchService) AddFromMergedApp(ctx context.Context, workspaceID, category string, app model.MergedApp) (model.WorkbenchItem, error) {
	if app.ExePath == "" {
		return model.WorkbenchItem{}, errors.New("application has no launchable target")
	}
	if workspaceID == "" {
		workspaceID = "default"
	}
	if category == "" {
		category = "常用应用"
	}
	item := model.WorkbenchItem{
		WorkspaceID:   workspaceID,
		Category:      category,
		ItemType:      model.ItemTypeApp,
		Name:          app.DisplayName,
		Description:   app.DisplayDescription,
		Target:        app.ExePath,
		Args:          app.CustomArgs,
		WorkingDir:    app.EffectiveWorkingDir,
		AppID:         app.AppID,
		IconCacheFile: app.IconCacheFile,
		RunAsAdmin:    app.RunAsAdmin,
	}
	return s.SaveItem(ctx, item, nil)
}

// DeleteItem deletes a workbench shortcut by ID.
func (s *WorkbenchService) DeleteItem(ctx context.Context, id string) error {
	if s == nil || s.store == nil {
		return errors.New("workbench store unavailable")
	}
	return s.store.DeleteWorkbenchItem(ctx, id)
}

// OpenItem launches an app, opens a URL in the default browser, or opens a folder in Explorer.
func (s *WorkbenchService) OpenItem(ctx context.Context, item model.WorkbenchItem) error {
	if s == nil || s.shell == nil {
		return errors.New("launcher unavailable")
	}
	switch item.ItemType {
	case model.ItemTypeURL:
		return s.shell.Launch(normalizeURLTarget(item.Target), "", "", false)
	case model.ItemTypeFolder:
		return s.shell.OpenFileLocation(item.Target)
	default:
		var err error
		if strings.HasPrefix(strings.ToLower(item.Target), "shell:appsfolder\\") {
			err = s.shell.LaunchUWP(item.Target, item.Args)
		} else {
			wd := strings.TrimSpace(item.WorkingDir)
			if wd == "" {
				wd = filepath.Dir(item.Target)
			}
			err = s.shell.Launch(item.Target, item.Args, wd, item.RunAsAdmin)
		}
		if err != nil {
			return err
		}
		if s.store != nil && item.AppID != "" {
			_ = s.store.RecordLaunch(ctx, item.AppID)
		}
		return nil
	}
}

func (s *WorkbenchService) fetchLocalIconAsync(item model.WorkbenchItem, onIconReady func()) {
	cacheFile := win32.IconCacheFilename("wb:" + item.ID + ":" + item.Target)
	dest := filepath.Join(s.iconCacheDir, cacheFile)

	go func() {
		if s.iconExtractor == nil {
			return
		}
		if err := s.iconExtractor.ExtractPNG(item.Target, item.Target, "", dest); err != nil {
			return
		}
		_ = s.store.UpdateWorkbenchItemIcon(context.Background(), item.ID, cacheFile)
		if onIconReady != nil {
			onIconReady()
		}
	}()
}

func (s *WorkbenchService) enrichURLAsync(item model.WorkbenchItem, initialName string, onEnriched func()) {
	go func() {
		client := &http.Client{Timeout: 5 * time.Second}
		title, desc, iconURL := fetchHTMLMetadata(client, item.Target)

		changed := false
		if title != "" && (item.Name == initialName || item.Name == hostDisplayName(item.Target)) {
			item.Name = shortenTitle(title)
			changed = true
		}
		if desc != "" && (item.Description == "" || item.Description == item.Target) {
			item.Description = desc
			changed = true
		}
		if s.iconCacheDir != "" && item.IconCacheFile == "" {
			cacheFile := win32.IconCacheFilename("wb:" + item.ID + ":" + item.Target)
			dest := filepath.Join(s.iconCacheDir, cacheFile)
			if fetchURLFaviconPNG(client, item.Target, iconURL, dest) {
				item.IconCacheFile = cacheFile
				changed = true
			}
		}

		if changed {
			_ = s.store.UpsertWorkbenchItem(context.Background(), item)
			if onEnriched != nil {
				onEnriched()
			}
		}
	}()
}

func fetchHTMLMetadata(client *http.Client, targetURL string) (title, desc, iconURL string) {
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Arca/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", ""
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "html") && !strings.Contains(ct, "xml") {
		return "", "", ""
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil || len(bodyBytes) == 0 {
		return "", "", ""
	}
	body := string(bodyBytes)

	if m := reHTMLTitle.FindStringSubmatch(body); len(m) == 2 {
		title = cleanHTMLText(m[1])
	}
	for _, tag := range reMetaTag.FindAllString(body, -1) {
		nameMatch := reAttrName.FindStringSubmatch(tag)
		contentMatch := reAttrContent.FindStringSubmatch(tag)
		if len(nameMatch) == 2 && len(contentMatch) == 2 {
			key := strings.ToLower(strings.TrimSpace(nameMatch[1]))
			if key == "description" || key == "og:description" {
				if v := cleanHTMLText(contentMatch[1]); v != "" {
					desc = v
					break
				}
			}
		}
	}
	baseURL := resp.Request.URL
	for _, tag := range reLinkTag.FindAllString(body, -1) {
		relMatch := reAttrRel.FindStringSubmatch(tag)
		hrefMatch := reAttrHref.FindStringSubmatch(tag)
		if len(relMatch) == 2 && len(hrefMatch) == 2 {
			rel := strings.ToLower(relMatch[1])
			if strings.Contains(rel, "icon") {
				if resolved, err := baseURL.Parse(strings.TrimSpace(hrefMatch[1])); err == nil {
					iconURL = resolved.String()
					break
				}
			}
		}
	}
	return title, desc, iconURL
}

func cleanHTMLText(s string) string {
	unescaped := html.UnescapeString(s)
	return strings.Join(strings.Fields(unescaped), " ")
}

func shortenTitle(title string) string {
	runes := []rune(strings.TrimSpace(title))
	if len(runes) > 36 {
		return string(runes[:35]) + "…"
	}
	return string(runes)
}

func parseInternetShortcutURL(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) > 4 && strings.EqualFold(trimmed[:4], "URL=") {
			return strings.TrimSpace(trimmed[4:])
		}
	}
	return ""
}

func looksLikeURL(s string) bool {
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return true
	}
	// Reject Windows drive paths like C:\... or UNC paths \\...
	if len(s) >= 2 && s[1] == ':' || strings.HasPrefix(s, `\\`) {
		return false
	}
	return strings.Contains(s, ".") && !strings.ContainsAny(s, " \t\r\n")
}

func hostDisplayName(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "" {
		return rawURL
	}
	return host
}

func folderDisplayName(dir string) string {
	clean := filepath.Clean(dir)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return clean
	}
	return base
}

func normalizeURLTarget(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, "://") {
		return trimmed
	}
	return "https://" + trimmed
}

func fetchURLFaviconPNG(client *http.Client, rawURL, discoveredIconURL, destPNGPath string) bool {
	u, err := url.Parse(normalizeURLTarget(rawURL))
	if err != nil || u.Host == "" {
		return false
	}
	var candidates []string
	if discoveredIconURL != "" {
		candidates = append(candidates, discoveredIconURL)
	}
	candidates = append(candidates,
		fmt.Sprintf("%s://%s/favicon.png", u.Scheme, u.Host),
		fmt.Sprintf("%s://%s/favicon.ico", u.Scheme, u.Host),
	)
	for _, favURL := range candidates {
		req, err := http.NewRequest(http.MethodGet, favURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Arca/1.0")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode != http.StatusOK || len(body) == 0 {
			continue
		}
		if pngBytes, ok := extractPNGFromFaviconBytes(body); ok {
			if err := os.MkdirAll(filepath.Dir(destPNGPath), 0o755); err != nil {
				return false
			}
			if err := os.WriteFile(destPNGPath, pngBytes, 0o644); err == nil {
				return true
			}
		}
	}
	return false
}

func extractPNGFromFaviconBytes(data []byte) ([]byte, bool) {
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		var out bytes.Buffer
		if err := png.Encode(&out, img); err == nil {
			return out.Bytes(), true
		}
	}
	if len(data) < 22 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return nil, false
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	for i := 0; i < count; i++ {
		off := 6 + i*16
		if off+16 > len(data) {
			break
		}
		size := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(data[off+12 : off+16]))
		if imgOff > 0 && size > 8 && imgOff+size <= len(data) {
			slice := data[imgOff : imgOff+size]
			if bytes.HasPrefix(slice, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
				return slice, true
			}
		}
	}
	return nil, false
}
