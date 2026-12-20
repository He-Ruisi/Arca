//go:build windows

package ui

import (
	"context"
	"fmt"

	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"arca/internal/i18n"
	"arca/internal/model"
	"arca/internal/nirsoft"
	"arca/internal/ui/kit"
	"arca/internal/ui/kit/icons"
)

type nirsoftAVModalState struct {
	open bool
	tool model.NirSoftTool
}

type nirsoftState struct {
	initialized   bool
	loading       bool
	downloading   string
	query         string
	category      string
	onlyInstalled bool
	detailOpen    bool
	categories    []string
	tools         []model.NirSoftToolView
	selected      int
	list          native.ListState
	split         kit.SplitState
	statusError   string
	notice        string
	avModal       nirsoftAVModalState
	iconBitmaps   map[string]*native.Bitmap
	iconPending   map[string]bool
	iconFailed    map[string]bool
	iconCtx       context.Context
	iconCancel    context.CancelFunc
}

func (w *MainWindow) ensureNirSoftInitialized() {
	ns := &w.desktop.nirsoft
	if ns.initialized {
		return
	}
	ns.initialized = true
	ns.selected = -1
	ns.detailOpen = true
	if ns.category == "" {
		ns.category = "all"
	}
	if ns.split.Percent == 0 {
		ns.split.Percent = 42
	}
	w.resetNirSoftList(0)
	if w.callbacks.NirSoft != nil {
		ns.categories = w.callbacks.NirSoft.Categories()
		w.loadNirSoftAsync()
	}
}

func (w *MainWindow) resetNirSoftList(first int) {
	ns := &w.desktop.nirsoft
	ns.list = native.ListState{
		Selected: &ns.selected,
		Key:      func(i int) any { return w.desktop.nirsoft.tools[i].Tool.Slug },
		Label: func(i int) string {
			return w.desktop.nirsoft.tools[i].Tool.ZhName
		},
	}
	ns.list.ScrollTo(first, native.Start)
}

func (w *MainWindow) loadNirSoftAsync() {
	svc := w.callbacks.NirSoft
	if svc == nil {
		return
	}
	ns := &w.desktop.nirsoft
	ns.loading = true
	ns.statusError = ""
	query := ns.query
	category := ns.category
	onlyInstalled := ns.onlyInstalled
	go func() {
		tools, err := svc.ListTools(context.Background(), query, category)
		if err == nil && onlyInstalled {
			var filtered []model.NirSoftToolView
			for _, item := range tools {
				if item.Installed {
					filtered = append(filtered, item)
				}
			}
			tools = filtered
		}
		w.Synchronize(func() {
			state := &w.desktop.nirsoft
			state.loading = false
			if err != nil {
				state.statusError = err.Error()
				return
			}
			prevSlug := ""
			if state.selected >= 0 && state.selected < len(state.tools) {
				prevSlug = state.tools[state.selected].Tool.Slug
			}
			state.tools = tools
			state.selected = -1
			if prevSlug != "" {
				for i, t := range tools {
					if t.Tool.Slug == prevSlug {
						state.selected = i
						break
					}
				}
			}
			if state.selected < 0 && len(tools) > 0 {
				state.selected = 0
			}
			w.resetNirSoftList(0)
		})
	}()
}

func (w *MainWindow) nativeNirSoft(c *native.Context, m i18n.Messages) {
	w.ensureNirSoftInitialized()
	ns := &w.desktop.nirsoft
	if w.callbacks.NirSoft == nil {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Help(c, m.NirSoftUnavailable).TextAlign(native.Center)
		})
		return
	}

	p, t := kit.Colors(c), c.Theme()
	// 3-group top toolbar aligned with Local Apps: Left filter | Center pill search | Right icon actions.
	native.Row(c).FillWidth().Gap(10).AlignItems(native.Center).Wrap().Children(func() {
		native.Row(c).Gap(6).Shrink(0).AlignItems(native.Center).Children(func() {
			catOptions := []kit.SelectOption{{Value: "all", Label: m.NirSoftCategoryAll}}
			for _, cat := range ns.categories {
				catOptions = append(catOptions, kit.SelectOption{Value: cat, Label: cat})
			}
			if catalogIconSelect(c, &ns.category, catOptions, icons.Grid, m.NirSoftCategoryAll, ns.category != "all") {
				w.loadNirSoftAsync()
			}
		})

		native.Box(c).Basis(180).Grow(1).MinWidth(120).Children(func() {
			if kit.TextInput(c, &ns.query).FillWidth().Radius(kit.PillRadius).
				Placeholder(m.NirSoftSearchPlaceholder).Label(m.NirSoftSearchPlaceholder).Changed() {
				w.loadNirSoftAsync()
			}
		})

		native.Row(c).Gap(4).Shrink(0).AlignItems(native.Center).Children(func() {
			if catalogToolbarIconToggle(c, icons.Check, m.NirSoftInstalled, ns.onlyInstalled, t.Success).Clicked() {
				ns.onlyInstalled = !ns.onlyInstalled
				w.loadNirSoftAsync()
			}
			native.Box(c).Width(1).Height(16).Background(p.Hairline).Margin(0, 4).Shrink(0)
			if kit.IconButton(c, icons.FolderOpen, m.NirSoftCopyDir).Clicked() {
				w.copyNirSoftManagedDir(m.NirSoftCopiedDir)
			}
			if catalogToolbarIconToggle(c, icons.PanelRight, m.CatalogDetailToggle, ns.detailOpen, t.Text).Clicked() {
				ns.detailOpen = !ns.detailOpen
			}
		})
	})

	if ns.statusError != "" {
		native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.DangerSoft).Children(func() {
			kit.Help(c, ns.statusError).TextColor(t.Danger)
		})
	} else if ns.notice != "" {
		native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.SuccessSoft).Children(func() {
			kit.Help(c, ns.notice).TextColor(t.Success)
		})
	}

	showDetail := ns.detailOpen && ns.selected >= 0 && ns.selected < len(ns.tools)
	native.Row(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline).Children(func() {
		native.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			w.nativeNirSoftList(c, m, showDetail)
		})
		if showDetail {
			native.Column(c).Width(296).Shrink(0).FillHeight().BorderWidth(0, 0, 0, 1).BorderColor(p.Hairline).Children(func() {
				w.nativeNirSoftDetail(c, m)
			})
		}
	})
}

func (w *MainWindow) nativeNirSoftList(c *native.Context, m i18n.Messages, detailOpen bool) {
	ns := &w.desktop.nirsoft
	p, theme := kit.Colors(c), c.Theme()
	winW, _ := c.Size()
	compact := detailOpen && winW < 1180

	if ns.loading && len(ns.tools) == 0 {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Loader(c)
		})
		return
	}
	if len(ns.tools) == 0 {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Help(c, m.NirSoftEmpty).TextAlign(native.Center)
		})
		return
	}

	const quickActionW float32 = 28
	const catColW float32 = 84
	const verColW float32 = 64
	const statusColW float32 = 52

	// Fixed column header row aligned with Local Apps
	native.Row(c).FillWidth().Shrink(0).Padding(8, 10+programScrollbarGutter, 8, 10).Gap(10).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Hairline).AlignItems(native.Center).Children(func() {
		kit.Caption(c, m.CatalogSortName).Grow(1).Shrink(1).MinWidth(140).FontWeight(600).SingleLine()
		if !compact {
			kit.Caption(c, m.CatalogCategory).Width(catColW).Shrink(0).FontWeight(600).SingleLine()
			kit.Caption(c, m.CatalogVersion).Width(verColW).Shrink(0).FontWeight(600).SingleLine().TextAlign(native.End)
		}
		kit.Caption(c, m.CatalogColSource).Width(statusColW).Shrink(0).FontWeight(600).SingleLine().TextAlign(native.End)
		native.Box(c).Width(quickActionW).Shrink(0)
	})

	prevSelected := ns.selected
	listTheme := *theme
	listTheme.Accent, listTheme.AccentText = p.Selected, theme.Text
	c.SetTheme(&listTheme)
	native.List(c, &ns.list, len(ns.tools), func(index int) {
		c.SetTheme(theme)
		defer c.SetTheme(&listTheme)
		item := ns.tools[index]
		row := native.Row(c).FillWidth().MinHeight(34).Padding(5, 10).Gap(10).AlignItems(native.Center)
		if index%2 == 1 && index != ns.selected {
			row.Background(theme.Surface.Mix(theme.Background, 0.55))
		}
		showQuick := row.Hovered() || index == ns.selected
		row.Children(func() {
			native.Row(c).Grow(1).Shrink(1).MinWidth(140).Gap(8).AlignItems(native.Center).Children(func() {
				if bmp := w.nirsoftIcon(item.IconCacheFile); bmp != nil {
					native.Image(c, bmp).Size(20, 20).Shrink(0)
				} else {
					catalogFallbackIcon(c, item.Tool.ZhName, 20)
				}
				native.Text(c, item.Tool.ZhName).SingleLine().Ellipsis("…").Tooltip(item.Tool.ZhName).Shrink(1).MinWidth(0)
				if item.Tool.IsAVSensitive {
					native.Box(c).Size(7, 7).Radius(kit.PillRadius).Background(theme.Warning).Shrink(0).Tooltip(m.NirSoftAVBadge)
				}
			})
			if !compact {
				cat := item.Tool.Category
				if cat == "" {
					cat = "—"
				}
				kit.Caption(c, cat).Width(catColW).Shrink(0).SingleLine().Ellipsis("…").Tooltip(cat)
				ver := item.Tool.Version
				if ver == "" {
					ver = "—"
				}
				kit.Caption(c, ver).Width(verColW).Shrink(0).SingleLine().TextAlign(native.End)
			}
			statusText := "—"
			statusColor := theme.TextMuted
			if item.HasUpdate {
				statusText = m.NirSoftHasUpdate
				statusColor = theme.Accent
			} else if item.Installed {
				statusText = m.NirSoftInstalled
				statusColor = theme.Success
			}
			kit.Caption(c, statusText).Width(statusColW).Shrink(0).SingleLine().TextAlign(native.End).TextColor(statusColor)

			native.Box(c).Width(quickActionW).Height(24).Shrink(0).Justify(native.Center).AlignItems(native.Center).Children(func() {
				if showQuick {
					if item.Installed {
						playBtn := native.ButtonBase(c).Size(24, 24).Radius(kit.ItemRadius).
							Justify(native.Center).AlignItems(native.Center).
							TextColor(theme.TextMuted).Label(m.CatalogLaunch + " " + item.Tool.ZhName).Tooltip(m.CatalogLaunch)
						if playBtn.Pressed() {
							playBtn.Background(theme.SurfacePressed).TextColor(theme.Text)
						} else if playBtn.Hovered() {
							playBtn.Background(theme.SurfaceHover).TextColor(theme.Text)
						}
						if playBtn.Children(func() {
							native.Icon(c, icons.Play).Size(13, 13)
						}).Clicked() {
							w.launchNirSoftTool(item.Tool.Slug, false)
						}
					} else {
						getBtn := native.ButtonBase(c).Size(24, 24).Radius(kit.ItemRadius).
							Justify(native.Center).AlignItems(native.Center).
							TextColor(theme.TextMuted).Label(m.NirSoftGet + " " + item.Tool.ZhName).Tooltip(m.NirSoftGet)
						if getBtn.Disabled(ns.downloading != ""); getBtn.Pressed() {
							getBtn.Background(theme.SurfacePressed).TextColor(theme.Text)
						} else if getBtn.Hovered() {
							getBtn.Background(theme.SurfaceHover).TextColor(theme.Text)
						}
						if getBtn.Children(func() {
							native.Icon(c, icons.Add).Size(13, 13)
						}).Clicked() {
							w.requestNirSoftInstall(item.Tool)
						}
					}
				}
			})
		})
	}).Grow(1).MinHeight(0).Padding(0, programScrollbarGutter, 0, 0).Gap(1).Label(m.NirSoftTab)
	c.SetTheme(theme)
	if ns.selected != prevSelected && ns.selected >= 0 {
		ns.detailOpen = true
	}
}

func (w *MainWindow) nativeNirSoftDetail(c *native.Context, m i18n.Messages) {
	ns := &w.desktop.nirsoft
	if ns.selected < 0 || ns.selected >= len(ns.tools) {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Help(c, m.NirSoftSelectHint).TextAlign(native.Center)
		})
		return
	}
	view := ns.tools[ns.selected]
	tool := view.Tool
	busyThis := ns.downloading == tool.Slug
	t := c.Theme()

	native.Scroll(c).Fill().Padding(14, 16).Children(func() {
		native.Column(c).FillWidth().Gap(12).Children(func() {
			// Drawer Header: 40px Icon + Title + Slug + Close (X)
			native.Row(c).FillWidth().Gap(10).AlignItems(native.Start).Children(func() {
				if bmp := w.nirsoftIcon(view.IconCacheFile); bmp != nil {
					native.Image(c, bmp).Size(40, 40).Shrink(0)
				} else {
					catalogFallbackIcon(c, tool.ZhName, 40)
				}
				native.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					native.Text(c, tool.ZhName).FontSize(15).FontWeight(600).SingleLine().Ellipsis("…").Tooltip(tool.ZhName)
					kit.Caption(c, tool.Slug).SingleLine().Ellipsis("…")
				})
				if kit.IconButton(c, icons.Close, m.CatalogCancel).Clicked() {
					ns.detailOpen = false
				}
			})

			if tool.ZhDesc != "" {
				kit.Caption(c, tool.ZhDesc).FillWidth()
			}

			// Badges (AV warning / tags)
			if tool.IsAVSensitive || len(tool.Tags) > 0 {
				native.Row(c).FillWidth().Gap(6).Wrap().AlignItems(native.Center).Children(func() {
					if tool.IsAVSensitive {
						kit.Badge(c, "⚠️ "+m.NirSoftAVBadge, kit.ToneWarning)
					}
					for _, tag := range tool.Tags {
						kit.Badge(c, tag, kit.ToneAccent)
					}
				})
			}

			// Action Row 1: Primary (Launch if installed, else Get) + Admin + Open Location
			if !view.Installed || view.HasUpdate {
				actionLabel := m.NirSoftGet
				if view.HasUpdate {
					actionLabel = m.NirSoftUpdate
				}
				if busyThis {
					actionLabel = m.NirSoftDownloading
				}
				if kit.PrimaryButton(c, actionLabel, icons.Add, busyThis).FillWidth().Disabled(ns.downloading != "").Clicked() {
					w.requestNirSoftInstall(tool)
				}
			}
			if view.Installed {
				native.Row(c).FillWidth().Gap(8).AlignItems(native.Center).Children(func() {
					if kit.PrimaryButton(c, m.CatalogLaunch, icons.Play, false).Grow(1).Clicked() {
						w.launchNirSoftTool(tool.Slug, false)
					}
					if kit.Button(c, "", icons.Shield, false).Size(kit.ControlHeight, kit.ControlHeight).Padding(0).
						Label(m.CatalogRunAsAdmin).Tooltip(m.CatalogRunAsAdmin).Clicked() {
						w.launchNirSoftTool(tool.Slug, true)
					}
					if kit.Button(c, "", icons.FolderOpen, false).Size(kit.ControlHeight, kit.ControlHeight).Padding(0).
						Label(m.CatalogOpenLocation).Tooltip(m.CatalogOpenLocation).Clicked() {
						w.openNirSoftLocation(tool.Slug)
					}
				})

				// Action Row 2: Remove + Send to Workbench
				native.Row(c).FillWidth().Gap(6).AlignItems(native.Center).Children(func() {
					if kit.QuietDangerButton(c, m.CatalogRemoveDir, icons.TrashBin, false).Grow(1).Padding(0, 8).Gap(4).Border(1, t.Border).Disabled(ns.downloading != "").Clicked() {
						w.removeNirSoftTool(tool.Slug)
					}
					if w.callbacks.Workbench != nil {
						if kit.Button(c, "", icons.Rocket, false).Size(kit.ControlHeight, kit.ControlHeight).Padding(0).
							Label(m.WorkbenchSendToWorkbench).Tooltip(m.WorkbenchSendToWorkbench).Clicked() {
							w.sendCatalogAppToWorkbench(nirsoft.ToMergedApp(view))
						}
					}
				})
			}

			// Compact white rounded cards aligned with Local Apps
			native.Column(c).FillWidth().Gap(10).Children(func() {
				// Card 1: Basic Info
				kit.Panel(c, func() {
					if tool.Version != "" {
						catalogMetaRow(c, m.CatalogVersion, tool.Version, true)
					}
					if tool.Category != "" {
						catalogMetaRow(c, m.CatalogCategory, tool.Category, false)
					}
					statusVal := "—"
					if view.HasUpdate {
						statusVal = m.NirSoftHasUpdate
					} else if view.Installed {
						statusVal = m.NirSoftInstalled
					}
					catalogMetaRow(c, m.CatalogColSource, statusVal, false)
				})

				// Card 2: Paths & Source URL
				if view.Installed || tool.URL64 != "" {
					kit.Panel(c, func() {
						if view.Installed && view.InstalledInfo.ExePath != "" {
							catalogCompactPathRow(c, m.CatalogExePath, view.InstalledInfo.ExePath)
						}
						if tool.URL64 != "" {
							catalogCompactPathRow(c, m.NirSoftSourceURL, tool.URL64)
						}
					})
				}
			})
		})
	})
}

func (w *MainWindow) requestNirSoftInstall(tool model.NirSoftTool) {
	if tool.IsAVSensitive {
		w.desktop.nirsoft.avModal = nirsoftAVModalState{
			open: true,
			tool: tool,
		}
		return
	}
	w.installNirSoftTool(tool.Slug)
}

func (w *MainWindow) installNirSoftTool(slug string) {
	svc := w.callbacks.NirSoft
	if svc == nil || w.desktop.nirsoft.downloading != "" {
		return
	}
	w.desktop.nirsoft.downloading = slug
	w.desktop.nirsoft.statusError = ""
	w.desktop.nirsoft.notice = ""
	go func() {
		_, err := svc.DownloadAndInstall(context.Background(), slug)
		w.Synchronize(func() {
			w.desktop.nirsoft.downloading = ""
			if err != nil {
				w.desktop.nirsoft.statusError = err.Error()
				return
			}
			w.loadNirSoftAsync()
		})
	}()
}

func (w *MainWindow) launchNirSoftTool(slug string, admin bool) {
	svc := w.callbacks.NirSoft
	if svc == nil {
		return
	}
	w.desktop.nirsoft.statusError = ""
	go func() {
		if err := svc.Launch(context.Background(), slug, admin); err != nil {
			w.Synchronize(func() { w.desktop.nirsoft.statusError = err.Error() })
		}
	}()
}

func (w *MainWindow) openNirSoftLocation(slug string) {
	svc := w.callbacks.NirSoft
	if svc == nil {
		return
	}
	go func() {
		if err := svc.OpenLocation(context.Background(), slug); err != nil {
			w.Synchronize(func() { w.desktop.nirsoft.statusError = err.Error() })
		}
	}()
}

func (w *MainWindow) removeNirSoftTool(slug string) {
	svc := w.callbacks.NirSoft
	if svc == nil {
		return
	}
	go func() {
		if err := svc.Remove(context.Background(), slug); err != nil {
			w.Synchronize(func() { w.desktop.nirsoft.statusError = err.Error() })
			return
		}
		w.Synchronize(func() { w.loadNirSoftAsync() })
	}()
}

func (w *MainWindow) copyNirSoftManagedDir(notice string) {
	svc := w.callbacks.NirSoft
	if svc == nil {
		return
	}
	dir := svc.ManagedRootDir()
	if dir != "" {
		mygo.Clipboard.WriteText(dir)
		w.desktop.nirsoft.notice = notice + ": " + dir
	}
}

func (w *MainWindow) nativeNirSoftAVModal(c *native.Context, m i18n.Messages) {
	st := &w.desktop.nirsoft.avModal
	if !st.open {
		return
	}
	dir := ""
	if w.callbacks.NirSoft != nil {
		dir = w.callbacks.NirSoft.ManagedRootDir()
	}
	width, _ := c.Size()
	native.Modal(c, &st.open, func() {
		native.Column(c).Width(min(540, max(360, width-80))).Gap(14).Children(func() {
			kit.Heading(c, m.NirSoftAVModalTitle)
			kit.Body(c, fmt.Sprintf(m.NirSoftAVModalBody, st.tool.ZhName))
			if dir != "" {
				kit.Panel(c, func() {
					kit.Stack(c, m.NirSoftCopyDir, "", func() {
						kit.Mono(c, dir).Selectable()
					})
				})
			}
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Wrap().Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Clicked() {
					st.open = false
				}
				if dir != "" {
					if kit.Button(c, m.NirSoftCopyDir, icons.FolderOpen, false).Clicked() {
						w.copyNirSoftManagedDir(m.NirSoftCopiedDir)
					}
				}
				if kit.PrimaryButton(c, m.NirSoftAVContinue, icons.Add, false).Clicked() {
					slug := st.tool.Slug
					st.open = false
					w.installNirSoftTool(slug)
				}
			})
		})
	})
}

func (w *MainWindow) nirsoftIcon(cacheFile string) *native.Bitmap {
	if cacheFile == "" || w.callbacks.NirSoft == nil {
		return nil
	}
	ns := &w.desktop.nirsoft
	if bmp := ns.iconBitmaps[cacheFile]; bmp != nil {
		return bmp
	}
	if ns.iconFailed[cacheFile] || ns.iconPending[cacheFile] {
		return nil
	}
	path := w.callbacks.NirSoft.IconCachePath(cacheFile)
	if path == "" {
		return nil
	}
	if ns.iconBitmaps == nil {
		ns.iconBitmaps = make(map[string]*native.Bitmap)
	}
	if ns.iconPending == nil {
		ns.iconPending = make(map[string]bool)
	}
	if ns.iconFailed == nil {
		ns.iconFailed = make(map[string]bool)
	}
	if ns.iconCtx == nil {
		ns.iconCtx, ns.iconCancel = context.WithCancel(context.Background())
	}
	ctx := ns.iconCtx
	ns.iconPending[cacheFile] = true
	go func() {
		bmp, err := loadPNGAsBitmap(path)
		w.Synchronize(func() {
			if ctx.Err() != nil {
				return
			}
			delete(w.desktop.nirsoft.iconPending, cacheFile)
			if err != nil || bmp == nil {
				if w.desktop.nirsoft.iconFailed != nil {
					w.desktop.nirsoft.iconFailed[cacheFile] = true
				}
				return
			}
			if w.desktop.nirsoft.iconBitmaps != nil {
				w.desktop.nirsoft.iconBitmaps[cacheFile] = bmp
			}
		})
	}()
	return nil
}

func (w *MainWindow) clearNirSoftIcons() {
	ns := &w.desktop.nirsoft
	if ns.iconCancel != nil {
		ns.iconCancel()
		ns.iconCancel = nil
	}
	ns.iconCtx = nil
	ns.iconBitmaps = nil
	ns.iconPending = nil
	ns.iconFailed = nil
}

