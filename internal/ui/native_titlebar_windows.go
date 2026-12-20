//go:build windows

package ui

import (
	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"arca/internal/ui/kit"
)

const windowTitleBarHeight = 34

var (
	captionMinimizeSVG = native.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none"><path d="M0 5h10" stroke="currentColor" stroke-width="1"/></svg>`))
	captionMaximizeSVG = native.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none"><rect x="0.5" y="0.5" width="9" height="9" stroke="currentColor" stroke-width="1"/></svg>`))
	captionRestoreSVG  = native.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none"><path d="M2.5 2.5V0.5h7v7H7.5" stroke="currentColor" stroke-width="1"/><rect x="0.5" y="2.5" width="7" height="7" stroke="currentColor" stroke-width="1"/></svg>`))
	captionCloseSVG    = native.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none"><path d="M1 1l8 8M9 1L1 9" stroke="currentColor" stroke-width="1.1"/></svg>`))
)

type captionWindowController interface {
	Minimize()
	Maximize()
	Unmaximize()
	IsMaximized() bool
	Close()
}

type captionLabels struct {
	minimize string
	maximize string
	restore  string
	close    string
}

func captionLabelsFor(language string) captionLabels {
	if language == "en-US" {
		return captionLabels{
			minimize: "Minimize",
			maximize: "Maximize",
			restore:  "Restore",
			close:    "Close",
		}
	}
	return captionLabels{
		minimize: "最小化",
		maximize: "最大化",
		restore:  "还原",
		close:    "关闭",
	}
}

func (w *MainWindow) nativeTitleBar(c *native.Context) {
	if w.desktop.window == nil {
		return
	}
	w.renderTitleBar(c, w.desktop.window)
}

func (w *MainWindow) renderTitleBar(c *native.Context, ctrl captionWindowController) {
	p, t := kit.Colors(c), c.Theme()
	labels := captionLabelsFor(w.settings.Language)
	maximized := ctrl.IsMaximized()

	native.Row(c).
		FillWidth().
		Height(windowTitleBarHeight).
		Shrink(0).
		Background(p.Sidebar).
		AlignItems(native.Center).
		DragWindow().
		Children(func() {
			native.Spacer(c)

			// Minimize
			minBtn := native.ButtonBase(c).
				Size(46, windowTitleBarHeight).
				Justify(native.Center).
				AlignItems(native.Center).
				TextColor(t.Text).
				Label(labels.minimize).
				Tooltip(labels.minimize)
			if minBtn.Pressed() {
				minBtn.Background(t.SurfacePressed)
			} else if minBtn.Hovered() {
				minBtn.Background(t.SurfaceHover)
			}
			if minBtn.Children(func() {
				native.Icon(c, captionMinimizeSVG).Size(10, 10)
			}).Clicked() {
				ctrl.Minimize()
			}

			// Maximize / Restore (MaximizeButton enables Windows 11 Snap Layouts)
			maxLabel := labels.maximize
			maxIcon := captionMaximizeSVG
			if maximized {
				maxLabel = labels.restore
				maxIcon = captionRestoreSVG
			}
			maxBtn := native.ButtonBase(c).
				Size(46, windowTitleBarHeight).
				Justify(native.Center).
				AlignItems(native.Center).
				TextColor(t.Text).
				Label(maxLabel).
				Tooltip(maxLabel).
				MaximizeButton()
			if maxBtn.Pressed() {
				maxBtn.Background(t.SurfacePressed)
			} else if maxBtn.Hovered() {
				maxBtn.Background(t.SurfaceHover)
			}
			if maxBtn.Children(func() {
				native.Icon(c, maxIcon).Size(10, 10)
			}).Clicked() {
				if maximized {
					ctrl.Unmaximize()
				} else {
					ctrl.Maximize()
				}
			}

			// Close
			closeBtn := native.ButtonBase(c).
				Size(46, windowTitleBarHeight).
				Justify(native.Center).
				AlignItems(native.Center).
				Label(labels.close).
				Tooltip(labels.close)
			if closeBtn.Pressed() {
				closeBtn.Background(native.Hex("#c42b1c")).TextColor(native.Hex("#ffffff"))
			} else if closeBtn.Hovered() {
				closeBtn.Background(native.Hex("#e81123")).TextColor(native.Hex("#ffffff"))
			} else {
				closeBtn.TextColor(t.Text)
			}
			if closeBtn.Children(func() {
				native.Icon(c, captionCloseSVG).Size(10, 10)
			}).Clicked() {
				ctrl.Close()
			}
		})
}

var _ captionWindowController = (*mygo.Window)(nil)
