//go:build windows

package ui

import (
	"context"
	"os"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"arca/internal/i18n"
	"arca/internal/model"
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
	workingDir  string
	runAsAdmin  bool
}

type workbenchState struct {
	initialized       bool
	loading           bool
	query             string
	workspaces        []model.Workspace
	activeWorkspaceID string
	items             []model.WorkbenchItem
	statusError       string
	notice            string
	wsModal           workbenchWorkspaceModalState
	itemModal         workbenchItemModalState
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
			w.desktop.pageTab = 3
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
	native.Row(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline).Children(func() {
		// Left workspace sidebar
		native.Column(c).Width(216).FillHeight().Shrink(0).Padding(12, 12, 12, 0).Gap(10).
			BorderWidth(0, 1, 0, 0).BorderColor(p.Hairline).Children(func() {
			native.Row(c).FillWidth().AlignItems(native.Center).Children(func() {
				kit.Heading(c, m.WorkbenchWorkspaces).Grow(1).MinWidth(0)
				if kit.IconButton(c, icons.Add, m.WorkbenchNewWorkspace).Clicked() {
					wb.wsModal = workbenchWorkspaceModalState{open: true}
				}
			})
			native.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				native.Column(c).FillWidth().Gap(4).Children(func() {
					for _, ws := range wb.workspaces {
						workspace := ws
						active := workspace.ID == wb.activeWorkspaceID
						row := native.Row(c).Key(workspace.ID).FillWidth().Padding(4, 6).Radius(kit.ControlRadius).Gap(4).AlignItems(native.Center)
						if active {
							row.Background(p.Selected)
						}
						row.Children(func() {
							btn := native.ButtonBase(c).Grow(1).Shrink(1).MinWidth(0).Padding(6, 8).Radius(kit.ItemRadius).
								Justify(native.Start).AlignItems(native.Center).Label(workspace.Name)
							if !active && btn.Hovered() {
								btn.Background(t.SurfaceHover)
							}
							if btn.Children(func() {
								label := native.Text(c, workspace.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
								if active {
									label.FontWeight(600)
								}
							}).Clicked() {
								wb.activeWorkspaceID = workspace.ID
								wb.notice = ""
								w.loadWorkbenchAsync()
							}
							if active {
								if kit.IconButton(c, icons.Settings, m.WorkbenchRenameWorkspace).Clicked() {
									wb.wsModal = workbenchWorkspaceModalState{open: true, rename: true, id: workspace.ID, name: workspace.Name}
								}
								if len(wb.workspaces) > 1 {
									if kit.IconButton(c, icons.TrashBin, m.WorkbenchDeleteWorkspace).Clicked() {
										w.deleteWorkbenchWorkspace(workspace.ID)
									}
								}
							}
						})
					}
				})
			})
		})

		// Right categorized icon-tile workspace (supports file/folder drop + URL quick-add)
		rightArea := native.Column(c).Grow(1).MinWidth(0).FillHeight().Padding(12, 0, 12, 16).Gap(12).Radius(kit.PanelRadius)
		dropped = rightArea.DroppedFiles()
		dragOver := rightArea.FileDragOver()
		if dragOver {
			rightArea.Background(p.Selected)
		}
		rightArea.Children(func() {
			activeName := m.WorkbenchTab
			for _, ws := range wb.workspaces {
				if ws.ID == wb.activeWorkspaceID {
					activeName = ws.Name
					break
				}
			}
			native.Row(c).FillWidth().Gap(12).AlignItems(native.Center).Children(func() {
				kit.Heading(c, activeName).Shrink(0)
				native.Box(c).Grow(1).MinWidth(220).Children(func() {
					omnibox := kit.TextInput(c, &wb.query).FillWidth().
						Placeholder(m.WorkbenchQuickAddPlaceholder).Label(m.WorkbenchQuickAddPlaceholder)
					if omnibox.Changed() {
						w.loadWorkbenchAsync()
					}
					if omnibox.Submitted() {
						w.submitWorkbenchOmnibox()
					}
				})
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
				native.Column(c).FillWidth().Grow(1).Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
					kit.Help(c, m.WorkbenchEmpty).TextAlign(native.Center)
				})
				return
			}

			groups := groupWorkbenchItems(wb.items, m.WorkbenchDefaultCategory)
			native.Scroll(c).FillWidth().Grow(1).MinHeight(0).Padding(0, programScrollbarGutter, 0, 0).Children(func() {
				native.Column(c).FillWidth().Gap(kit.GroupGap).Children(func() {
					for _, g := range groups {
						group := g
						kit.Section(c, workbenchCategoryIcon(group.items), group.category, "", func() {
							native.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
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
				native.Box(c).Size(48, 48).Justify(native.Center).AlignItems(native.Center).Children(func() {
					if bmp := w.workbenchIcon(item.IconCacheFile); bmp != nil {
						native.Image(c, bmp).Size(44, 44)
					} else {
						native.Icon(c, workbenchFallbackIcon(item.ItemType)).Size(38, 38).TextColor(t.TextMuted)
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
				if workbenchMiniAction(c, icons.Settings, m.WorkbenchEditItem, false).Clicked() {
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
						workingDir:  item.WorkingDir,
						runAsAdmin:  item.RunAsAdmin,
					}
				}
				if workbenchMiniAction(c, icons.TrashBin, m.WorkbenchDeleteItem, true).Clicked() {
					w.deleteWorkbenchItem(item.ID)
				}
			})
		}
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
	width, _ := c.Size()
	native.Modal(c, &modal.open, func() {
		native.Column(c).Width(min(540, max(360, width-80))).Gap(14).Children(func() {
			kit.Heading(c, title)
			kit.Panel(c, func() {
				kit.Row(c, m.WorkbenchItemType, "", func() {
					kit.Segmented(c, &modal.itemType, []kit.SelectOption{
						{Value: string(model.ItemTypeApp), Label: m.WorkbenchTypeApp},
						{Value: string(model.ItemTypeURL), Label: m.WorkbenchTypeURL},
						{Value: string(model.ItemTypeFolder), Label: m.WorkbenchTypeFolder},
					}, m.WorkbenchItemType)
				})
				kit.Stack(c, m.WorkbenchItemName, "", func() {
					kit.TextInput(c, &modal.name).FillWidth().Label(m.WorkbenchItemName)
				})
				kit.Stack(c, m.WorkbenchItemCategory, "", func() {
					kit.TextInput(c, &modal.category).FillWidth().Placeholder(m.WorkbenchDefaultCategory).Label(m.WorkbenchItemCategory)
				})
				kit.Stack(c, m.WorkbenchItemTarget, "", func() {
					native.Row(c).FillWidth().Gap(8).AlignItems(native.Center).Children(func() {
						kit.TextInput(c, &modal.target).Grow(1).Shrink(1).MinWidth(0).Label(m.WorkbenchItemTarget)
						if modal.itemType == string(model.ItemTypeApp) {
							if kit.Button(c, m.WorkbenchBrowseFile, icons.FolderOpen, false).Clicked() {
								w.browseWorkbenchTarget(false)
							}
						} else if modal.itemType == string(model.ItemTypeFolder) {
							if kit.Button(c, m.WorkbenchBrowseFolder, icons.FolderOpen, false).Clicked() {
								w.browseWorkbenchTarget(true)
							}
						}
					})
				})
				kit.Stack(c, m.WorkbenchItemDesc, "", func() {
					kit.TextInput(c, &modal.description).FillWidth().Label(m.WorkbenchItemDesc)
				})
				if modal.itemType == string(model.ItemTypeApp) {
					kit.Stack(c, m.WorkbenchItemArgs, "", func() {
						kit.TextInput(c, &modal.args).FillWidth().Label(m.WorkbenchItemArgs)
					})
					kit.Toggle(c, &modal.runAsAdmin, m.WorkbenchItemAdmin, "")
				}
			})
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
