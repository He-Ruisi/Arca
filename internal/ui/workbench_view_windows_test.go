//go:build windows

package ui

import (
	"context"
	"path/filepath"
	"testing"

	native "github.com/egoist/mygo/ui"
	"arca/internal/config"
	"arca/internal/i18n"
	"arca/internal/model"
	"arca/internal/service"
	"arca/internal/store"
)

type stubWorkbenchUILauncher struct {
	launched []string
}

func (s *stubWorkbenchUILauncher) Launch(exePath, _, _ string, _ bool) error {
	s.launched = append(s.launched, exePath)
	return nil
}
func (s *stubWorkbenchUILauncher) LaunchUWP(aumid, _ string) error {
	s.launched = append(s.launched, aumid)
	return nil
}
func (s *stubWorkbenchUILauncher) OpenFileLocation(path string) error {
	s.launched = append(s.launched, path)
	return nil
}
func (s *stubWorkbenchUILauncher) JumpToRegistryKey(string) error { return nil }

func TestWorkbenchTab_RendersWorkspacesAndCategorizedShortcuts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wb-ui-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	shell := &stubWorkbenchUILauncher{}
	svc := service.NewWorkbenchService(st, shell, nil, "")
	ctx := context.Background()

	ws, err := svc.CreateWorkspace(ctx, "研发台")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveItem(ctx, model.WorkbenchItem{
		WorkspaceID: ws.ID,
		Category:    "代码网站",
		ItemType:    model.ItemTypeURL,
		Name:        "GitHub",
		Description: "代码托管平台",
		Target:      "https://github.com",
	}, nil); err != nil {
		t.Fatal(err)
	}

	w, err := NewMainWindow(config.DefaultSettings(), Callbacks{Workbench: svc})
	if err != nil {
		t.Fatal(err)
	}
	m := i18n.For(w.settings.Language)
	tt := native.NewTester(w.nativeView, mainWindowMinWidth, mainWindowMinHeight)

	if err := tt.Click(m.WorkbenchTab); err != nil {
		t.Fatalf("Click(%q) error = %v", m.WorkbenchTab, err)
	}
	if w.desktop.pageTab != pageWorkbench {
		t.Fatalf("pageTab = %d, want %d", w.desktop.pageTab, pageWorkbench)
	}

	workspaces, err := svc.ListWorkspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	items, err := svc.ListItems(ctx, ws.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	w.desktop.workbench.loading = false
	w.desktop.workbench.workspaces = workspaces
	w.desktop.workbench.activeWorkspaceID = ws.ID
	w.desktop.workbench.items = items

	tt.Frame()
	if !tt.HasText("默认工作区") || !tt.HasText("研发台") {
		t.Fatal("expected workspace names in sidebar submenu")
	}
	if !tt.HasText("代码网站") || !tt.HasText("GitHub") {
		t.Fatal("expected categorized minimalist shortcut tile with category and name")
	}
	// Minimalist tile keeps static surface free of cluttered description text.
	if tt.HasText("代码托管平台") {
		t.Fatal("minimalist tile should keep description in tooltip rather than cluttering the grid")
	}

	// Collapsing the sidebar hides submenu and renders horizontal workspace pills.
	if err := tt.Click(m.SidebarToggleLabel); err != nil {
		t.Fatalf("Click(%q) error = %v", m.SidebarToggleLabel, err)
	}
	if !w.desktop.sidebarCollapsed {
		t.Fatal("expected sidebarCollapsed = true after toggle")
	}
	tt.Frame()
	if !tt.HasText("研发台") || !tt.HasText("默认工作区") {
		t.Fatal("expected workspace pills while sidebar is collapsed")
	}
}

