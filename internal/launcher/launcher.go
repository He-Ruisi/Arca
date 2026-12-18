package launcher

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/win32"
)

// Service coordinates launching applications, opening file locations, jumping to registry keys,
// and recording usage statistics in SQLite.
type Service struct {
	shell win32.ShellLauncher
	store *store.Store
}

// NewService creates a launcher Service.
func NewService(shell win32.ShellLauncher, st *store.Store) *Service {
	return &Service{
		shell: shell,
		store: st,
	}
}

// LaunchApp starts a local desktop, portable, or UWP application and updates launch_count/last_launched_at.
func (s *Service) LaunchApp(ctx context.Context, app model.MergedApp, forceAdmin bool) error {
	if s == nil || s.shell == nil {
		return errors.New("launcher unavailable")
	}

	var err error
	if app.SourceType == "uwp" || strings.HasPrefix(strings.ToLower(app.ExePath), "shell:appsfolder\\") {
		target := app.UWPAppUserModelID
		if target == "" {
			target = app.ExePath
		}
		err = s.shell.LaunchUWP(target, app.CustomArgs)
	} else {
		if strings.TrimSpace(app.ExePath) == "" {
			return errors.New("no executable path available for this application")
		}
		workingDir := strings.TrimSpace(app.EffectiveWorkingDir)
		if workingDir == "" {
			workingDir = strings.TrimSpace(app.WorkingDir)
		}
		if workingDir == "" {
			workingDir = filepath.Dir(app.ExePath)
		}
		err = s.shell.Launch(app.ExePath, app.CustomArgs, workingDir, forceAdmin || app.RunAsAdmin)
	}

	if err != nil {
		return err
	}
	if s.store != nil && app.AppID != "" {
		_ = s.store.RecordLaunch(ctx, app.AppID)
	}
	return nil
}

// OpenLocation opens Explorer selecting the application executable or install directory.
func (s *Service) OpenLocation(app model.MergedApp) error {
	if s == nil || s.shell == nil {
		return errors.New("launcher unavailable")
	}
	target := strings.TrimSpace(app.ExePath)
	if target == "" || strings.HasPrefix(strings.ToLower(target), "shell:appsfolder\\") {
		target = strings.TrimSpace(app.InstallLocation)
	}
	if target == "" {
		return errors.New("no local file or directory path available")
	}
	return s.shell.OpenFileLocation(target)
}

// OpenRegistry writes Regedit LastKey and opens Registry Editor at app.RegistryKeyPath.
func (s *Service) OpenRegistry(app model.MergedApp) error {
	if s == nil || s.shell == nil {
		return errors.New("launcher unavailable")
	}
	if strings.TrimSpace(app.RegistryKeyPath) == "" {
		return errors.New("no registry key path associated with this application")
	}
	return s.shell.JumpToRegistryKey(app.RegistryKeyPath)
}

