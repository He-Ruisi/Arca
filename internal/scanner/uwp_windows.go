//go:build windows

package scanner

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"arca/internal/model"
	"arca/internal/shellapp"
	"arca/internal/win32"
)

// WindowsUWPScanner combines shellapp enumeration with optional Get-AppxPackage metadata.
type WindowsUWPScanner struct{}

// NewUWPScanner returns a UWPScanner backed by Windows Shell & Appx metadata.
func NewUWPScanner() UWPScanner {
	return &WindowsUWPScanner{}
}

// ScanUWP enumerates packaged Microsoft Store apps and enriches package details when available.
func (s *WindowsUWPScanner) ScanUWP(ctx context.Context) ([]model.ScannedApp, error) {
	shellApps, err := shellapp.Enumerate(ctx)
	if err != nil {
		return nil, err
	}

	appxMap := queryAppxMetadata(ctx)
	apps := make([]model.ScannedApp, 0)
	for _, app := range shellApps {
		if !shellapp.IsPath(app.Path) {
			continue
		}
		aumid := shellapp.ID(app.Path)
		if aumid == "" {
			continue
		}
		scanned := model.ScannedApp{
			AppID:             win32.BuildAppID("uwp", aumid),
			SourceType:        "uwp",
			SourceID:          "builtin_uwp",
			RawName:           app.Name,
			ExePath:           app.Path,
			IconSource:        app.Path,
			UWPAppUserModelID: aumid,
			AutoCategoryID:    "other",
		}
		if family, _, ok := strings.Cut(aumid, "!"); ok {
			if pkg, found := appxMap[strings.ToLower(family)]; found {
				scanned.UWPPackageFullName = pkg.PackageFullName
				scanned.Version = strings.TrimSpace(pkg.Version)
				scanned.Publisher = strings.TrimSpace(pkg.PublisherDisplayName)
				scanned.InstallLocation = strings.TrimSpace(pkg.InstallLocation)
			}
		}
		apps = append(apps, scanned)
	}
	return apps, nil
}

func queryAppxMetadata(ctx context.Context) map[string]appxPackageInfo {
	psCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(psCtx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden",
		"-Command",
		`Get-AppxPackage | Where-Object { -not $_.IsFramework -and -not $_.NonRemovable } | Select-Object PackageFamilyName,PackageFullName,@{Name='Version';Expression={$_.Version.ToString()}},PublisherDisplayName,InstallLocation | ConvertTo-Json -Compress`,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseAppxPackagesJSON(out)
}

