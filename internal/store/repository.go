package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"arca/internal/model"
)

// UpsertScannedApps writes machine-discovered apps for sourceID into scanned_apps
// and marks previously known apps from that source absent from this batch as missing.
// It never modifies user_overrides.
func (s *Store) UpsertScannedApps(ctx context.Context, sourceID string, apps []model.ScannedApp) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert scanned apps tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`UPDATE scanned_apps SET is_missing = 1 WHERE source_id = ?`,
		sourceID,
	); err != nil {
		return fmt.Errorf("mark source apps missing: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO scanned_apps (
			app_id, source_type, source_id, raw_name, publisher, version, description,
			exe_path, install_location, working_dir, icon_source, icon_cache_file,
			estimated_size_kb, install_date, registry_key_path, uninstall_string,
			quiet_uninstall_string, uwp_package_full_name, uwp_app_user_model_id,
			auto_category_id, is_missing, first_seen_at, last_seen_at
		) VALUES (
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?,
			?, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
		)
		ON CONFLICT(app_id) DO UPDATE SET
			source_type            = excluded.source_type,
			source_id              = excluded.source_id,
			raw_name               = excluded.raw_name,
			publisher              = excluded.publisher,
			version                = excluded.version,
			description            = excluded.description,
			exe_path               = excluded.exe_path,
			install_location       = excluded.install_location,
			working_dir            = excluded.working_dir,
			icon_source            = excluded.icon_source,
			icon_cache_file        = CASE
				WHEN excluded.icon_cache_file <> '' THEN excluded.icon_cache_file
				ELSE scanned_apps.icon_cache_file
			END,
			estimated_size_kb      = excluded.estimated_size_kb,
			install_date           = excluded.install_date,
			registry_key_path      = excluded.registry_key_path,
			uninstall_string       = excluded.uninstall_string,
			quiet_uninstall_string = excluded.quiet_uninstall_string,
			uwp_package_full_name  = excluded.uwp_package_full_name,
			uwp_app_user_model_id  = excluded.uwp_app_user_model_id,
			auto_category_id       = excluded.auto_category_id,
			is_missing             = 0,
			last_seen_at           = CURRENT_TIMESTAMP
	`)
	if err != nil {
		return fmt.Errorf("prepare upsert scanned app: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for _, app := range apps {
		cat := app.AutoCategoryID
		if cat == "" {
			cat = "other"
		}
		if _, err := stmt.ExecContext(ctx,
			app.AppID, app.SourceType, sourceID, app.RawName, app.Publisher, app.Version, app.Description,
			app.ExePath, app.InstallLocation, app.WorkingDir, app.IconSource, app.IconCacheFile,
			app.EstimatedSizeKB, app.InstallDate, app.RegistryKeyPath, app.UninstallString,
			app.QuietUninstallString, app.UWPPackageFullName, app.UWPAppUserModelID,
			cat,
		); err != nil {
			return fmt.Errorf("upsert scanned app %q: %w", app.AppID, err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE scan_sources SET last_scanned_at = CURRENT_TIMESTAMP WHERE id = ?`,
		sourceID,
	); err != nil {
		return fmt.Errorf("update source scan timestamp: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert scanned apps: %w", err)
	}
	return nil
}

// UpsertUserOverride saves user-defined metadata in user_overrides without altering scanned_apps.
func (s *Store) UpsertUserOverride(ctx context.Context, o model.UserOverride) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_overrides (
			app_id, custom_name, custom_description, category_id,
			custom_args, custom_working_dir, run_as_admin,
			is_favorite, is_hidden, launch_count, last_launched_at, updated_at
		) VALUES (
			?, ?, ?, ?,
			?, ?, ?,
			?, ?, ?, ?, CURRENT_TIMESTAMP
		)
		ON CONFLICT(app_id) DO UPDATE SET
			custom_name        = excluded.custom_name,
			custom_description = excluded.custom_description,
			category_id        = excluded.category_id,
			custom_args        = excluded.custom_args,
			custom_working_dir = excluded.custom_working_dir,
			run_as_admin       = excluded.run_as_admin,
			is_favorite        = excluded.is_favorite,
			is_hidden          = excluded.is_hidden,
			updated_at         = CURRENT_TIMESTAMP
	`,
		o.AppID, nullStringPtr(o.CustomName), nullStringPtr(o.CustomDescription), nullStringPtr(o.CategoryID),
		o.CustomArgs, o.CustomWorkingDir, boolToInt(o.RunAsAdmin),
		boolToInt(o.IsFavorite), boolToInt(o.IsHidden), o.LaunchCount, nullTimePtr(o.LastLaunchedAt),
	)
	if err != nil {
		return fmt.Errorf("upsert user override %q: %w", o.AppID, err)
	}
	return nil
}

// RecordLaunch increments launch_count and records last_launched_at in user_overrides.
func (s *Store) RecordLaunch(ctx context.Context, appID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_overrides (app_id, launch_count, last_launched_at, updated_at)
		VALUES (?, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT(app_id) DO UPDATE SET
			launch_count     = user_overrides.launch_count + 1,
			last_launched_at = CURRENT_TIMESTAMP,
			updated_at       = CURRENT_TIMESTAMP
	`, appID)
	if err != nil {
		return fmt.Errorf("record launch %q: %w", appID, err)
	}
	return nil
}

// ListMergedApps queries v_apps_merged combining scanned metadata and user overrides.
func (s *Store) ListMergedApps(ctx context.Context, filter model.AppFilter) ([]model.MergedApp, error) {
	var clauses []string
	var args []any

	if !filter.IncludeHidden {
		clauses = append(clauses, "is_hidden = 0")
	}
	if filter.SourceType != "" && filter.SourceType != "all" {
		clauses = append(clauses, "source_type = ?")
		args = append(args, filter.SourceType)
	}
	if filter.CategoryID != "" && filter.CategoryID != "all" {
		clauses = append(clauses, "category_id = ?")
		args = append(args, filter.CategoryID)
	}
	if filter.OnlyFavorites {
		clauses = append(clauses, "is_favorite = 1")
	}
	if q := strings.TrimSpace(filter.SearchQuery); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		clauses = append(clauses, "(LOWER(display_name) LIKE ? OR LOWER(raw_name) LIKE ? OR LOWER(exe_path) LIKE ? OR LOWER(display_description) LIKE ?)")
		args = append(args, like, like, like, like)
	}

	query := `
		SELECT
			app_id, source_type, source_id, display_name, raw_name,
			publisher, version, display_description, category_id,
			exe_path, install_location, working_dir, effective_working_dir,
			icon_cache_file, estimated_size_kb, install_date,
			registry_key_path, uninstall_string, quiet_uninstall_string,
			uwp_package_full_name, uwp_app_user_model_id,
			custom_args, run_as_admin, is_favorite, is_hidden,
			launch_count, last_launched_at, is_missing
		FROM v_apps_merged
	`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY " + orderByClause(filter.SortBy)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list merged apps: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.MergedApp
	for rows.Next() {
		var item model.MergedApp
		var runAsAdmin, isFavorite, isHidden, isMissing int
		var lastLaunched sql.NullTime
		if err := rows.Scan(
			&item.AppID, &item.SourceType, &item.SourceID, &item.DisplayName, &item.RawName,
			&item.Publisher, &item.Version, &item.DisplayDescription, &item.CategoryID,
			&item.ExePath, &item.InstallLocation, &item.WorkingDir, &item.EffectiveWorkingDir,
			&item.IconCacheFile, &item.EstimatedSizeKB, &item.InstallDate,
			&item.RegistryKeyPath, &item.UninstallString, &item.QuietUninstallString,
			&item.UWPPackageFullName, &item.UWPAppUserModelID,
			&item.CustomArgs, &runAsAdmin, &isFavorite, &isHidden,
			&item.LaunchCount, &lastLaunched, &isMissing,
		); err != nil {
			return nil, fmt.Errorf("scan merged app: %w", err)
		}
		item.RunAsAdmin = runAsAdmin != 0
		item.IsFavorite = isFavorite != 0
		item.IsHidden = isHidden != 0
		item.IsMissing = isMissing != 0
		if lastLaunched.Valid {
			t := lastLaunched.Time
			item.LastLaunchedAt = &t
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate merged apps: %w", err)
	}
	return out, nil
}

// ListScanSources returns all configured scan sources.
func (s *Store) ListScanSources(ctx context.Context) ([]model.ScanSource, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source_type, name, path, recursive, max_depth, enabled, last_scanned_at, created_at
		FROM scan_sources
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list scan sources: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.ScanSource
	for rows.Next() {
		var src model.ScanSource
		var recursive, enabled int
		var lastScanned sql.NullTime
		if err := rows.Scan(
			&src.ID, &src.SourceType, &src.Name, &src.Path,
			&recursive, &src.MaxDepth, &enabled, &lastScanned, &src.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan source row: %w", err)
		}
		src.Recursive = recursive != 0
		src.Enabled = enabled != 0
		if lastScanned.Valid {
			t := lastScanned.Time
			src.LastScannedAt = &t
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

// UpsertScanSource inserts or updates a scan source configuration.
func (s *Store) UpsertScanSource(ctx context.Context, src model.ScanSource) error {
	maxDepth := src.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 3
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO scan_sources (id, source_type, name, path, recursive, max_depth, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			source_type = excluded.source_type,
			name        = excluded.name,
			path        = excluded.path,
			recursive   = excluded.recursive,
			max_depth   = excluded.max_depth,
			enabled     = excluded.enabled
	`, src.ID, src.SourceType, src.Name, src.Path, boolToInt(src.Recursive), maxDepth, boolToInt(src.Enabled))
	if err != nil {
		return fmt.Errorf("upsert scan source %q: %w", src.ID, err)
	}
	return nil
}

// DeleteScanSource removes a custom scan source by ID.
func (s *Store) DeleteScanSource(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM scan_sources WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete scan source %q: %w", id, err)
	}
	return nil
}

// MarkAppMissing marks a scanned application as missing so it leaves v_apps_merged
// while preserving any user overrides if reinstalled later.
func (s *Store) MarkAppMissing(ctx context.Context, appID string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE scanned_apps SET is_missing = 1 WHERE app_id = ?`, appID); err != nil {
		return fmt.Errorf("mark app missing %q: %w", appID, err)
	}
	return nil
}

// ListCategories returns all application categories ordered by sort_order.
func (s *Store) ListCategories(ctx context.Context) ([]model.Category, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, icon, sort_order, is_system
		FROM categories
		ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.Category
	for rows.Next() {
		var c model.Category
		var isSystem int
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon, &c.SortOrder, &isSystem); err != nil {
			return nil, fmt.Errorf("scan category row: %w", err)
		}
		c.IsSystem = isSystem != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func orderByClause(sortBy model.AppSort) string {
	switch sortBy {
	case model.SortByMostUsed:
		return "launch_count DESC, LOWER(display_name) ASC"
	case model.SortByRecent:
		return "COALESCE(last_launched_at, '1970-01-01') DESC, LOWER(display_name) ASC"
	case model.SortBySize:
		return "estimated_size_kb DESC, LOWER(display_name) ASC"
	default:
		return "LOWER(display_name) ASC"
	}
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullStringPtr(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func nullTimePtr(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}

