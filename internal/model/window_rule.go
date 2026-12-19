package model

import "time"

// WindowRule configures automatic window hosting and hotkey behavior for a process or app.
type WindowRule struct {
	ID              string
	AppID           string
	Name            string
	MatchProcess    string
	MatchTitleRegex string
	AutoHideOnStart bool
	MinimizeOnClose bool
	AlwaysOnTop     bool
	Hotkey          string
	Enabled         bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

