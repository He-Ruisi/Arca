package store

import (
	"context"
	"testing"

	"arca/internal/model"
)

func TestWorkbenchStore_CRUDAndCascade(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	workspaces, err := s.ListWorkspaces(ctx)
	if err != nil {
		t.Fatalf("ListWorkspaces() error = %v", err)
	}
	if len(workspaces) != 1 || workspaces[0].ID != "default" {
		t.Fatalf("expected seeded default workspace, got %+v", workspaces)
	}

	ws := model.Workspace{ID: "ws-dev", Name: "开发工作区", SortOrder: 20}
	if err := s.UpsertWorkspace(ctx, ws); err != nil {
		t.Fatalf("UpsertWorkspace() error = %v", err)
	}

	item := model.WorkbenchItem{
		ID:          "item-1",
		WorkspaceID: "ws-dev",
		Category:    "代码",
		ItemType:    model.ItemTypeURL,
		Name:        "GitHub",
		Description: "开源代码托管",
		Target:      "https://github.com",
	}
	if err := s.UpsertWorkbenchItem(ctx, item); err != nil {
		t.Fatalf("UpsertWorkbenchItem() error = %v", err)
	}

	items, err := s.ListWorkbenchItems(ctx, "ws-dev")
	if err != nil {
		t.Fatalf("ListWorkbenchItems() error = %v", err)
	}
	if len(items) != 1 || items[0].Name != "GitHub" || items[0].ItemType != model.ItemTypeURL {
		t.Fatalf("unexpected items: %+v", items)
	}

	// Deleting workspace cascades to workbench_items via foreign key.
	if err := s.DeleteWorkspace(ctx, "ws-dev"); err != nil {
		t.Fatalf("DeleteWorkspace() error = %v", err)
	}
	items, err = s.ListWorkbenchItems(ctx, "ws-dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected cascade delete of workbench items, got %d", len(items))
	}
}

