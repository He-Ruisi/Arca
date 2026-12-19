package store

import (
	"context"
	"testing"

	"arca/internal/model"
)

func TestWindowRules_CRUD(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	rule := model.WindowRule{
		ID:              "rule-1",
		Name:            "记事本自动收纳",
		MatchProcess:    "notepad.exe",
		AutoHideOnStart: true,
		AlwaysOnTop:     true,
		Hotkey:          "Ctrl+Shift+N",
		Enabled:         true,
	}
	if err := s.UpsertWindowRule(ctx, rule); err != nil {
		t.Fatalf("UpsertWindowRule() error = %v", err)
	}

	rules, err := s.ListWindowRules(ctx)
	if err != nil {
		t.Fatalf("ListWindowRules() error = %v", err)
	}
	if len(rules) != 1 || rules[0].MatchProcess != "notepad.exe" || !rules[0].AutoHideOnStart || !rules[0].AlwaysOnTop {
		t.Fatalf("unexpected rules: %+v", rules)
	}

	if err := s.DeleteWindowRule(ctx, "rule-1"); err != nil {
		t.Fatalf("DeleteWindowRule() error = %v", err)
	}
	rules, err = s.ListWindowRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 0 {
		t.Fatalf("expected 0 rules after delete, got %d", len(rules))
	}
}

