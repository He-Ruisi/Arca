//go:build windows

package ui

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"arca/internal/i18n"
	"arca/internal/model"
	"arca/internal/service"
	"arca/internal/ui/kit"
	"arca/internal/ui/kit/icons"
)

type workbenchWorkspaceModalState struct {
	open   bool
	rename bool
	id     string
	name   string
}

type workbenchItemModalState struct {
	open        bool
	id          string
	workspaceID string
	itemType    string
	name        string
	description string
	category    string
	target      string
	args        string
	workingDir   string
	runAsAdmin   bool
	showAdvanced bool
}

type workbenchBookmarkModalState struct {
	open      bool
	loading   bool
	importing bool
	query     string
	folders   []service.BookmarkFolder
	errMsg    string
}

type workbenchState struct {
	initialized       bool
	loading           bool
	flatMode          bool
	query             string
	workspaces        []model.Workspace
	activeWorkspaceID string
	items             []model.WorkbenchItem
	statusError       string
	notice            string
	wsModal           workbenchWorkspaceModalState
	itemModal         workbenchItemModalState
	bmModal           workbenchBookmarkModalState
	iconBitmaps       map[string]*native.Bitmap
	iconPending       map[string]bool
	iconFailed        map[string]bool
	iconCtx           context.Context
	iconCancel        context.CancelFunc
}

func (w *MainWindow) ensureWorkbenchInitialized() {
	wb := &w.desktop.workbench
	if wb.initialized {
		return
	}
	wb.initialized = true
	if wb.activeWorkspaceID == "" {
		wb.activeWorkspaceID = "default"
	}
	if w.callbacks.Workbench != nil {
		w.loadWorkbenchAsync()
	}
}

func (w *MainWindow) loadWorkbenchAsync() {
	svc := w.callbacks.Workbench
	if svc == nil {
		return
	}
	wb := &w.desktop.workbench
	wb.loading = true
	wb.statusError = ""
	activeID := wb.activeWorkspaceID
	query := wb.query
	runtimeSvc := w.callbacks.Runtime
	go func() {
		ctx := context.Background()
		if runtimeSvc != nil {
			runtimeSvc.Refresh()
		}
		workspaces, err := svc.ListWorkspaces(ctx)
		if err == nil && len(workspaces) > 0 {
			found := false
			for _, ws := range workspaces {
				if ws.ID == activeID {
					found = true
					break
				}
			}
			if !found {
				activeID = workspaces[0].ID
			}
		}
		var items []model.WorkbenchItem
		if err == nil && activeID != "" {
			items, err = svc.ListItems(ctx, activeID, query)
		}
		w.Synchronize(func() {
			state := &w.desktop.workbench
			state.loading = false
			if err != nil {
				state.statusError = err.Error()
				return
			}
			state.workspaces = workspaces
			if activeID != "" {
				state.activeWorkspaceID = activeID
			}
			state.items = items
			for _, it := range items {
				if it.ItemType == model.ItemTypeURL && it.IconCacheFile == "" {
					svc.BackfillMissingIcons(context.Background(), activeID, func() {
						w.Synchronize(func() { w.loadWorkbenchAsync() })
					})
					break
				}
			}
		})
	}()
}

func (w *MainWindow) sendCatalogAppToWorkbench(app model.MergedApp) {
	svc := w.callbacks.Workbench
	if svc == nil || app.ExePath == "" {
		return
	}
	wsID := w.desktop.workbench.activeWorkspaceID
	if wsID == "" {
		wsID = "default"
	}
	catName := w.catalogCategoryName(app.CategoryID)
	if catName == "" || catName == "other" {
		catName = i18n.For(w.settings.Language).WorkbenchDefaultCategory
	}
	go func() {
		_, err := svc.AddFromMergedApp(context.Background(), wsID, catName, app)
		w.Synchronize(func() {
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
				return
			}
			w.desktop.workbench.notice = i18n.For(w.settings.Language).WorkbenchSentToWorkbench
			w.loadWorkbenchAsync()
			w.desktop.pageTab = pageWorkbench
		})
	}()
}

func (w *MainWindow) nativeWorkbench(c *native.Context, m i18n.Messages) {
	w.ensureWorkbenchInitialized()
	wb := &w.desktop.workbench
	if w.callbacks.Workbench == nil {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Help(c, m.WorkbenchUnavailable).TextAlign(native.Center)
		})
		return
	}

	p, t := kit.Colors(c), c.Theme()
	var dropped []string
	// Full-width icon-tile workspace (workspaces live in the main sidebar submenu).
	area := native.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(4, 0, 8, 0).Gap(12).Radius(kit.PanelRadius)
	dropped = area.DroppedFiles()
	dragOver := area.FileDragOver()
	if dragOver {
		area.Background(p.Selected)
	}
	area.Children(func() {
		native.Row(c).FillWidth().Gap(8).AlignItems(native.Center).Children(func() {
			native.Box(c).Grow(1).MinWidth(180).Children(func() {
				omnibox := kit.TextInput(c, &wb.query).FillWidth().Radius(kit.PillRadius).
					Placeholder(m.WorkbenchQuickAddPlaceholder).Label(m.WorkbenchQuickAddPlaceholder)
				if omnibox.Changed() {
					w.loadWorkbenchAsync()
				}
				if omnibox.Submitted() {
					w.submitWorkbenchOmnibox()
				}
			})
			layoutIcon := icons.Grid
			if wb.flatMode {
				layoutIcon = icons.List
			}
			layoutBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
				Label(m.WorkbenchToggleLayout).Tooltip(m.WorkbenchToggleLayout)
			if layoutBtn.Hovered() {
				layoutBtn.Background(t.SurfaceHover).TextColor(t.Text)
			} else if layoutBtn.Pressed() {
				layoutBtn.Background(t.SurfacePressed).TextColor(t.Text)
			}
			if layoutBtn.Children(func() {
				native.Icon(c, layoutIcon).Size(16, 16)
			}).Clicked() {
				wb.flatMode = !wb.flatMode
			}
			bmBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
				Label(m.WorkbenchImportBookmarks).Tooltip(m.WorkbenchImportBookmarksTitle)
			if bmBtn.Hovered() {
				bmBtn.Background(t.SurfaceHover).TextColor(t.Text)
			} else if bmBtn.Pressed() {
				bmBtn.Background(t.SurfacePressed).TextColor(t.Text)
			}
			if bmBtn.Children(func() {
				native.Icon(c, icons.FolderOpen).Size(16, 16)
			}).Clicked() {
				w.openWorkbenchBookmarkModal()
			}
			refBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
				Label(m.WorkbenchRefreshIcons).Tooltip(m.WorkbenchRefreshIcons)
			if refBtn.Hovered() {
				refBtn.Background(t.SurfaceHover).TextColor(t.Text)
			} else if refBtn.Pressed() {
				refBtn.Background(t.SurfacePressed).TextColor(t.Text)
			}
			if refBtn.Children(func() {
				native.Icon(c, icons.Refresh).Size(16, 16)
			}).Clicked() {
				w.refreshWorkbenchWorkspaceIcons()
			}
			addLabel := m.WorkbenchAddItem
			if strings.TrimSpace(wb.query) != "" && len(wb.items) == 0 {
				addLabel = m.WorkbenchQuickAddAction
			}
			if kit.PrimaryButton(c, addLabel, icons.Add, false).Shrink(0).Clicked() {
				if strings.TrimSpace(wb.query) != "" && (len(wb.items) == 0 || isLikelyNewURLOrPath(wb.query)) {
					w.quickAddWorkbenchText(wb.query)
				} else {
					wb.itemModal = workbenchItemModalState{
						open:        true,
						workspaceID: wb.activeWorkspaceID,
						itemType:    string(model.ItemTypeApp),
						category:    m.WorkbenchDefaultCategory,
					}
				}
			}
		})

		if dragOver {
			native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.AccentSoft).Children(func() {
				kit.Help(c, m.WorkbenchDropHint).TextColor(t.Text)
			})
		} else if wb.statusError != "" {
			native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.DangerSoft).Children(func() {
				kit.Help(c, wb.statusError).TextColor(t.Danger)
			})
		} else if wb.notice != "" {
			native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.SuccessSoft).Children(func() {
				kit.Help(c, wb.notice).TextColor(t.Success)
			})
		}

		if len(wb.items) == 0 {
			native.Column(c).FillWidth().Grow(1).Justify(native.Center).AlignItems(native.Center).
				Padding(32).Gap(12).Radius(kit.PanelRadius).Border(1, p.Hairline).Children(func() {
				native.Icon(c, icons.Rocket).Size(36, 36).TextColor(t.TextMuted)
				kit.Help(c, m.WorkbenchEmpty).TextAlign(native.Center)
				if kit.Button(c, m.CatalogTab, icons.WindowFrame, false).Label(m.CatalogTab).Clicked() {
					w.commitNativeEdits()
					w.desktop.pageTab = pageCatalog
				}
			})
			return
		}

		native.Scroll(c).FillWidth().Grow(1).MinHeight(0).Padding(0, programScrollbarGutter, 0, 0).Children(func() {
			if wb.flatMode {
				native.Column(c).FillWidth().Background(p.Panel).Border(1, p.Hairline).
					Radius(kit.PanelRadius).Padding(10, 12).Children(func() {
					native.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
						for _, it := range wb.items {
							item := it
							w.nativeWorkbenchTile(c, m, item)
						}
					})
				})
				return
			}

			groups := groupWorkbenchItems(wb.items, m.WorkbenchDefaultCategory)
			native.Column(c).FillWidth().Gap(10).Children(func() {
				for _, g := range groups {
					group := g
					native.Column(c).FillWidth().Background(p.Panel).Border(1, p.Hairline).
						Radius(kit.PanelRadius).Padding(10, 12).Gap(8).Children(func() {
						native.Row(c).FillWidth().Gap(6).AlignItems(native.Center).Children(func() {
							if catIcon := workbenchCategoryIcon(group.items); catIcon != nil {
								native.Icon(c, catIcon).Size(14, 14).TextColor(t.TextMuted)
							}
							native.Text(c, group.category).FontSize(12.5).FontWeight(600)
							kit.Caption(c, strconv.Itoa(len(group.items)))
							native.Spacer(c)
							if len(group.items) > 0 {
								playBtn := native.ButtonBase(c).Size(24, 24).Radius(kit.ItemRadius).
									Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
									Label(m.WorkbenchOpenGroup).Tooltip(m.WorkbenchOpenGroup)
								if playBtn.Hovered() {
									playBtn.Background(t.SurfaceHover).TextColor(t.Text)
								}
								if playBtn.Children(func() {
									native.Icon(c, icons.Play).Size(12, 12)
								}).Clicked() {
									w.openWorkbenchGroup(group.items)
								}
							}
						})
						native.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
							for _, it := range group.items {
								item := it
								w.nativeWorkbenchTile(c, m, item)
							}
						})
					})
				}
			})
		})
	})

	if len(dropped) > 0 {
		w.dropWorkbenchPaths(dropped)
	}
}

// nativeWorkbenchTile renders a minimalist desktop-style icon tile: centered logo + name below,
// subtle type micro-badge when URL/folder, and hover-only edit/delete buttons at top-right.
func (w *MainWindow) nativeWorkbenchTile(c *native.Context, m i18n.Messages, item model.WorkbenchItem) {
	p, t := kit.Colors(c), c.Theme()
	tile := native.Column(c).Key(item.ID).Width(96).Padding(8, 4).Radius(kit.PanelRadius).AlignItems(native.Center)
	hovered := tile.Hovered() || tile.FocusWithin()
	if hovered {
		tile.Background(t.SurfaceHover)
	}

	tip := item.Name
	if desc := strings.TrimSpace(item.Description); desc != "" && desc != item.Name {
		tip += "\n" + desc
	}
	if item.Target != "" && item.Target != item.Description {
		tip += "\n" + item.Target
	}

	tile.Children(func() {
		launchBtn := native.ButtonBase(c).FillWidth().Padding(4, 4).Gap(6).Radius(kit.ItemRadius).
			AlignItems(native.Center).Label(item.Name).Tooltip(tip).Cursor(native.CursorPointer)
		if launchBtn.Pressed() {
			launchBtn.Background(t.SurfacePressed)
		}
		if launchBtn.Children(func() {
			native.Column(c).FillWidth().Gap(6).AlignItems(native.Center).Children(func() {
				bmp := w.workbenchIcon(item.IconCacheFile)
				useMorandi := bmp == nil && item.ItemType == model.ItemTypeURL
				iconBox := native.Box(c).Size(48, 48).Radius(12).
					Justify(native.Center).AlignItems(native.Center)
				if useMorandi {
					iconBox.Background(workbenchMorandiColor(item.Target))
				} else {
					iconBox.Background(t.Surface).Border(1, p.Hairline)
				}
				iconBox.Children(func() {
					if bmp != nil {
						native.Image(c, bmp).Size(30, 30)
					} else if item.ItemType == model.ItemTypeURL {
						monogram := workbenchURLMonogram(item.Name, item.Target)
						native.Text(c, monogram).FontSize(19).FontWeight(600).TextColor(native.Hex("#ffffff")).SingleLine()
					} else {
						native.Icon(c, workbenchFallbackIcon(item.ItemType)).Size(24, 24).TextColor(t.TextMuted)
					}
					if badgeIcon := workbenchMicroBadgeIcon(item.ItemType); badgeIcon != nil {
						native.Row(c).Absolute().Right(0).Bottom(0).Size(18, 18).Radius(kit.PillRadius).
							Background(p.Panel).Border(1, p.Hairline).Justify(native.Center).AlignItems(native.Center).
							Children(func() {
								native.Icon(c, badgeIcon).Size(11, 11).TextColor(t.Accent)
							})
					}
					if item.ItemType == model.ItemTypeApp && w.callbacks.Runtime != nil {
						if _, running := w.callbacks.Runtime.MatchApp(item.Target); running {
							native.Box(c).Absolute().Left(2).Top(2).Size(8, 8).Radius(kit.PillRadius).Background(t.Success)
						}
					}
				})
				native.Text(c, item.Name).FillWidth().FontSize(kit.CaptionSize(c)).SingleLine().Ellipsis("…").TextAlign(native.Center)
			})
		}).Clicked() {
			w.openWorkbenchItem(item)
		}

		if hovered {
			native.Row(c).Absolute().Top(2).Right(2).Gap(2).Children(func() {
				if item.ItemType == model.ItemTypeURL {
					if workbenchMiniAction(c, icons.Refresh, m.WorkbenchRefreshIcons, false).Clicked() {
						w.refreshWorkbenchItemIcon(item)
					}
				}
				if workbenchMiniAction(c, icons.Pen, m.WorkbenchEditItem, false).Clicked() {
					w.desktop.workbench.itemModal = workbenchItemModalState{
						open:        true,
						id:          item.ID,
						workspaceID: item.WorkspaceID,
						itemType:    string(item.ItemType),
						name:        item.Name,
						description: item.Description,
						category:    item.Category,
						target:      item.Target,
						args:        item.Args,
						workingDir:   item.WorkingDir,
						runAsAdmin:   item.RunAsAdmin,
						showAdvanced: item.Args != "" || item.WorkingDir != "" || item.RunAsAdmin,
					}
				}
				if workbenchMiniAction(c, icons.TrashBin, m.WorkbenchDeleteItem, true).Clicked() {
					w.deleteWorkbenchItem(item.ID)
				}
			})
		}
	})
}

func workbenchURLMonogram(name, target string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		s = strings.TrimSpace(target)
	}
	for _, r := range s {
		return strings.ToUpper(string(r))
	}
	return "W"
}

var morandiPalette = []native.Color{
	native.Hex("#5B7B7A"),
	native.Hex("#6B7AA1"),
	native.Hex("#8E7DBE"),
	native.Hex("#B07D62"),
	native.Hex("#6C9A8B"),
	native.Hex("#A47148"),
	native.Hex("#7A8B99"),
	native.Hex("#9B6A6C"),
}

func workbenchMorandiColor(seed string) native.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(seed))))
	return morandiPalette[int(h.Sum32())%len(morandiPalette)]
}

func (w *MainWindow) openWorkbenchGroup(items []model.WorkbenchItem) {
	svc := w.callbacks.Workbench
	if svc == nil || len(items) == 0 {
		return
	}
	batch := append([]model.WorkbenchItem(nil), items...)
	go func() {
		for i, it := range batch {
			if i > 0 {
				time.Sleep(120 * time.Millisecond)
			}
			_ = svc.OpenItem(context.Background(), it)
		}
	}()
}

func (w *MainWindow) refreshWorkbenchItemIcon(item model.WorkbenchItem) {
	svc := w.callbacks.Workbench
	if svc == nil {
		return
	}
	if item.IconCacheFile != "" {
		delete(w.desktop.workbench.iconFailed, item.IconCacheFile)
		delete(w.desktop.workbench.iconBitmaps, item.IconCacheFile)
	}
	svc.RefreshItemIcon(context.Background(), item, func() {
		w.Synchronize(func() { w.loadWorkbenchAsync() })
	})
}

func (w *MainWindow) refreshWorkbenchWorkspaceIcons() {
	svc := w.callbacks.Workbench
	wsID := w.desktop.workbench.activeWorkspaceID
	if svc == nil || wsID == "" {
		return
	}
	w.desktop.workbench.iconFailed = nil
	svc.RefreshWorkspaceIcons(context.Background(), wsID, func() {
		w.Synchronize(func() { w.loadWorkbenchAsync() })
	})
}

func workbenchMiniAction(c *native.Context, icon *native.SVG, label string, danger bool) native.Element {
	p, t := kit.Colors(c), c.Theme()
	b := native.ButtonBase(c).Size(22, 22).Radius(kit.ItemRadius).Background(p.Panel).Border(1, p.Hairline).
		Justify(native.Center).AlignItems(native.Center).Label(label).Tooltip(label)
	fg := t.TextMuted
	if danger {
		if b.Hovered() {
			b.Background(p.DangerSoft)
			fg = t.Danger
		}
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
		fg = t.Text
	}
	b.TextColor(fg).Children(func() {
		native.Icon(c, icon).Size(12, 12)
	})
	return b
}

func (w *MainWindow) submitWorkbenchOmnibox() {
	raw := strings.TrimSpace(w.desktop.workbench.query)
	if raw == "" {
		return
	}
	if len(w.desktop.workbench.items) > 0 && !isLikelyNewURLOrPath(raw) {
		first := w.desktop.workbench.items[0]
		w.desktop.workbench.query = ""
		w.loadWorkbenchAsync()
		w.openWorkbenchItem(first)
		return
	}
	w.quickAddWorkbenchText(raw)
}

func (w *MainWindow) quickAddWorkbenchText(raw string) {
	svc := w.callbacks.Workbench
	trimmed := strings.TrimSpace(raw)
	if svc == nil || trimmed == "" {
		return
	}
	w.desktop.workbench.query = ""
	w.desktop.workbench.statusError = ""
	w.desktop.workbench.notice = ""
	wsID := w.desktop.workbench.activeWorkspaceID
	go func() {
		_, err := svc.QuickAdd(context.Background(), wsID, trimmed, func() {
			w.Synchronize(func() { w.loadWorkbenchAsync() })
		})
		w.Synchronize(func() {
			if err != nil {
				w.desktop.workbench.statusError = err.Error()
				return
			}
			w.loadWorkbenchAsync()
		})
	}()
}

func isLikelyNewURLOrPath(raw string) bool {
	s := strings.TrimSpace(strings.Trim(strings.TrimSpace(raw), `"`))
	if s == "" {
		return false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return true
	}
	if len(s) >= 2 && s[1] == ':' || strings.HasPrefix(s, `\\`) {
		return true
	}
	if _, err := os.Stat(s); err == nil {
		return true
	}
	return strings.Contains(s, ".") && !strings.ContainsAny(s, " \t\r\n")
}

func (w *MainWindow) dropWorkbenchPaths(paths []string) {
	svc := w.callbacks.Workbench
	if svc == nil || len(paths) == 0 {
		return
	}
	w.desktop.workbench.statusError = ""
	w.desktop.workbench.notice = ""
	wsID := w.desktop.workbench.activeWorkspaceID
	go func() {
		_, err := svc.AddDroppedPaths(context.Background(), wsID, paths, func() {
			w.Synchronize(func() { w.loadWorkbenchAsync() })
		})
		w.Synchronize(func() {
			if err != nil {
				w.desktop.workbench.statusError = err.Error()
				return
			}
			w.loadWorkbenchAsync()
		})
	}()
}

func (w *MainWindow) openWorkbenchItem(item model.WorkbenchItem) {
	svc := w.callbacks.Workbench
	if svc == nil {
		return
	}
	w.desktop.workbench.statusError = ""
	w.desktop.workbench.notice = ""
	go func() {
		if err := svc.OpenItem(context.Background(), item); err != nil {
			w.Synchronize(func() { w.desktop.workbench.statusError = err.Error() })
		}
	}()
}

func (w *MainWindow) deleteWorkbenchWorkspace(id string) {
	svc := w.callbacks.Workbench
	if svc == nil {
		return
	}
	go func() {
		if err := svc.DeleteWorkspace(context.Background(), id); err != nil {
			w.Synchronize(func() { w.desktop.workbench.statusError = err.Error() })
			return
		}
		w.Synchronize(func() {
			w.desktop.workbench.activeWorkspaceID = ""
			w.loadWorkbenchAsync()
		})
	}()
}

func (w *MainWindow) deleteWorkbenchItem(id string) {
	svc := w.callbacks.Workbench
	if svc == nil {
		return
	}
	go func() {
		if err := svc.DeleteItem(context.Background(), id); err != nil {
			w.Synchronize(func() { w.desktop.workbench.statusError = err.Error() })
			return
		}
		w.Synchronize(func() { w.loadWorkbenchAsync() })
	}()
}

func (w *MainWindow) nativeWorkbenchWorkspaceModal(c *native.Context, m i18n.Messages) {
	modal := &w.desktop.workbench.wsModal
	if !modal.open {
		return
	}
	title := m.WorkbenchNewWorkspace
	if modal.rename {
		title = m.WorkbenchRenameWorkspace
	}
	width, _ := c.Size()
	native.Modal(c, &modal.open, func() {
		native.Column(c).Width(min(440, max(320, width-80))).Gap(16).Children(func() {
			kit.Heading(c, title)
			kit.Panel(c, func() {
				kit.Stack(c, m.WorkbenchWorkspaceName, "", func() {
					kit.TextInput(c, &modal.name).FillWidth().Label(m.WorkbenchWorkspaceName)
				})
			})
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Clicked() {
					modal.open = false
				}
				if kit.PrimaryButton(c, m.CatalogSave, nil, false).Disabled(strings.TrimSpace(modal.name) == "").Clicked() {
					w.saveWorkbenchWorkspaceModal()
				}
			})
		})
	})
}

func (w *MainWindow) saveWorkbenchWorkspaceModal() {
	svc := w.callbacks.Workbench
	modal := w.desktop.workbench.wsModal
	w.desktop.workbench.wsModal.open = false
	if svc == nil {
		return
	}
	go func() {
		var err error
		var createdID string
		if modal.rename {
			err = svc.RenameWorkspace(context.Background(), modal.id, modal.name)
		} else {
			var ws model.Workspace
			ws, err = svc.CreateWorkspace(context.Background(), modal.name)
			createdID = ws.ID
		}
		w.Synchronize(func() {
			if err != nil {
				w.desktop.workbench.statusError = err.Error()
				return
			}
			if createdID != "" {
				w.desktop.workbench.activeWorkspaceID = createdID
			}
			w.loadWorkbenchAsync()
		})
	}()
}

func (w *MainWindow) nativeWorkbenchItemModal(c *native.Context, m i18n.Messages) {
	modal := &w.desktop.workbench.itemModal
	if !modal.open {
		return
	}
	title := m.WorkbenchAddItem
	if modal.id != "" {
		title = m.WorkbenchEditItem
	}
	p := kit.Colors(c)
	width, height := c.Size()
	native.Modal(c, &modal.open, func() {
		native.Column(c).Width(min(540, max(380, width-80))).Gap(12).Children(func() {
			// Fixed header
			native.Row(c).FillWidth().AlignItems(native.Center).Children(func() {
				kit.Heading(c, title).Grow(1).MinWidth(0)
				if kit.IconButton(c, icons.Close, m.CatalogCancel).Clicked() {
					modal.open = false
				}
			})

			// Scrollable compact form body (prevents clipping on short windows)
			native.Scroll(c).FillWidth().MaxHeight(max(220, height-180)).Padding(0, 6, 0, 0).Children(func() {
				native.Column(c).FillWidth().Gap(10).Children(func() {
					// Type row
					native.Row(c).FillWidth().AlignItems(native.Center).Gap(8).Children(func() {
						kit.Caption(c, m.WorkbenchItemType)
						native.Spacer(c)
						kit.Segmented(c, &modal.itemType, []kit.SelectOption{
							{Value: string(model.ItemTypeApp), Label: m.WorkbenchTypeApp},
							{Value: string(model.ItemTypeURL), Label: m.WorkbenchTypeURL},
							{Value: string(model.ItemTypeFolder), Label: m.WorkbenchTypeFolder},
						}, m.WorkbenchItemType)
					})

					// 2-column row: Name (grow) + Category (fixed 136px)
					native.Row(c).FillWidth().Gap(10).AlignItems(native.End).Children(func() {
						native.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
							kit.Caption(c, m.WorkbenchItemName)
							kit.TextInput(c, &modal.name).FillWidth().Label(m.WorkbenchItemName)
						})
						native.Column(c).Width(136).Shrink(0).Gap(4).Children(func() {
							kit.Caption(c, m.WorkbenchItemCategory)
							kit.TextInput(c, &modal.category).FillWidth().Placeholder(m.WorkbenchDefaultCategory).Label(m.WorkbenchItemCategory)
						})
					})

					// Workspace selector (only when multiple workspaces exist)
					if len(w.desktop.workbench.workspaces) > 1 {
						wsOptions := make([]kit.SelectOption, 0, len(w.desktop.workbench.workspaces))
						for _, ws := range w.desktop.workbench.workspaces {
							wsOptions = append(wsOptions, kit.SelectOption{Value: ws.ID, Label: ws.Name})
						}
						native.Row(c).FillWidth().AlignItems(native.Center).Gap(8).Children(func() {
							kit.Caption(c, m.WorkbenchWorkspaceLabel)
							native.Spacer(c)
							native.Box(c).Width(180).Children(func() {
								kit.Select(c, &modal.workspaceID, wsOptions)
							})
						})
					}

					// Target path / URL with auto-type detection + quick file/folder pickers
					native.Column(c).FillWidth().Gap(4).Children(func() {
						kit.Caption(c, m.WorkbenchItemTarget)
						native.Row(c).FillWidth().Gap(6).AlignItems(native.Center).Children(func() {
							targetInput := kit.TextInput(c, &modal.target).Grow(1).Shrink(1).MinWidth(0).Label(m.WorkbenchItemTarget)
							if targetInput.Changed() {
								if detected := detectWorkbenchItemType(modal.target); detected != "" {
									modal.itemType = detected
								}
							}
							if kit.IconButton(c, icons.WindowFrame, m.WorkbenchBrowseFile).Clicked() {
								w.browseWorkbenchTarget(false)
							}
							if kit.IconButton(c, icons.FolderOpen, m.WorkbenchBrowseFolder).Clicked() {
								w.browseWorkbenchTarget(true)
							}
						})
					})

					// Description
					native.Column(c).FillWidth().Gap(4).Children(func() {
						kit.Caption(c, m.WorkbenchItemDesc)
						kit.TextInput(c, &modal.description).FillWidth().Label(m.WorkbenchItemDesc)
					})

					// Collapsible Advanced Settings for app shortcuts
					if modal.itemType == string(model.ItemTypeApp) {
						t := c.Theme()
						advBtn := native.ButtonBase(c).FillWidth().MinHeight(28).Padding(2, 4).Gap(6).
							Radius(kit.ItemRadius).Justify(native.Start).AlignItems(native.Center).
							TextColor(t.TextMuted).Label(m.WorkbenchAdvanced)
						if advBtn.Hovered() {
							advBtn.Background(t.SurfaceHover).TextColor(t.Text)
						}
						chev := icons.AltArrowRight
						if modal.showAdvanced {
							chev = icons.AltArrowDown
						}
						if advBtn.Children(func() {
							native.Icon(c, chev).Size(13, 13)
							kit.Caption(c, m.WorkbenchAdvanced).FontWeight(500)
						}).Clicked() {
							modal.showAdvanced = !modal.showAdvanced
						}
						if modal.showAdvanced {
							native.Column(c).FillWidth().Padding(8, 10).Gap(8).Radius(kit.ControlRadius).
								Background(t.Surface.Mix(t.Background, 0.5)).Border(1, p.Hairline).Children(func() {
								native.Column(c).FillWidth().Gap(4).Children(func() {
									kit.Caption(c, m.WorkbenchItemArgs)
									kit.TextInput(c, &modal.args).FillWidth().Label(m.WorkbenchItemArgs)
								})
								native.Column(c).FillWidth().Gap(4).Children(func() {
									kit.Caption(c, m.ManagedWorkingDirectory)
									native.Row(c).FillWidth().Gap(6).AlignItems(native.Center).Children(func() {
										kit.TextInput(c, &modal.workingDir).Grow(1).Shrink(1).MinWidth(0).Label(m.ManagedWorkingDirectory)
										if kit.IconButton(c, icons.FolderOpen, m.BrowseWorkingDirectory).Clicked() {
											w.browseWorkbenchWorkingDir()
										}
									})
								})
								kit.Toggle(c, &modal.runAsAdmin, m.WorkbenchItemAdmin, "")
							})
						}
					}
				})
			})

			// Sticky footer (always visible)
			native.Box(c).FillWidth().Height(1).Background(p.Hairline)
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Clicked() {
					modal.open = false
				}
				canSave := strings.TrimSpace(modal.name) != "" && strings.TrimSpace(modal.target) != ""
				if kit.PrimaryButton(c, m.CatalogSave, nil, false).Disabled(!canSave).Clicked() {
					w.saveWorkbenchItemModal()
				}
			})
		})
	})
}

func detectWorkbenchItemType(rawTarget string) string {
	s := strings.Trim(strings.TrimSpace(rawTarget), `"`)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "ms-settings:") {
		return string(model.ItemTypeURL)
	}
	if strings.Contains(s, ".") && !strings.ContainsAny(s, ` \:`) {
		return string(model.ItemTypeURL)
	}
	if info, err := os.Stat(s); err == nil {
		if info.IsDir() {
			return string(model.ItemTypeFolder)
		}
		return string(model.ItemTypeApp)
	}
	if strings.HasSuffix(s, `\`) || strings.HasSuffix(s, `/`) {
		return string(model.ItemTypeFolder)
	}
	return string(model.ItemTypeApp)
}

func (w *MainWindow) browseWorkbenchWorkingDir() {
	parent := w.desktop.window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		w.Synchronize(func() {
			w.desktop.workbench.itemModal.workingDir = chosen
		})
	}()
}

func (w *MainWindow) browseWorkbenchTarget(directory bool) {
	parent := w.desktop.window
	go func() {
		opts := mygo.OpenDialogOptions{Parent: parent, Directory: directory}
		if !directory {
			opts.Filters = []mygo.FileFilter{{Name: "Executables", Extensions: []string{"exe", "bat", "cmd", "ps1", "lnk"}}}
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		w.Synchronize(func() {
			modal := &w.desktop.workbench.itemModal
			modal.target = chosen
			if directory {
				modal.itemType = string(model.ItemTypeFolder)
			} else {
				modal.itemType = string(model.ItemTypeApp)
			}
			if strings.TrimSpace(modal.name) == "" {
				base := strings.TrimSuffix(chosen, ".exe")
				if idx := strings.LastIndexAny(base, `\/`); idx >= 0 {
					base = base[idx+1:]
				}
				modal.name = base
			}
		})
	}()
}

func (w *MainWindow) saveWorkbenchItemModal() {
	svc := w.callbacks.Workbench
	modal := w.desktop.workbench.itemModal
	w.desktop.workbench.itemModal.open = false
	if svc == nil {
		return
	}
	item := model.WorkbenchItem{
		ID:          modal.id,
		WorkspaceID: modal.workspaceID,
		Category:    modal.category,
		ItemType:    model.WorkbenchItemType(modal.itemType),
		Name:        modal.name,
		Description: modal.description,
		Target:      modal.target,
		Args:        modal.args,
		WorkingDir:  modal.workingDir,
		RunAsAdmin:  modal.runAsAdmin,
	}
	go func() {
		_, err := svc.SaveItem(context.Background(), item, func() {
			w.Synchronize(func() { w.loadWorkbenchAsync() })
		})
		w.Synchronize(func() {
			if err != nil {
				w.desktop.workbench.statusError = err.Error()
				return
			}
			w.loadWorkbenchAsync()
		})
	}()
}

type workbenchGroup struct {
	category string
	items    []model.WorkbenchItem
}

func groupWorkbenchItems(items []model.WorkbenchItem, defaultCat string) []workbenchGroup {
	byCat := make(map[string][]model.WorkbenchItem)
	for _, it := range items {
		cat := strings.TrimSpace(it.Category)
		if cat == "" {
			cat = defaultCat
		}
		byCat[cat] = append(byCat[cat], it)
	}
	keys := make([]string, 0, len(byCat))
	for k := range byCat {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == defaultCat && keys[j] != defaultCat {
			return true
		}
		if keys[j] == defaultCat && keys[i] != defaultCat {
			return false
		}
		return strings.ToLower(keys[i]) < strings.ToLower(keys[j])
	})
	groups := make([]workbenchGroup, 0, len(keys))
	for _, k := range keys {
		groups = append(groups, workbenchGroup{category: k, items: byCat[k]})
	}
	return groups
}

func workbenchCategoryIcon(items []model.WorkbenchItem) *native.SVG {
	if len(items) > 0 {
		return workbenchFallbackIcon(items[0].ItemType)
	}
	return icons.WindowFrame
}

func workbenchMicroBadgeIcon(t model.WorkbenchItemType) *native.SVG {
	switch t {
	case model.ItemTypeURL:
		return icons.Rocket
	case model.ItemTypeFolder:
		return icons.FolderOpen
	default:
		return nil
	}
}

func workbenchFallbackIcon(t model.WorkbenchItemType) *native.SVG {
	switch t {
	case model.ItemTypeFolder:
		return icons.FolderOpen
	case model.ItemTypeURL:
		return icons.Rocket
	default:
		return icons.WindowFrame
	}
}

func (w *MainWindow) workbenchIcon(cacheFile string) *native.Bitmap {
	if cacheFile == "" || w.callbacks.Workbench == nil {
		return nil
	}
	wb := &w.desktop.workbench
	if bmp := wb.iconBitmaps[cacheFile]; bmp != nil {
		return bmp
	}
	if wb.iconFailed[cacheFile] || wb.iconPending[cacheFile] {
		return nil
	}
	path := w.callbacks.Workbench.IconCachePath(cacheFile)
	if path == "" {
		return nil
	}
	if wb.iconBitmaps == nil {
		wb.iconBitmaps = make(map[string]*native.Bitmap)
	}
	if wb.iconPending == nil {
		wb.iconPending = make(map[string]bool)
	}
	if wb.iconFailed == nil {
		wb.iconFailed = make(map[string]bool)
	}
	if wb.iconCtx == nil {
		wb.iconCtx, wb.iconCancel = context.WithCancel(context.Background())
	}
	ctx := wb.iconCtx
	wb.iconPending[cacheFile] = true
	go func() {
		bmp, err := loadPNGAsBitmap(path)
		w.Synchronize(func() {
			if ctx.Err() != nil {
				return
			}
			delete(w.desktop.workbench.iconPending, cacheFile)
			if err != nil || bmp == nil {
				if w.desktop.workbench.iconFailed != nil {
					w.desktop.workbench.iconFailed[cacheFile] = true
				}
				return
			}
			if w.desktop.workbench.iconBitmaps != nil {
				w.desktop.workbench.iconBitmaps[cacheFile] = bmp
			}
		})
	}()
	return nil
}

func (w *MainWindow) clearWorkbenchIcons() {
	wb := &w.desktop.workbench
	if wb.iconCancel != nil {
		wb.iconCancel()
		wb.iconCancel = nil
	}
	wb.iconCtx = nil
	wb.iconBitmaps = nil
	wb.iconPending = nil
	wb.iconFailed = nil
}

func (w *MainWindow) openWorkbenchBookmarkModal() {
	bm := &w.desktop.workbench.bmModal
	bm.open = true
	bm.loading = true
	bm.importing = false
	bm.errMsg = ""
	bm.query = ""
	bm.folders = nil
	go func() {
		folders, err := service.DiscoverBrowserBookmarkFolders()
		w.Synchronize(func() {
			state := &w.desktop.workbench.bmModal
			state.loading = false
			if err != nil {
				state.errMsg = err.Error()
				return
			}
			state.folders = folders
		})
	}()
}

func (w *MainWindow) importWorkbenchBookmarkFolder(folder service.BookmarkFolder) {
	svc := w.callbacks.Workbench
	if svc == nil || w.desktop.workbench.bmModal.importing {
		return
	}
	w.desktop.workbench.bmModal.importing = true
	w.desktop.workbench.bmModal.errMsg = ""
	defaultCat := i18n.For(w.settings.Language).WorkbenchDefaultCategory
	go func() {
		ws, count, err := svc.ImportBookmarkFolder(context.Background(), folder, "", defaultCat, func() {
			w.Synchronize(func() { w.loadWorkbenchAsync() })
		})
		w.Synchronize(func() {
			wb := &w.desktop.workbench
			wb.bmModal.importing = false
			if err != nil {
				wb.bmModal.errMsg = err.Error()
				return
			}
			wb.bmModal.open = false
			wb.activeWorkspaceID = ws.ID
			wb.notice = fmt.Sprintf(i18n.For(w.settings.Language).WorkbenchImportBookmarksDone, ws.Name, count)
			w.loadWorkbenchAsync()
		})
	}()
}

func (w *MainWindow) nativeWorkbenchBookmarkModal(c *native.Context, m i18n.Messages) {
	bm := &w.desktop.workbench.bmModal
	if !bm.open {
		return
	}
	p, t := kit.Colors(c), c.Theme()
	width, _ := c.Size()
	native.Modal(c, &bm.open, func() {
		native.Column(c).Width(min(560, max(380, width-80))).Gap(14).Children(func() {
			native.Row(c).FillWidth().AlignItems(native.Center).Children(func() {
				kit.Heading(c, m.WorkbenchImportBookmarksTitle).Grow(1).MinWidth(0)
				if kit.IconButton(c, icons.Close, m.CatalogCancel).Clicked() {
					bm.open = false
				}
			})
			kit.TextInput(c, &bm.query).FillWidth().Radius(kit.PillRadius).
				Placeholder(m.WorkbenchImportBookmarksSearch).Label(m.WorkbenchImportBookmarksSearch)

			if bm.errMsg != "" {
				native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.DangerSoft).Children(func() {
					kit.Help(c, bm.errMsg).TextColor(t.Danger)
				})
			}

			if bm.loading {
				native.Row(c).FillWidth().Padding(24).Justify(native.Center).AlignItems(native.Center).Gap(8).Children(func() {
					kit.Loader(c)
				})
			} else {
				q := strings.ToLower(strings.TrimSpace(bm.query))
				var filtered []service.BookmarkFolder
				for _, f := range bm.folders {
					if q == "" ||
						strings.Contains(strings.ToLower(f.FolderPath), q) ||
						strings.Contains(strings.ToLower(f.FolderName), q) ||
						strings.Contains(strings.ToLower(f.Browser), q) {
						filtered = append(filtered, f)
					}
				}
				if len(filtered) == 0 {
					native.Column(c).FillWidth().Padding(24).AlignItems(native.Center).Children(func() {
						kit.Help(c, m.WorkbenchImportBookmarksEmpty).TextAlign(native.Center)
					})
				} else {
					native.Scroll(c).FillWidth().Height(320).Padding(0, programScrollbarGutter, 0, 0).Children(func() {
						native.Column(c).FillWidth().Gap(6).Children(func() {
							for i, f := range filtered {
								folder := f
								native.Row(c).Key(fmt.Sprintf("bm-%d-%s-%s", i, folder.Browser, folder.FolderPath)).
									FillWidth().Padding(8, 10).Radius(kit.ControlRadius).
									Background(p.Panel).Border(1, p.Hairline).Gap(8).AlignItems(native.Center).Children(func() {
									kit.Badge(c, folder.Browser, kit.ToneAccent)
									native.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
										native.Text(c, folder.FolderPath).SingleLine().Ellipsis("…").Tooltip(folder.FolderPath)
										if folder.Profile != "" && folder.Profile != "Default" {
											kit.Caption(c, folder.Profile)
										}
									})
									kit.Badge(c, fmt.Sprintf(m.HeaderItemCount, len(folder.Links)), kit.ToneNeutral)
									if kit.PrimaryButton(c, m.WorkbenchImportBookmarks, nil, bm.importing).
										Disabled(bm.importing).Shrink(0).Clicked() {
										w.importWorkbenchBookmarkFolder(folder)
									}
								})
							}
						})
					})
				}
			}

			native.Row(c).FillWidth().Justify(native.End).Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Clicked() {
					bm.open = false
				}
			})
		})
	})
}
