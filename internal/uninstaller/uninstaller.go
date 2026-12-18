package uninstaller

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/win32"
)

// Service orchestrates standard tracked uninstalls, safe leftover scans/cleanups,
// force removals, and portable software recycling.
type Service struct {
	runner     win32.UninstallRunner
	recycleBin win32.RecycleBin
	store      *store.Store
}

// NewService constructs an uninstaller Service.
func NewService(runner win32.UninstallRunner, recycleBin win32.RecycleBin, st *store.Store) *Service {
	return &Service{
		runner:     runner,
		recycleBin: recycleBin,
		store:      st,
	}
}

// RunStandardUninstall executes the app's native uninstaller (or Remove-AppxPackage for UWP)
// and waits for its full process tree to exit.
func (s *Service) RunStandardUninstall(ctx context.Context, app model.MergedApp) error {
	if s == nil || s.runner == nil {
		return errors.New("uninstaller runner unavailable")
	}
	if app.SourceType == "uwp" {
		if strings.TrimSpace(app.UWPPackageFullName) == "" {
			return errors.New("missing UWP package full name")
		}
		return s.runner.UninstallUWP(ctx, app.UWPPackageFullName)
	}

	cmdStr := strings.TrimSpace(app.UninstallString)
	if cmdStr == "" {
		cmdStr = strings.TrimSpace(app.QuietUninstallString)
	}
	if cmdStr == "" {
		return errors.New("no uninstall command available for this application")
	}
	exe, args := win32.ParseUninstallCommand(cmdStr)
	if exe == "" {
		return errors.New("unable to parse uninstall command")
	}
	return s.runner.RunAndTrackProcessTree(ctx, exe, args, false)
}

// ScanLeftovers returns conservative leftover directories and registry keys for app.
func (s *Service) ScanLeftovers(ctx context.Context, app model.MergedApp) []LeftoverItem {
	if s == nil {
		return nil
	}
	return ScanLeftovers(ctx, app, s.runner)
}

// CleanLeftovers moves selected directories to the Recycle Bin and removes selected registry keys,
// then marks the app missing in SQLite if its registry uninstall key is gone.
func (s *Service) CleanLeftovers(ctx context.Context, app model.MergedApp, items []LeftoverItem) error {
	if s == nil {
		return errors.New("uninstaller unavailable")
	}
	var dirPaths []string
	var regPaths []string
	for _, item := range items {
		if !item.Selected {
			continue
		}
		switch item.Kind {
		case "dir":
			dirPaths = append(dirPaths, item.Path)
		case "registry":
			regPaths = append(regPaths, item.Path)
		}
	}

	if len(dirPaths) > 0 {
		if s.recycleBin == nil {
			return errors.New("recycle bin unavailable")
		}
		if err := s.recycleBin.MoveToRecycleBin(dirPaths); err != nil {
			return err
		}
	}
	if len(regPaths) > 0 && s.runner != nil {
		for _, regPath := range regPaths {
			if err := s.runner.DeleteRegistryKey(regPath); err != nil {
				return err
			}
		}
	}
	if s.store != nil && app.AppID != "" {
		if app.RegistryKeyPath == "" || s.runner == nil || !s.runner.RegistryKeyExists(app.RegistryKeyPath) {
			_ = s.store.MarkAppMissing(ctx, app.AppID)
		}
	}
	return nil
}

// MarkRemovedIfUninstalled checks whether the app's uninstall registry key has vanished
// and hides it from v_apps_merged immediately.
func (s *Service) MarkRemovedIfUninstalled(ctx context.Context, app model.MergedApp) {
	if s == nil || s.store == nil || app.AppID == "" {
		return
	}
	if app.SourceType == "uwp" || app.RegistryKeyPath == "" || (s.runner != nil && !s.runner.RegistryKeyExists(app.RegistryKeyPath)) {
		_ = s.store.MarkAppMissing(ctx, app.AppID)
	}
}

// ForceRemove terminates running processes in InstallLocation, moves the install folder
// to the Recycle Bin, deletes the uninstall registry key, and marks the app missing.
func (s *Service) ForceRemove(ctx context.Context, app model.MergedApp) error {
	if s == nil || s.runner == nil || s.recycleBin == nil {
		return errors.New("uninstaller dependencies unavailable")
	}
	targetDir := strings.TrimSpace(app.InstallLocation)
	if targetDir == "" && app.ExePath != "" {
		targetDir = filepath.Dir(app.ExePath)
	}
	if targetDir != "" && !win32.IsUnsafeRootDir(targetDir) && !isProtectedAppSubdir(targetDir) {
		_, _ = s.runner.TerminateProcessesInDir(targetDir)
		if err := s.recycleBin.MoveToRecycleBin([]string{targetDir}); err != nil {
			return err
		}
	}
	if app.RegistryKeyPath != "" {
		if err := s.runner.DeleteRegistryKey(app.RegistryKeyPath); err != nil {
			return err
		}
	}
	if s.store != nil && app.AppID != "" {
		return s.store.MarkAppMissing(ctx, app.AppID)
	}
	return nil
}

// RemovePortableToRecycleBin terminates any running process for the portable app,
// moves its executable to the Recycle Bin, and marks it missing from the database.
func (s *Service) RemovePortableToRecycleBin(ctx context.Context, app model.MergedApp) error {
	if s == nil || s.recycleBin == nil {
		return errors.New("recycle bin unavailable")
	}
	if app.ExePath == "" {
		return errors.New("portable executable path is empty")
	}
	if s.runner != nil {
		_, _ = s.runner.TerminateProcessesInDir(filepath.Dir(app.ExePath))
	}
	if err := s.recycleBin.MoveToRecycleBin([]string{app.ExePath}); err != nil {
		return err
	}
	if s.store != nil && app.AppID != "" {
		return s.store.MarkAppMissing(ctx, app.AppID)
	}
	return nil
}

