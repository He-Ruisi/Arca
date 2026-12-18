package model

import "time"

// WorkbenchItemType identifies the kind of shortcut stored on the Workbench.
type WorkbenchItemType string

const (
	ItemTypeApp    WorkbenchItemType = "app"
	ItemTypeURL    WorkbenchItemType = "url"
	ItemTypeFolder WorkbenchItemType = "folder"
)

// Workspace groups related shortcuts in the Workbench sidebar.
type Workspace struct {
	ID        string
	Name      string
	SortOrder int
	CreatedAt time.Time
}

// WorkbenchItem represents a shortcut card (app, URL, or folder) inside a workspace.
type WorkbenchItem struct {
	ID            string
	WorkspaceID   string
	Category      string
	ItemType      WorkbenchItemType
	Name          string
	Description   string
	Target        string
	Args          string
	WorkingDir    string
	AppID         string
	IconCacheFile string
	RunAsAdmin    bool
	SortOrder     int
	CreatedAt     time.Time
}

