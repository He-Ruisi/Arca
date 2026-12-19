package store

import (
	"context"
	"database/sql"
	"fmt"

	"arca/internal/model"
)

// ListWindowRules returns all configured window hosting rules.
func (s *Store) ListWindowRules(ctx context.Context) ([]model.WindowRule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			id, COALESCE(app_id, ''), name, match_process, match_title_regex,
			auto_hide_on_start, minimize_on_close, always_on_top, hotkey,
			enabled, created_at, updated_at
		FROM window_rules
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list window rules: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []model.WindowRule
	for rows.Next() {
		var r model.WindowRule
		var autoHide, minClose, topMost, enabled int
		if err := rows.Scan(
			&r.ID, &r.AppID, &r.Name, &r.MatchProcess, &r.MatchTitleRegex,
			&autoHide, &minClose, &topMost, &r.Hotkey,
			&enabled, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan window rule: %w", err)
		}
		r.AutoHideOnStart = autoHide != 0
		r.MinimizeOnClose = minClose != 0
		r.AlwaysOnTop = topMost != 0
		r.Enabled = enabled != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpsertWindowRule inserts or updates a window rule in window_rules.
func (s *Store) UpsertWindowRule(ctx context.Context, r model.WindowRule) error {
	var appID sql.NullString
	if r.AppID != "" {
		appID = sql.NullString{String: r.AppID, Valid: true}
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO window_rules (
			id, app_id, name, match_process, match_title_regex,
			auto_hide_on_start, minimize_on_close, always_on_top, hotkey,
			enabled, updated_at
		) VALUES (
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, CURRENT_TIMESTAMP
		)
		ON CONFLICT(id) DO UPDATE SET
			app_id             = excluded.app_id,
			name               = excluded.name,
			match_process      = excluded.match_process,
			match_title_regex  = excluded.match_title_regex,
			auto_hide_on_start = excluded.auto_hide_on_start,
			minimize_on_close  = excluded.minimize_on_close,
			always_on_top      = excluded.always_on_top,
			hotkey             = excluded.hotkey,
			enabled            = excluded.enabled,
			updated_at         = CURRENT_TIMESTAMP
	`,
		r.ID, appID, r.Name, r.MatchProcess, r.MatchTitleRegex,
		boolToInt(r.AutoHideOnStart), boolToInt(r.MinimizeOnClose), boolToInt(r.AlwaysOnTop), r.Hotkey,
		boolToInt(r.Enabled),
	); err != nil {
		return fmt.Errorf("upsert window rule %q: %w", r.ID, err)
	}
	return nil
}

// DeleteWindowRule deletes a window rule by ID.
func (s *Store) DeleteWindowRule(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM window_rules WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete window rule %q: %w", id, err)
	}
	return nil
}

