//go:build windows

package ui

import (
	"context"
	"path/filepath"
	"testing"

	native "github.com/egoist/mygo/ui"
	"arca/internal/config"
	"arca/internal/i18n"
	"arca/internal/nirsoft"
	"arca/internal/store"
)

func TestNirSoftTab_RendersCatalogAndAVWarnings(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "nirsoft-ui-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	svc, err := nirsoft.NewService(st, nil, nil, nil, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	w, err := NewMainWindow(config.DefaultSettings(), Callbacks{NirSoft: svc})
	if err != nil {
		t.Fatal(err)
	}
	m := i18n.For(w.settings.Language)
	tt := native.NewTester(w.nativeView, mainWindowMinWidth, mainWindowMinHeight)

	if err := tt.Click(m.NirSoftTab); err != nil {
		t.Fatalf("Click(%q) error = %v", m.NirSoftTab, err)
	}
	if w.desktop.pageTab != pageNirSoft {
		t.Fatalf("pageTab = %d, want %d", w.desktop.pageTab, pageNirSoft)
	}

	tools, err := svc.ListTools(context.Background(), "看端口", "all")
	if err != nil {
		t.Fatal(err)
	}
	w.desktop.nirsoft.loading = false
	w.desktop.nirsoft.tools = tools
	w.desktop.nirsoft.selected = 0
	w.resetNirSoftList(0)

	tt.Frame()
	if !tt.HasText("网络端口监控 (CurrPorts)") || !tt.HasText("看端口") {
		t.Fatal("expected CurrPorts and scenario tags to render")
	}

	// Verify AV sensitive tool renders warning badge
	avTools, err := svc.ListTools(context.Background(), "ProduKey", "all")
	if err != nil || len(avTools) == 0 {
		t.Fatalf("expected ProduKey tool, err=%v", err)
	}
	w.desktop.nirsoft.tools = avTools
	w.desktop.nirsoft.selected = 0
	w.resetNirSoftList(0)
	tt.Frame()
	if !tt.HasText("⚠️ " + m.NirSoftAVBadge) {
		t.Fatal("expected AV sensitive badge to render for ProduKey")
	}
}

