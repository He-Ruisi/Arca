//go:build windows

package ui

import (
	"context"
	"fmt"
	"strings"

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
	initialized bool
	loading     bool
	downloading string
	query       string
	category    string
	categories  []string
	tools       []model.NirSoftToolView
	selected    int
	list        native.ListState
	split       kit.SplitState
	statusError string
	notice      string
	avModal     nirsoftAVModalState
	iconBitmaps map[string]*native.Bitmap
	iconPending map[string]bool
	iconFailed  map[string]bool
	iconCtx     context.Context
	iconCancel  context.CancelFunc
}

func (w *MainWindow) ensureNirSoftInitialized() {
	ns := &w.desktop.nirsoft
	if ns.initialized {
		return
	}
	ns.initialized = true
	ns.selected = -1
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
	go func() {
		tools, err := svc.ListTools(context.Background(), query, category)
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

	native.Row(c).FillWidth().GapX(12).GapY(8).Wrap().AlignItems(native.Center).Children(func() {
		native.Box(c).Basis(260).Grow(1).MinWidth(180).Children(func() {
			if kit.TextInput(c, &ns.query).FillWidth().Placeholder(m.NirSoftSearchPlaceholder).Label(m.NirSoftSearchPlaceholder).Changed() {
				w.loadNirSoftAsync()
			}
		})
		catOptions := []kit.SelectOption{{Value: "all", Label: m.NirSoftCategoryAll}}
		for _, cat := range ns.categories {
			catOptions = append(catOptions, kit.SelectOption{Value: cat, Label: cat})
		}
		native.Box(c).Width(140).Shrink(0).Children(func() {
			changed, _ := kit.Select(c, &ns.category, catOptions)
			if changed {
				w.loadNirSoftAsync()
			}
		})
		kit.Badge(c, fmt.Sprintf(m.NirSoftCount, len(ns.tools)), kit.ToneNeutral)
		if kit.Button(c, m.NirSoftCopyDir, icons.FolderOpen, false).Clicked() {
			w.copyNirSoftManagedDir(m.NirSoftCopiedDir)
		}
	})

	p, t := kit.Colors(c), c.Theme()
	if ns.statusError != "" {
		native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.DangerSoft).Children(func() {
			kit.Help(c, ns.statusError).TextColor(t.Danger)
		})
	} else if ns.notice != "" {
		native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.SuccessSoft).Children(func() {
			kit.Help(c, ns.notice).TextColor(t.Success)
		})
	}

	area := native.Column(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline)
	area.Children(func() {
		width, _ := c.Size()
		if width < 908 {
			native.Column(c).FillWidth().Height(220).Shrink(0).Children(func() { w.nativeNirSoftList(c, m) })
			native.Column(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline).Children(func() { w.nativeNirSoftDetail(c, m) })
		} else {
			kit.Split(c, &ns.split, kit.SplitOptions{Label: m.ResizePanels, MinFirst: 28, MinSecond: 32},
				func() { w.nativeNirSoftList(c, m) },
				func() { w.nativeNirSoftDetail(c, m) },
			).Grow(1).MinHeight(0)
		}
	})
}

func (w *MainWindow) nativeNirSoftList(c *native.Context, m i18n.Messages) {
	ns := &w.desktop.nirsoft
	area := native.Column(c).Fill().Padding(12, 12, 12, 0).Gap(4)
	area.Children(func() {
		if len(ns.tools) == 0 {
			native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
				kit.Help(c, m.NirSoftEmpty).TextAlign(native.Center)
			})
			return
		}

		theme := c.Theme()
		listTheme := *theme
		listTheme.Accent, listTheme.AccentText = kit.Colors(c).Selected, theme.Text
		c.SetTheme(&listTheme)
		native.List(c, &ns.list, len(ns.tools), func(index int) {
			c.SetTheme(theme)
			defer c.SetTheme(&listTheme)
			item := ns.tools[index]
			native.Row(c).FillWidth().Padding(8, 10).Gap(10).AlignItems(native.Center).Children(func() {
				if bmp := w.nirsoftIcon(item.IconCacheFile); bmp != nil {
					native.Image(c, bmp).Size(24, 24).Shrink(0)
				} else {
					native.Icon(c, icons.Stopwatch).Size(24, 24).Shrink(0).TextColor(theme.TextMuted)
				}
				native.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					native.Text(c, item.Tool.ZhName).SingleLine().Ellipsis("…").Tooltip(item.Tool.ZhName)
					sub := item.Tool.Category
					if len(item.Tool.Tags) > 0 {
						sub += " · " + strings.Join(item.Tool.Tags[:min(3, len(item.Tool.Tags))], " / ")
					}
					kit.Caption(c, sub).SingleLine().Ellipsis("…")
				})
				if item.Tool.IsAVSensitive {
					kit.Badge(c, "⚠️ "+m.NirSoftAVBadge, kit.ToneWarning)
				}
				if item.HasUpdate {
					kit.Badge(c, m.NirSoftHasUpdate, kit.ToneAccent)
				} else if item.Installed {
					kit.Badge(c, m.NirSoftInstalled, kit.ToneSuccess)
				}
			})
		}).Grow(1).MinHeight(0).Padding(0, programScrollbarGutter, 0, 0).Gap(4).Label(m.NirSoftTab)
		c.SetTheme(theme)
	})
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

	native.Scroll(c).Fill().Padding(16, 20).Children(func() {
		native.Column(c).FillWidth().Gap(kit.GroupGap).Children(func() {
			native.Column(c).FillWidth().Gap(8).Children(func() {
				native.Row(c).FillWidth().Gap(10).AlignItems(native.Center).Wrap().Children(func() {
					if bmp := w.nirsoftIcon(view.IconCacheFile); bmp != nil {
						native.Image(c, bmp).Size(36, 36).Shrink(0)
					} else {
						native.Icon(c, icons.Stopwatch).Size(36, 36).Shrink(0).TextColor(c.Theme().TextMuted)
					}
					kit.Heading(c, tool.ZhName).Grow(1).Shrink(1).MinWidth(0)
					if tool.Category != "" {
						kit.Badge(c, tool.Category, kit.ToneNeutral)
					}
					if tool.IsAVSensitive {
						kit.Badge(c, "⚠️ "+m.NirSoftAVBadge, kit.ToneWarning)
					}
					if view.HasUpdate {
						kit.Badge(c, m.NirSoftHasUpdate, kit.ToneAccent)
					} else if view.Installed {
						kit.Badge(c, m.NirSoftInstalled, kit.ToneSuccess)
					}
				})
				kit.Body(c, tool.ZhDesc)
				if len(tool.Tags) > 0 {
					native.Row(c).FillWidth().Gap(6).Wrap().AlignItems(native.Center).Children(func() {
						kit.Caption(c, m.NirSoftTagsLabel+":")
						for _, tag := range tool.Tags {
							kit.Badge(c, tag, kit.ToneAccent)
						}
					})
				}

				native.Row(c).FillWidth().Gap(8).Wrap().AlignItems(native.Center).Children(func() {
					if !view.Installed || view.HasUpdate {
						actionLabel := m.NirSoftGet
						if view.HasUpdate {
							actionLabel = m.NirSoftUpdate
						}
						if busyThis {
							actionLabel = m.NirSoftDownloading
						}
						if kit.PrimaryButton(c, actionLabel, icons.Add, busyThis).Disabled(ns.downloading != "").Clicked() {
							w.requestNirSoftInstall(tool)
						}
					}
					if view.Installed {
						if kit.PrimaryButton(c, m.CatalogLaunch, icons.Play, false).Clicked() {
							w.launchNirSoftTool(tool.Slug, false)
						}
						if kit.Button(c, m.CatalogRunAsAdmin, icons.Rocket, false).Clicked() {
							w.launchNirSoftTool(tool.Slug, true)
						}
						if kit.Button(c, m.CatalogOpenLocation, icons.FolderOpen, false).Clicked() {
							w.openNirSoftLocation(tool.Slug)
						}
						if w.callbacks.Workbench != nil {
							if kit.Button(c, m.WorkbenchSendToWorkbench, icons.Rocket, false).Clicked() {
								w.sendCatalogAppToWorkbench(nirsoft.ToMergedApp(view))
							}
						}
						if kit.QuietDangerButton(c, m.CatalogRemoveDir, icons.TrashBin, false).Disabled(ns.downloading != "").Clicked() {
							w.removeNirSoftTool(tool.Slug)
						}
					}
				})
			})

			kit.Section(c, nil, m.CatalogDetailsTitle, "", func() {
				kit.Panel(c, func() {
					kit.Row(c, m.CatalogVersion, "", func() { kit.Mono(c, tool.Version).Selectable() })
					if view.Installed {
						kit.Stack(c, m.CatalogExePath, "", func() { kit.Mono(c, view.InstalledInfo.ExePath).Selectable() })
					}
					if tool.URL64 != "" {
						kit.Stack(c, m.NirSoftSourceURL, "", func() { kit.Mono(c, tool.URL64).Selectable() })
					}
				})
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

