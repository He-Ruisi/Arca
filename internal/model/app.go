package model

import "time"

// ScanSource represents a configured application discovery source.
type ScanSource struct {
	ID            string
	SourceType    string // "registry" | "uwp" | "portable_dir" | "nirsoft_dir"
	Name          string
	Path          string
	Recursive     bool
	MaxDepth      int
	Enabled       bool
	LastScannedAt *time.Time
	CreatedAt     time.Time
}

// Category represents a sidebar application category.
type Category struct {
	ID        string
	Name      string
	Icon      string
	SortOrder int
	IsSystem  bool
}

// ScannedApp holds machine-discovered application metadata stored in scanned_apps.
type ScannedApp struct {
	AppID                string
	SourceType           string // "registry" | "uwp" | "portable" | "nirsoft"
	SourceID             string
	RawName              string
	Publisher            string
	Version              string
	Description          string
	ExePath              string
	InstallLocation      string
	WorkingDir           string
	IconSource           string
	IconCacheFile        string
	EstimatedSizeKB      int64
	InstallDate          string
	RegistryKeyPath      string
	UninstallString      string
	QuietUninstallString string
	UWPPackageFullName   string
	UWPAppUserModelID    string
	AutoCategoryID       string
	IsMissing            bool
}

// UserOverride holds user-edited application preferences stored separately from scanned_apps.
type UserOverride struct {
	AppID             string
	CustomName        *string
	CustomDescription *string
	CategoryID        *string
	CustomArgs        string
	CustomWorkingDir  string
	RunAsAdmin        bool
	IsFavorite        bool
	IsHidden          bool
	LaunchCount       int
	LastLaunchedAt    *time.Time
}

// MergedApp represents the effective view combining scanned_apps and user_overrides.
type MergedApp struct {
	AppID                string
	SourceType           string
	SourceID             string
	DisplayName          string
	RawName              string
	Publisher            string
	Version              string
	DisplayDescription   string
	CategoryID           string
	ExePath              string
	InstallLocation      string
	WorkingDir           string
	EffectiveWorkingDir  string
	IconCacheFile        string
	EstimatedSizeKB      int64
	InstallDate          string
	RegistryKeyPath      string
	UninstallString      string
	QuietUninstallString string
	UWPPackageFullName   string
	UWPAppUserModelID    string
	CustomArgs           string
	RunAsAdmin           bool
	IsFavorite           bool
	IsHidden             bool
	LaunchCount          int
	LastLaunchedAt       *time.Time
	IsMissing            bool
}

// AppSort specifies ordering for ListMergedApps.
type AppSort string

const (
	SortByName     AppSort = "name"
	SortByMostUsed AppSort = "most_used"
	SortByRecent   AppSort = "recent"
	SortBySize     AppSort = "size"
)

// AppFilter constrains queries against v_apps_merged.
type AppFilter struct {
	SourceType    string
	CategoryID    string
	OnlyFavorites bool
	IncludeHidden bool
	SearchQuery   string
	SortBy        AppSort
}

