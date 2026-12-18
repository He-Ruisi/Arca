package win32

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IconExtractor extracts an application icon into a cached PNG file on disk.
type IconExtractor interface {
	ExtractPNG(iconSource, exePath, installLocation, destPNGPath string) error
}

// IconCacheFilename returns a deterministic PNG cache filename for an application key.
func IconCacheFilename(key string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(key))))
	return hex.EncodeToString(sum[:16]) + ".png"
}

// ParseDisplayIconPath parses a Windows DisplayIcon value (such as `"C:\App\app.exe",-101`)
// into a cleaned file path and resource index.
func ParseDisplayIconPath(displayIcon string) (string, int) {
	s := strings.TrimSpace(displayIcon)
	if s == "" {
		return "", 0
	}
	s = expandWindowsEnvVars(s)

	var pathPart string
	var rest string
	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			pathPart = s[1 : 1+end]
			rest = strings.TrimSpace(s[2+end:])
		} else {
			pathPart = strings.Trim(s, `"`)
		}
	} else {
		if idx := strings.LastIndex(s, ","); idx > 0 {
			suffix := strings.TrimSpace(s[idx+1:])
			if isSignedInt(suffix) {
				pathPart = s[:idx]
				rest = "," + suffix
			}
		}
		if pathPart == "" {
			pathPart = s
		}
	}

	idx := 0
	if strings.HasPrefix(rest, ",") {
		if parsed, err := strconv.Atoi(strings.TrimSpace(rest[1:])); err == nil {
			idx = parsed
		}
	}
	pathPart = strings.TrimSpace(strings.Trim(pathPart, `"`))
	if pathPart == "" {
		return "", idx
	}
	return filepath.Clean(pathPart), idx
}

// FindFallbackExeInDir searches installLocation (up to depth 2) for a likely main executable,
// ignoring common installer/uninstaller/updater binaries.
func FindFallbackExeInDir(installLocation, displayName string) string {
	root := cleanPathValue(installLocation)
	if root == "" || IsUnsafeRootDir(root) {
		return ""
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ""
	}

	nameTokens := tokenizeName(displayName)
	var bestPath string
	var bestScore int64 = -1

	rootDepth := pathDepth(root)
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if pathDepth(path)-rootDepth >= 2 {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".exe") {
			return nil
		}
		if IsNoiseExecutable(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		score := fi.Size() / 1024
		if pathDepth(path)-rootDepth == 1 {
			score += 500
		}
		baseLower := strings.ToLower(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())))
		for _, tok := range nameTokens {
			if strings.Contains(baseLower, tok) {
				score += 100_000
				break
			}
		}
		if score > bestScore {
			bestScore = score
			bestPath = path
		}
		return nil
	})

	return bestPath
}

// IsNoiseExecutable reports whether filename matches common installer/uninstaller/updater noise.
func IsNoiseExecutable(filename string) bool {
	lower := strings.ToLower(filename)
	noisePrefixes := []string{"unins", "uninstall", "setup", "update", "updater", "crashreporter", "crashpad", "elevate", "vc_redist", "dotnet"}
	for _, p := range noisePrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return lower == "helper.exe"
}

func tokenizeName(displayName string) []string {
	cleaned := strings.ToLower(displayName)
	parts := strings.FieldsFunc(cleaned, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	var tokens []string
	for _, p := range parts {
		if len(p) >= 3 {
			tokens = append(tokens, p)
		}
	}
	return tokens
}

func pathDepth(p string) int {
	clean := filepath.Clean(p)
	if clean == "." || clean == string(filepath.Separator) {
		return 0
	}
	return strings.Count(clean, string(filepath.Separator))
}

