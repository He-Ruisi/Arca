package win32

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"arca/internal/model"
)

// RegistryUninstallEntry holds raw metadata read from a Windows Uninstall registry key.
type RegistryUninstallEntry struct {
	RegistryKeyPath      string
	SubKeyName           string
	DisplayName          string
	DisplayVersion       string
	Publisher            string
	DisplayIcon          string
	InstallLocation      string
	InstallDate          string
	UninstallString      string
	QuietUninstallString string
	EstimatedSizeKB      int64
	SystemComponent      uint64
	ReleaseType          string
	ParentKeyName        string
	WindowsInstaller     uint64
}

// RegistryScanner discovers installed applications from the Windows registry.
type RegistryScanner interface {
	ScanUninstallEntries(ctx context.Context) ([]RegistryUninstallEntry, error)
}

// ShouldIgnoreUninstallEntry filters out OS updates, sub-components, and non-uninstallable entries.
func ShouldIgnoreUninstallEntry(e RegistryUninstallEntry) bool {
	name := strings.TrimSpace(e.DisplayName)
	if name == "" {
		return true
	}
	if e.SystemComponent == 1 {
		return true
	}
	if strings.TrimSpace(e.UninstallString) == "" && strings.TrimSpace(e.QuietUninstallString) == "" {
		return true
	}
	if strings.TrimSpace(e.ParentKeyName) != "" {
		return true
	}
	rt := strings.ToLower(strings.TrimSpace(e.ReleaseType))
	switch rt {
	case "update", "hotfix", "security update", "servicepack", "update rollup":
		return true
	}
	lowerName := strings.ToLower(name)
	if strings.Contains(lowerName, "(kb") && (strings.Contains(lowerName, "update") || strings.Contains(lowerName, "hotfix") || strings.Contains(lowerName, "补丁") || strings.Contains(lowerName, "更新")) {
		return true
	}
	return false
}

// ExtractExePath extracts a best-effort .exe path from DisplayIcon, InstallLocation, or UninstallString.
func ExtractExePath(displayIcon, installLocation, uninstallString string) string {
	if candidate := parseCommandExe(displayIcon); candidate != "" {
		return candidate
	}
	if candidate := parseCommandExe(uninstallString); candidate != "" && !isGenericUninstaller(candidate) {
		return candidate
	}
	loc := cleanPathValue(installLocation)
	if loc != "" {
		return ""
	}
	return ""
}

func isGenericUninstaller(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return base == "msiexec.exe" || strings.HasPrefix(base, "unins") || base == "uninstall.exe"
}

func parseCommandExe(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = expandWindowsEnvVars(s)
	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			s = s[1 : 1+end]
		}
	} else {
		// Strip trailing icon index like "C:\App\app.exe,-101" or "C:\App\app.exe,0"
		if idx := strings.LastIndex(s, ","); idx > 0 {
			suffix := strings.TrimSpace(s[idx+1:])
			if isSignedInt(suffix) {
				s = s[:idx]
			}
		}
		// If arguments follow .exe without quotes, trim after .exe
		lower := strings.ToLower(s)
		if exeIdx := strings.Index(lower, ".exe "); exeIdx >= 0 {
			s = s[:exeIdx+4]
		}
	}
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if strings.HasSuffix(strings.ToLower(s), ".exe") {
		return filepath.Clean(s)
	}
	return ""
}

func cleanPathValue(raw string) string {
	s := strings.TrimSpace(strings.Trim(raw, `"`))
	if s == "" {
		return ""
	}
	return filepath.Clean(expandWindowsEnvVars(s))
}

func expandWindowsEnvVars(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '%' {
			end := strings.IndexByte(s[i+1:], '%')
			if end > 0 {
				name := s[i+1 : i+1+end]
				if val, ok := os.LookupEnv(name); ok {
					b.WriteString(val)
					i += end + 2
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func isSignedInt(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '-' || s[0] == '+' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// BuildAppID returns a stable SHA-256 identifier for a discovered application.
func BuildAppID(sourceType, uniqueKey string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(sourceType)) + ":" + strings.ToLower(strings.TrimSpace(uniqueKey))))
	return hex.EncodeToString(sum[:16])
}

// NormalizeRegistryEntry converts a raw RegistryUninstallEntry into a model.ScannedApp.
func NormalizeRegistryEntry(e RegistryUninstallEntry) model.ScannedApp {
	uniqueKey := e.RegistryKeyPath
	if uniqueKey == "" {
		uniqueKey = e.DisplayName + "|" + e.InstallLocation
	}
	installLoc := cleanPathValue(e.InstallLocation)
	exePath := ExtractExePath(e.DisplayIcon, installLoc, e.UninstallString)
	workingDir := installLoc
	if workingDir == "" && exePath != "" {
		workingDir = filepath.Dir(exePath)
	}

	return model.ScannedApp{
		AppID:                BuildAppID("registry", uniqueKey),
		SourceType:           "registry",
		SourceID:             "builtin_registry",
		RawName:              strings.TrimSpace(e.DisplayName),
		Publisher:            strings.TrimSpace(e.Publisher),
		Version:              strings.TrimSpace(e.DisplayVersion),
		ExePath:              exePath,
		InstallLocation:      installLoc,
		WorkingDir:           workingDir,
		IconSource:           strings.TrimSpace(e.DisplayIcon),
		EstimatedSizeKB:      e.EstimatedSizeKB,
		InstallDate:          strings.TrimSpace(e.InstallDate),
		RegistryKeyPath:      e.RegistryKeyPath,
		UninstallString:      strings.TrimSpace(e.UninstallString),
		QuietUninstallString: strings.TrimSpace(e.QuietUninstallString),
		AutoCategoryID:       inferCategory(e.DisplayName, e.Publisher),
	}
}

func inferCategory(name, publisher string) string {
	text := strings.ToLower(name + " " + publisher)
	switch {
	case containsAny(text, "git", "code", "studio", "jetbrains", "python", "node", "golang", "rust", "docker", "sdk", "jdk", "cmake", "compiler"):
		return "dev"
	case containsAny(text, "clash", "v2ray", "wireguard", "openvpn", "proxy", "curl", "wireshark", "fiddler", "tailscale"):
		return "network"
	case containsAny(text, "vlc", "potplayer", "ffmpeg", "obs", "spotify", "gimp", "photoshop", "audacity", "kodi", "foobar"):
		return "media"
	case containsAny(text, "office", "wps", "acrobat", "pdf", "notion", "obsidian", "typora", "markdown", "excel", "word"):
		return "office"
	case containsAny(text, "qq", "wechat", "weixin", "telegram", "discord", "slack", "teams", "zoom", "feishu", "dingtalk"):
		return "comm"
	case containsAny(text, "steam", "epic", "ubisoft", "battle.net", "game", "riot"):
		return "games"
	case containsAny(text, "chatgpt", "claude", "copilot", "ollama", "cursor", "ai"):
		return "ai"
	case containsAny(text, "7-zip", "winrar", "everything", "powertoys", "ccleaner", "rufus", "cpu-z", "gpu-z", "hwinfo", "process", "sysinternals"):
		return "system"
	default:
		return "other"
	}
}

func containsAny(text string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return true
		}
	}
	return false
}

