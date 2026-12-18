package scanner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"arca/internal/model"
	"arca/internal/win32"
)

var skippedPortableDirs = map[string]bool{
	".git":        true,
	"node_modules": true,
	"__pycache__": true,
	"cache":       true,
	"temp":        true,
	"tmp":         true,
	"logs":        true,
	"$recycle.bin": true,
	"windows":     true,
}

// ScanPortableDir scans a user-configured portable software folder for executable apps.
func ScanPortableDir(ctx context.Context, src model.ScanSource) ([]model.ScannedApp, error) {
	root := filepath.Clean(strings.TrimSpace(src.Path))
	if root == "" || root == "." {
		return nil, errors.New("empty portable scan directory")
	}
	if win32.IsUnsafeRootDir(root) {
		return nil, errors.New("refusing to scan protected system root directory")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("portable scan path is not a directory")
	}

	maxDepth := src.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 3
	}
	if !src.Recursive {
		maxDepth = 1
	}

	rootDepth := portablePathDepth(root)
	var apps []model.ScannedApp
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if path != root {
				if skippedPortableDirs[strings.ToLower(d.Name())] {
					return filepath.SkipDir
				}
				if portablePathDepth(path)-rootDepth >= maxDepth {
					return filepath.SkipDir
				}
			}
			return nil
		}

		if !strings.EqualFold(filepath.Ext(d.Name()), ".exe") {
			return nil
		}
		if isPortableNoiseExe(d.Name()) {
			return nil
		}

		dir := filepath.Dir(path)
		stem := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		var sizeKB int64
		if fi, err := d.Info(); err == nil && fi.Size() > 0 {
			sizeKB = max(1, fi.Size()/1024)
		}

		apps = append(apps, model.ScannedApp{
			AppID:           win32.BuildAppID("portable", path),
			SourceType:      "portable",
			SourceID:        src.ID,
			RawName:         stem,
			ExePath:         path,
			InstallLocation: dir,
			WorkingDir:      dir,
			IconSource:      path,
			EstimatedSizeKB: sizeKB,
			AutoCategoryID:  "other",
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apps, nil
}

func isPortableNoiseExe(name string) bool {
	if win32.IsNoiseExecutable(name) {
		return true
	}
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "installer")
}

func portablePathDepth(p string) int {
	clean := filepath.Clean(p)
	if clean == "." || clean == string(filepath.Separator) {
		return 0
	}
	return strings.Count(clean, string(filepath.Separator))
}

