//go:build windows

package win32

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

type uninstallRoot struct {
	root   registry.Key
	prefix string
	path   string
	access uint32
}

var defaultUninstallRoots = []uninstallRoot{
	{
		root:   registry.LOCAL_MACHINE,
		prefix: "HKEY_LOCAL_MACHINE",
		path:   `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
		access: registry.READ | registry.WOW64_64KEY,
	},
	{
		root:   registry.LOCAL_MACHINE,
		prefix: "HKEY_LOCAL_MACHINE",
		path:   `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
		access: registry.READ | registry.WOW64_32KEY,
	},
	{
		root:   registry.CURRENT_USER,
		prefix: "HKEY_CURRENT_USER",
		path:   `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
		access: registry.READ,
	},
}

// WindowsRegistryScanner reads installed applications from the three standard Windows Uninstall keys.
type WindowsRegistryScanner struct{}

// NewRegistryScanner returns a RegistryScanner backed by the Windows registry.
func NewRegistryScanner() RegistryScanner {
	return &WindowsRegistryScanner{}
}

// ScanUninstallEntries reads and deduplicates uninstall entries across HKLM (64/32) and HKCU.
func (s *WindowsRegistryScanner) ScanUninstallEntries(ctx context.Context) ([]RegistryUninstallEntry, error) {
	seen := make(map[string]struct{})
	var entries []RegistryUninstallEntry

	for _, r := range defaultUninstallRoots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key, err := registry.OpenKey(r.root, r.path, r.access)
		if err != nil {
			// A missing HKCU or WOW6432Node key is normal on some environments.
			continue
		}
		subKeys, err := key.ReadSubKeyNames(-1)
		_ = key.Close()
		if err != nil {
			continue
		}

		for _, subName := range subKeys {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			fullSubPath := r.path + `\` + subName
			subKey, err := registry.OpenKey(r.root, fullSubPath, r.access)
			if err != nil {
				continue
			}
			entry := readUninstallEntry(subKey, r.prefix+`\`+fullSubPath, subName)
			_ = subKey.Close()

			if ShouldIgnoreUninstallEntry(entry) {
				continue
			}
			dedupKey := dedupRegistryKey(entry)
			if _, exists := seen[dedupKey]; exists {
				continue
			}
			seen[dedupKey] = struct{}{}
			entries = append(entries, entry)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].DisplayName) < strings.ToLower(entries[j].DisplayName)
	})
	return entries, nil
}

func readUninstallEntry(k registry.Key, fullPath, subName string) RegistryUninstallEntry {
	sizeKB, _, _ := k.GetIntegerValue("EstimatedSize")
	sysComp, _, _ := k.GetIntegerValue("SystemComponent")
	winInst, _, _ := k.GetIntegerValue("WindowsInstaller")
	return RegistryUninstallEntry{
		RegistryKeyPath:      fullPath,
		SubKeyName:           subName,
		DisplayName:          readStringValue(k, "DisplayName"),
		DisplayVersion:       readStringValue(k, "DisplayVersion"),
		Publisher:            readStringValue(k, "Publisher"),
		DisplayIcon:          readStringValue(k, "DisplayIcon"),
		InstallLocation:      readStringValue(k, "InstallLocation"),
		InstallDate:          readStringValue(k, "InstallDate"),
		UninstallString:      readStringValue(k, "UninstallString"),
		QuietUninstallString: readStringValue(k, "QuietUninstallString"),
		EstimatedSizeKB:      int64(sizeKB),
		SystemComponent:      sysComp,
		ReleaseType:          readStringValue(k, "ReleaseType"),
		ParentKeyName:        readStringValue(k, "ParentKeyName"),
		WindowsInstaller:     winInst,
	}
}

func readStringValue(k registry.Key, name string) string {
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func dedupRegistryKey(e RegistryUninstallEntry) string {
	name := strings.ToLower(strings.TrimSpace(e.DisplayName))
	ver := strings.ToLower(strings.TrimSpace(e.DisplayVersion))
	loc := strings.ToLower(strings.TrimSpace(e.InstallLocation))
	if loc != "" {
		return fmt.Sprintf("%s|%s|%s", name, ver, loc)
	}
	return fmt.Sprintf("%s|%s|%s", name, ver, strings.ToLower(strings.TrimSpace(e.SubKeyName)))
}

