package uninstaller

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"arca/internal/model"
	"arca/internal/win32"
)

// LeftoverItem represents one candidate leftover directory or registry key discovered after uninstall.
type LeftoverItem struct {
	Kind       string // "dir" | "registry"
	Path       string
	Confidence string // "high" | "medium"
	SizeKB     int64
	Selected   bool
}

var protectedVendorRoots = map[string]bool{
	"microsoft":             true,
	"microsoft corporation": true,
	"windows":               true,
	"google":                true,
	"apple":                 true,
	"adobe":                 true,
	"common files":          true,
	"windowsapps":           true,
}

// ScanLeftovers performs a conservative scan for leftover folders and registry keys
// belonging to app, strictly guarding against protected system and shared vendor paths.
func ScanLeftovers(ctx context.Context, app model.MergedApp, runner win32.UninstallRunner) []LeftoverItem {
	return scanLeftoversWithRoots(ctx, app, runner, defaultAppDataRoots())
}

func scanLeftoversWithRoots(ctx context.Context, app model.MergedApp, runner win32.UninstallRunner, appDataRoots []string) []LeftoverItem {
	var items []LeftoverItem
	seenDirs := make(map[string]bool)

	addDir := func(dir, confidence string) {
		clean := strings.TrimSpace(dir)
		if clean == "" {
			return
		}
		clean = filepath.Clean(clean)
		if win32.IsUnsafeRootDir(clean) || isProtectedAppSubdir(clean) {
			return
		}
		norm := strings.ToLower(clean)
		if seenDirs[norm] {
			return
		}
		info, err := os.Stat(clean)
		if err != nil || !info.IsDir() {
			return
		}
		seenDirs[norm] = true
		items = append(items, LeftoverItem{
			Kind:       "dir",
			Path:       clean,
			Confidence: confidence,
			SizeKB:     win32.EstimateDirSizeKB(ctx, clean, 1500),
			Selected:   confidence == "high",
		})
	}

	if app.InstallLocation != "" {
		addDir(app.InstallLocation, "high")
	}

	appNames := candidateFolderNames(app.RawName, app.DisplayName)
	pubClean := sanitizeFolderToken(app.Publisher)

	for _, root := range appDataRoots {
		if root == "" {
			continue
		}
		for _, name := range appNames {
			addDir(filepath.Join(root, name), "medium")
			if pubClean != "" && !protectedVendorRoots[strings.ToLower(pubClean)] {
				addDir(filepath.Join(root, pubClean, name), "high")
			}
		}
	}

	if runner != nil {
		seenReg := make(map[string]bool)
		addReg := func(keyPath, confidence string) {
			norm := strings.ToLower(strings.TrimSpace(keyPath))
			if norm == "" || seenReg[norm] {
				return
			}
			if runner.RegistryKeyExists(keyPath) {
				seenReg[norm] = true
				items = append(items, LeftoverItem{
					Kind:       "registry",
					Path:       keyPath,
					Confidence: confidence,
					Selected:   confidence == "high",
				})
			}
		}
		if app.RegistryKeyPath != "" {
			addReg(app.RegistryKeyPath, "high")
		}
		for _, name := range appNames {
			if pubClean != "" && !protectedVendorRoots[strings.ToLower(pubClean)] {
				addReg(`HKEY_CURRENT_USER\Software\`+pubClean+`\`+name, "high")
				addReg(`HKEY_LOCAL_MACHINE\SOFTWARE\`+pubClean+`\`+name, "medium")
			}
			addReg(`HKEY_CURRENT_USER\Software\`+name, "medium")
		}
	}

	return items
}

func defaultAppDataRoots() []string {
	var roots []string
	for _, env := range []string{"APPDATA", "LOCALAPPDATA", "ProgramData"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			roots = append(roots, filepath.Clean(v))
		}
	}
	return roots
}

func candidateFolderNames(rawName, displayName string) []string {
	seen := make(map[string]bool)
	var names []string
	add := func(s string) {
		token := sanitizeFolderToken(s)
		if len(token) < 3 {
			return
		}
		if protectedVendorRoots[strings.ToLower(token)] {
			return
		}
		key := strings.ToLower(token)
		if !seen[key] {
			seen[key] = true
			names = append(names, token)
		}
	}
	add(rawName)
	add(stripVersionSuffix(rawName))
	add(displayName)
	return names
}

func stripVersionSuffix(name string) string {
	fields := strings.Fields(name)
	for len(fields) > 1 {
		last := fields[len(fields)-1]
		if strings.HasPrefix(last, "(") || (len(last) > 0 && last[0] >= '0' && last[0] <= '9') || strings.HasPrefix(strings.ToLower(last), "v") && len(last) > 1 && last[1] >= '0' && last[1] <= '9' {
			fields = fields[:len(fields)-1]
			continue
		}
		break
	}
	return strings.Join(fields, " ")
}

func sanitizeFolderToken(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.ContainsAny(trimmed, `\/:*?"<>|`) {
		return ""
	}
	return trimmed
}

func isProtectedAppSubdir(dir string) bool {
	base := strings.ToLower(filepath.Base(filepath.Clean(dir)))
	return protectedVendorRoots[base]
}

