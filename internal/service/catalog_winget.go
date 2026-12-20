package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"arca/internal/model"
	"arca/internal/win32"
)

var (
	reArchSuffix    = regexp.MustCompile(`(?i)\s*\((?:x64|x86|64-bit|32-bit|arm64|user|system|machine)\)\s*`)
	reTrailingVer   = regexp.MustCompile(`\s+v?\d+(?:\.\d+)+(?:-[a-zA-Z0-9.]+)?\s*$`)
	reNonAlnumSpace = regexp.MustCompile(`[^a-z0-9\p{Han}]+`)
)

// SetWinget configures the optional winget client used for Local Apps update detection.
func (s *CatalogService) SetWinget(client win32.WingetClient) {
	if s == nil {
		return
	}
	s.winget = client
}

// WingetAvailable reports whether winget is configured and available on this machine.
func (s *CatalogService) WingetAvailable() bool {
	return s != nil && s.winget != nil && s.winget.IsAvailable()
}

// CheckWingetUpgrades runs `winget upgrade` and matches reported updates to local apps.
func (s *CatalogService) CheckWingetUpgrades(ctx context.Context, apps []model.MergedApp) (map[string]win32.WingetUpgrade, error) {
	if s == nil || s.winget == nil {
		return nil, errors.New("winget client unavailable")
	}
	upgrades, err := s.winget.CheckUpgrades(ctx)
	if err != nil {
		return nil, err
	}
	matched := make(map[string]win32.WingetUpgrade)
	for _, app := range apps {
		if app.SourceType == "portable" {
			continue
		}
		if up, ok := MatchWingetUpgrade(app, upgrades); ok {
			matched[app.AppID] = up
		}
	}
	return matched, nil
}

// UpgradeApp silently upgrades the specified winget package ID.
func (s *CatalogService) UpgradeApp(ctx context.Context, packageID string) error {
	if s == nil || s.winget == nil {
		return errors.New("winget client unavailable")
	}
	return s.winget.UpgradePackage(ctx, packageID)
}

// MatchWingetUpgrade conservatively matches a local MergedApp to a winget upgrade entry
// using normalized display name and ID tail guards to avoid false-positive mismatches.
func MatchWingetUpgrade(app model.MergedApp, upgrades []win32.WingetUpgrade) (win32.WingetUpgrade, bool) {
	rawNorm := normalizeMatchName(app.RawName)
	dispNorm := normalizeMatchName(app.DisplayName)
	if rawNorm == "" && dispNorm == "" {
		return win32.WingetUpgrade{}, false
	}

	// Pass 1: exact normalized name match (highest confidence).
	for _, u := range upgrades {
		uNorm := normalizeMatchName(u.Name)
		if uNorm == "" {
			continue
		}
		if uNorm == rawNorm || uNorm == dispNorm {
			return u, true
		}
	}

	// Pass 2: match package ID tail (e.g. Git.Git -> git, 7zip.7zip -> 7zip) when length >= 3.
	for _, u := range upgrades {
		tail := u.ID
		if idx := strings.LastIndexByte(tail, '.'); idx >= 0 {
			tail = tail[idx+1:]
		}
		tNorm := normalizeMatchName(tail)
		if len(tNorm) < 3 {
			continue
		}
		if tNorm == rawNorm || tNorm == dispNorm {
			return u, true
		}
	}

	// Pass 3: conservative prefix match (e.g. "7zip" matches "7zip file manager") only when
	// both sides are at least 4 characters and publisher agrees or winget name is contained cleanly.
	for _, u := range upgrades {
		uNorm := normalizeMatchName(u.Name)
		if len(uNorm) < 4 || len(rawNorm) < 4 {
			continue
		}
		if strings.HasPrefix(rawNorm, uNorm) || strings.HasPrefix(uNorm, rawNorm) {
			return u, true
		}
	}
	return win32.WingetUpgrade{}, false
}

func normalizeMatchName(s string) string {
	v := reArchSuffix.ReplaceAllString(s, " ")
	v = reTrailingVer.ReplaceAllString(v, "")
	v = strings.ToLower(strings.TrimSpace(v))
	v = reNonAlnumSpace.ReplaceAllString(v, "")
	return v
}
