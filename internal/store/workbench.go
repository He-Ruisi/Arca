package store

import (
	"context"
	"fmt"

	"arca/internal/model"
)

// ListWorkspaces returns all configured workbench workspaces ordered by sort_order.
func (s *Store) ListWorkspaces(ctx context.Context) ([]model.Workspace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, sort_order, created_at
		FROM workspaces
		ORDER BY sort_order ASC, created_at ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.Workspace
	for rows.Next() {
		var ws model.Workspace
		if err := rows.Scan(&ws.ID, &ws.Name, &ws.SortOrder, &ws.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan workspace: %w", err)
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// UpsertWorkspace inserts or updates a workbench workspace.
func (s *Store) UpsertWorkspace(ctx context.Context, ws model.Workspace) error {
	sortOrder := ws.SortOrder
	if sortOrder <= 0 {
		sortOrder = 100
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO workspaces (id, name, sort_order)
		VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name       = excluded.name,
			sort_order = excluded.sort_order
	`, ws.ID, ws.Name, sortOrder); err != nil {
		return fmt.Errorf("upsert workspace %q: %w", ws.ID, err)
	}
	return nil
}

// DeleteWorkspace removes a workspace (and cascades to its workbench_items).
func (s *Store) DeleteWorkspace(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete workspace %q: %w", id, err)
	}
	return nil
}

// ListWorkbenchItems returns all shortcuts inside workspaceID ordered by sort_order and name.
func (s *Store) ListWorkbenchItems(ctx context.Context, workspaceID string) ([]model.WorkbenchItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			id, workspace_id, category, item_type, name, description,
			target, args, working_dir, app_id, icon_cache_file,
			run_as_admin, sort_order, created_at
		FROM workbench_items
		WHERE workspace_id = ?
		ORDER BY sort_order ASC, LOWER(name) ASC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workbench items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.WorkbenchItem
	for rows.Next() {
		var item model.WorkbenchItem
		var itemType string
		var runAsAdmin int
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.Category, &itemType, &item.Name, &item.Description,
			&item.Target, &item.Args, &item.WorkingDir, &item.AppID, &item.IconCacheFile,
			&runAsAdmin, &item.SortOrder, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan workbench item: %w", err)
		}
		item.ItemType = model.WorkbenchItemType(itemType)
		item.RunAsAdmin = runAsAdmin != 0
		out = append(out, item)
	}
	return out, rows.Err()
}

// UpsertWorkbenchItem inserts or updates a shortcut item in workbench_items.
func (s *Store) UpsertWorkbenchItem(ctx context.Context, item model.WorkbenchItem) error {
	sortOrder := item.SortOrder
	if sortOrder <= 0 {
		sortOrder = 100
	}
	cat := item.Category
	if cat == "" {
		cat = "常用"
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO workbench_items (
			id, workspace_id, category, item_type, name, description,
			target, args, working_dir, app_id, icon_cache_file,
			run_as_admin, sort_order
		) VALUES (
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?
		)
		ON CONFLICT(id) DO UPDATE SET
			workspace_id    = excluded.workspace_id,
			category        = excluded.category,
			item_type       = excluded.item_type,
			name            = excluded.name,
			description     = excluded.description,
			target          = excluded.target,
			args            = excluded.args,
			working_dir     = excluded.working_dir,
			app_id          = excluded.app_id,
			icon_cache_file = CASE
				WHEN excluded.icon_cache_file <> '' THEN excluded.icon_cache_file
				ELSE workbench_items.icon_cache_file
			END,
			run_as_admin    = excluded.run_as_admin,
			sort_order      = excluded.sort_order
	`,
		item.ID, item.WorkspaceID, cat, string(item.ItemType), item.Name, item.Description,
		item.Target, item.Args, item.WorkingDir, item.AppID, item.IconCacheFile,
		boolToInt(item.RunAsAdmin), sortOrder,
	); err != nil {
		return fmt.Errorf("upsert workbench item %q: %w", item.ID, err)
	}
	return nil
}

// UpdateWorkbenchItemIcon updates icon_cache_file for an existing workbench item.
func (s *Store) UpdateWorkbenchItemIcon(ctx context.Context, id, iconCacheFile string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE workbench_items SET icon_cache_file = ? WHERE id = ?`,
		iconCacheFile, id,
	); err != nil {
		return fmt.Errorf("update workbench item icon %q: %w", id, err)
	}
	return nil
}

// DeleteWorkbenchItem deletes a shortcut item by ID.
func (s *Store) DeleteWorkbenchItem(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM workbench_items WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete workbench item %q: %w", id, err)
	}
	return nil
}

