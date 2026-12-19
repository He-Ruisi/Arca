package store

import (
	"context"
	"fmt"

	"arca/internal/model"
)

// ListNirSoftInstalled returns all installed NirSoft tools keyed by tool_slug.
func (s *Store) ListNirSoftInstalled(ctx context.Context) (map[string]model.NirSoftInstalled, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			tool_slug, app_id, installed_version, arch, install_dir,
			exe_path, sha256, is_av_sensitive, installed_at, updated_at
		FROM nirsoft_installed
	`)
	if err != nil {
		return nil, fmt.Errorf("list nirsoft installed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]model.NirSoftInstalled)
	for rows.Next() {
		var rec model.NirSoftInstalled
		var av int
		if err := rows.Scan(
			&rec.ToolSlug, &rec.AppID, &rec.InstalledVersion, &rec.Arch, &rec.InstallDir,
			&rec.ExePath, &rec.SHA256, &av, &rec.InstalledAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan nirsoft installed: %w", err)
		}
		rec.IsAVSensitive = av != 0
		out[rec.ToolSlug] = rec
	}
	return out, rows.Err()
}

// UpsertNirSoftInstalled saves or updates an installed NirSoft tool record.
func (s *Store) UpsertNirSoftInstalled(ctx context.Context, rec model.NirSoftInstalled) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO nirsoft_installed (
			tool_slug, app_id, installed_version, arch, install_dir,
			exe_path, sha256, is_av_sensitive, updated_at
		) VALUES (
			?, ?, ?, ?, ?,
			?, ?, ?, CURRENT_TIMESTAMP
		)
		ON CONFLICT(tool_slug) DO UPDATE SET
			app_id            = excluded.app_id,
			installed_version = excluded.installed_version,
			arch              = excluded.arch,
			install_dir       = excluded.install_dir,
			exe_path          = excluded.exe_path,
			sha256            = excluded.sha256,
			is_av_sensitive   = excluded.is_av_sensitive,
			updated_at        = CURRENT_TIMESTAMP
	`,
		rec.ToolSlug, rec.AppID, rec.InstalledVersion, rec.Arch, rec.InstallDir,
		rec.ExePath, rec.SHA256, boolToInt(rec.IsAVSensitive),
	); err != nil {
		return fmt.Errorf("upsert nirsoft installed %q: %w", rec.ToolSlug, err)
	}
	return nil
}

// DeleteNirSoftInstalled deletes a NirSoft installation record by tool_slug.
func (s *Store) DeleteNirSoftInstalled(ctx context.Context, slug string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM nirsoft_installed WHERE tool_slug = ?`, slug); err != nil {
		return fmt.Errorf("delete nirsoft installed %q: %w", slug, err)
	}
	return nil
}

// UpsertSingleScannedApp inserts or updates one scanned application without marking siblings missing.
func (s *Store) UpsertSingleScannedApp(ctx context.Context, app model.ScannedApp) error {
	cat := app.AutoCategoryID
	if cat == "" {
		cat = "geek"
	}
	if _, err := s.db.ExecContext(ctx, `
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
			raw_name        = excluded.raw_name,
			publisher       = excluded.publisher,
			version         = excluded.version,
			description     = excluded.description,
			exe_path        = excluded.exe_path,
			install_location = excluded.install_location,
			working_dir     = excluded.working_dir,
			icon_source     = excluded.icon_source,
			icon_cache_file = CASE
				WHEN excluded.icon_cache_file <> '' THEN excluded.icon_cache_file
				ELSE scanned_apps.icon_cache_file
			END,
			estimated_size_kb = excluded.estimated_size_kb,
			auto_category_id  = excluded.auto_category_id,
			is_missing        = 0,
			last_seen_at      = CURRENT_TIMESTAMP
	`,
		app.AppID, app.SourceType, app.SourceID, app.RawName, app.Publisher, app.Version, app.Description,
		app.ExePath, app.InstallLocation, app.WorkingDir, app.IconSource, app.IconCacheFile,
		app.EstimatedSizeKB, app.InstallDate, app.RegistryKeyPath, app.UninstallString,
		app.QuietUninstallString, app.UWPPackageFullName, app.UWPAppUserModelID,
		cat,
	); err != nil {
		return fmt.Errorf("upsert single scanned app %q: %w", app.AppID, err)
	}
	return nil
}

