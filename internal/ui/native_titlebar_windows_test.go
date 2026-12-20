//go:build windows

package ui

import (
	"testing"

	native "github.com/egoist/mygo/ui"
	"arca/internal/config"
	"arca/internal/ui/kit"
)

type fakeCaptionController struct {
	minimized   bool
	maximized   bool
	unmaximized bool
	closed      bool
}

func (f *fakeCaptionController) Minimize()           { f.minimized = true }
func (f *fakeCaptionController) Maximize()           { f.maximized = true }
func (f *fakeCaptionController) Unmaximize()         { f.unmaximized = true }
func (f *fakeCaptionController) IsMaximized() bool   { return f.maximized && !f.unmaximized }
func (f *fakeCaptionController) Close()              { f.closed = true }

func TestCustomTitleBarActionsAndThemeBackground(t *testing.T) {
	settings := config.DefaultSettings()
	settings.Language = "zh-CN"
	settings.Theme = "light"
	w := &MainWindow{settings: settings}
	ctrl := &fakeCaptionController{}

	view := func(c *native.Context) {
		c.SetTheme(kit.ThemeFor(c.Preferences(), w.settings.Theme, c.Theme().Dark, w.settings.RadiusLevel))
		w.renderTitleBar(c, ctrl)
	}

	tt := native.NewTester(view, 900, 120)
	lightImg := tt.Image()
	lightR, lightG, lightB, _ := lightImg.At(100, 17).RGBA()

	for _, label := range []string{"最小化", "最大化", "关闭"} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing caption button %q", label)
		}
		if rect.H != windowTitleBarHeight || rect.Y != 0 {
			t.Fatalf("caption button %q unexpected bounds: %+v", label, rect)
		}
	}

	if err := tt.Click("最小化"); err != nil {
		t.Fatal(err)
	}
	if !ctrl.minimized {
		t.Fatal("minimize button did not call Minimize")
	}

	if err := tt.Click("最大化"); err != nil {
		t.Fatal(err)
	}
	if !ctrl.maximized {
		t.Fatal("maximize button did not call Maximize")
	}

	tt.Frame()
	if err := tt.Click("还原"); err != nil {
		t.Fatal(err)
	}
	if !ctrl.unmaximized {
		t.Fatal("restore button did not call Unmaximize")
	}

	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if !ctrl.closed {
		t.Fatal("close button did not call Close")
	}

	w.settings.Theme = "dark"
	tt.Frame()
	darkImg := tt.Image()
	darkR, darkG, darkB, _ := darkImg.At(100, 17).RGBA()

	if lightR == darkR && lightG == darkG && lightB == darkB {
		t.Fatalf("title bar background did not change between light and dark themes: rgb=(%d,%d,%d)", lightR>>8, lightG>>8, lightB>>8)
	}
}
