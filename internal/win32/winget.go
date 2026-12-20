package win32

import "context"

// WingetUpgrade describes an available package update reported by `winget upgrade`.
type WingetUpgrade struct {
	Name      string
	ID        string
	Version   string
	Available string
	Source    string
}

// WingetClient exposes winget upgrade discovery and silent package updates.
type WingetClient interface {
	IsAvailable() bool
	CheckUpgrades(ctx context.Context) ([]WingetUpgrade, error)
	UpgradePackage(ctx context.Context, packageID string) error
}
