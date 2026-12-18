//go:build windows

package win32

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"

	"arca/internal/shellapp"
)

// WindowsIconExtractor extracts icons from executables or .ico files into PNG cache files.
type WindowsIconExtractor struct{}

// NewIconExtractor returns an IconExtractor backed by Windows Shell icon extraction.
func NewIconExtractor() IconExtractor {
	return &WindowsIconExtractor{}
}

// ExtractPNG extracts a 64x64 icon from iconSource, exePath, or installLocation and writes it to destPNGPath.
func (e *WindowsIconExtractor) ExtractPNG(iconSource, exePath, installLocation, destPNGPath string) error {
	if destPNGPath == "" {
		return errors.New("destination PNG path is empty")
	}
	if info, err := os.Stat(destPNGPath); err == nil && info.Size() > 0 {
		return nil
	}

	candidates := collectIconCandidates(iconSource, exePath, installLocation)
	if len(candidates) == 0 {
		return errors.New("no valid icon source found")
	}

	var lastErr error
	for _, candidate := range candidates {
		rgba, err := shellapp.Icon(candidate, 64)
		if err != nil {
			lastErr = err
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destPNGPath), 0o755); err != nil {
			return err
		}
		tmpFile, err := os.CreateTemp(filepath.Dir(destPNGPath), "icon-*.tmp")
		if err != nil {
			return err
		}
		tmpPath := tmpFile.Name()
		encodeErr := png.Encode(tmpFile, rgba)
		closeErr := tmpFile.Close()
		if encodeErr != nil {
			_ = os.Remove(tmpPath)
			return encodeErr
		}
		if closeErr != nil {
			_ = os.Remove(tmpPath)
			return closeErr
		}
		if err := os.Rename(tmpPath, destPNGPath); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		return nil
	}

	if lastErr != nil {
		return lastErr
	}
	return errors.New("failed to extract icon")
}

func collectIconCandidates(iconSource, exePath, installLocation string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}

	parsedIcon, _ := ParseDisplayIconPath(iconSource)
	add(parsedIcon)
	add(cleanPathValue(exePath))
	if fallback := FindFallbackExeInDir(installLocation, ""); fallback != "" {
		add(fallback)
	}
	return out
}

