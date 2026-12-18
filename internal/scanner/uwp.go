package scanner

import (
	"context"
	"encoding/json"
	"strings"

	"arca/internal/model"
)

// UWPScanner discovers installed Microsoft Store / UWP applications.
type UWPScanner interface {
	ScanUWP(ctx context.Context) ([]model.ScannedApp, error)
}

type appxPackageInfo struct {
	PackageFamilyName    string `json:"PackageFamilyName"`
	PackageFullName      string `json:"PackageFullName"`
	Version              string `json:"Version"`
	PublisherDisplayName string `json:"PublisherDisplayName"`
	InstallLocation      string `json:"InstallLocation"`
}

// parseAppxPackagesJSON parses PowerShell `ConvertTo-Json` output, handling both a single
// JSON object and a JSON array.
func parseAppxPackagesJSON(raw []byte) map[string]appxPackageInfo {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var list []appxPackageInfo
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
			return nil
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var single appxPackageInfo
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil
		}
		list = append(list, single)
	}
	out := make(map[string]appxPackageInfo, len(list))
	for _, pkg := range list {
		if pkg.PackageFamilyName != "" {
			out[strings.ToLower(pkg.PackageFamilyName)] = pkg
		}
	}
	return out
}

