package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/win32"
)

// RuntimeService tracks live desktop windows, matches running apps, controls always-on-top
// and tray hosting handoff, and manages window rules.
type RuntimeService struct {
	wc         win32.WindowController
	runner     win32.UninstallRunner
	store      *store.Store
	hideToTray func(win32.RunningWindow) error

	mu       sync.RWMutex
	snapshot []win32.RunningWindow
	byExe    map[string]win32.RunningWindow
	byBase   map[string]win32.RunningWindow
}

// NewRuntimeService constructs a RuntimeService.
func NewRuntimeService(wc win32.WindowController, runner win32.UninstallRunner, st *store.Store) *RuntimeService {
	return &RuntimeService{
		wc:     wc,
		runner: runner,
		store:  st,
		byExe:  make(map[string]win32.RunningWindow),
		byBase: make(map[string]win32.RunningWindow),
	}
}

// SetHideToTrayHandler registers the callback that adopts a hidden window into Arca's tray host.
func (s *RuntimeService) SetHideToTrayHandler(fn func(win32.RunningWindow) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hideToTray = fn
}

// Refresh enumerates currently visible desktop windows and updates the cached lookup index.
func (s *RuntimeService) Refresh() []win32.RunningWindow {
	if s == nil || s.wc == nil {
		return nil
	}
	windows := s.wc.ListVisibleWindows()
	byExe := make(map[string]win32.RunningWindow, len(windows))
	byBase := make(map[string]win32.RunningWindow, len(windows))
	for _, w := range windows {
		if w.ExePath != "" {
			norm := strings.ToLower(filepath.Clean(w.ExePath))
			if _, exists := byExe[norm]; !exists {
				byExe[norm] = w
			}
			base := strings.ToLower(filepath.Base(norm))
			if _, exists := byBase[base]; !exists {
				byBase[base] = w
			}
		}
	}

	s.mu.Lock()
	s.snapshot = windows
	s.byExe = byExe
	s.byBase = byBase
	s.mu.Unlock()
	return windows
}

// MatchApp returns the active visible window matching exePath, if any.
func (s *RuntimeService) MatchApp(exePath string) (win32.RunningWindow, bool) {
	if s == nil {
		return win32.RunningWindow{}, false
	}
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" || strings.HasPrefix(strings.ToLower(trimmed), "shell:appsfolder\\") {
		return win32.RunningWindow{}, false
	}
	norm := strings.ToLower(filepath.Clean(trimmed))
	base := strings.ToLower(filepath.Base(norm))

	s.mu.RLock()
	defer s.mu.RUnlock()
	if w, ok := s.byExe[norm]; ok {
		return w, true
	}
	if w, ok := s.byBase[base]; ok {
		return w, true
	}
	return win32.RunningWindow{}, false
}

// HideWindowToTray hides w and registers it with the tray host, restoring w if registration fails.
func (s *RuntimeService) HideWindowToTray(w win32.RunningWindow) error {
	if s == nil || s.wc == nil {
		return errors.New("window controller unavailable")
	}
	s.mu.RLock()
	handler := s.hideToTray
	s.mu.RUnlock()
	if handler == nil {
		return errors.New("tray host unavailable")
	}
	if err := s.wc.HideWindow(w.HWND); err != nil {
		return err
	}
	if err := handler(w); err != nil {
		_ = s.wc.RestoreWindow(w.HWND)
		return err
	}
	s.Refresh()
	return nil
}

// HideForegroundToTray hides the current active foreground window into Arca's tray.
func (s *RuntimeService) HideForegroundToTray() error {
	if s == nil || s.wc == nil {
		return errors.New("window controller unavailable")
	}
	w, ok := s.wc.ForegroundWindow()
	if !ok {
		return errors.New("no eligible foreground window to hide")
	}
	return s.HideWindowToTray(w)
}

// ToggleAlwaysOnTop toggles WS_EX_TOPMOST on hwnd and refreshes the cached snapshot.
func (s *RuntimeService) ToggleAlwaysOnTop(hwnd uintptr) (bool, error) {
	if s == nil || s.wc == nil {
		return false, errors.New("window controller unavailable")
	}
	top, err := s.wc.ToggleAlwaysOnTop(hwnd)
	if err == nil {
		s.Refresh()
	}
	return top, err
}

// CloseAppProcesses terminates processes residing inside the application's install directory.
func (s *RuntimeService) CloseAppProcesses(app model.MergedApp) (int, error) {
	if s == nil || s.runner == nil {
		return 0, errors.New("process runner unavailable")
	}
	dir := strings.TrimSpace(app.InstallLocation)
	if dir == "" && app.ExePath != "" {
		dir = filepath.Dir(app.ExePath)
	}
	if dir == "" {
		return 0, errors.New("no application directory available")
	}
	n, err := s.runner.TerminateProcessesInDir(dir)
	s.Refresh()
	return n, err
}

// ListRules returns all configured window hosting rules.
func (s *RuntimeService) ListRules(ctx context.Context) ([]model.WindowRule, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("runtime store unavailable")
	}
	return s.store.ListWindowRules(ctx)
}

// SaveRule persists a window rule.
func (s *RuntimeService) SaveRule(ctx context.Context, r model.WindowRule) error {
	if s == nil || s.store == nil {
		return errors.New("runtime store unavailable")
	}
	return s.store.UpsertWindowRule(ctx, r)
}

// DeleteRule removes a window rule by ID.
func (s *RuntimeService) DeleteRule(ctx context.Context, id string) error {
	if s == nil || s.store == nil {
		return errors.New("runtime store unavailable")
	}
	return s.store.DeleteWindowRule(ctx, id)
}

