package model

import "time"

// NirSoftTool describes one utility in the offline pure-metadata catalog.
type NirSoftTool struct {
	Slug          string   `json:"slug"`
	Name          string   `json:"name"`
	ZhName        string   `json:"zh_name"`
	ZhDesc        string   `json:"zh_desc"`
	Category      string   `json:"category"`
	Tags          []string `json:"tags"`
	Version       string   `json:"version"`
	ExeName       string   `json:"exe_name"`
	URL64         string   `json:"url_64"`
	URL32         string   `json:"url_32"`
	HomeURL       string   `json:"home_url"`
	IsAVSensitive bool     `json:"is_av_sensitive"`
}

// NirSoftInstalled tracks a locally downloaded NirSoft tool in SQLite.
type NirSoftInstalled struct {
	ToolSlug         string
	AppID            string
	InstalledVersion string
	Arch             string
	InstallDir       string
	ExePath          string
	SHA256           string
	IsAVSensitive    bool
	InstalledAt      time.Time
	UpdatedAt        time.Time
}

// NirSoftToolView merges catalog metadata with local installation & icon state.
type NirSoftToolView struct {
	Tool          NirSoftTool
	Installed     bool
	HasUpdate     bool
	InstalledInfo NirSoftInstalled
	IconCacheFile string
}

