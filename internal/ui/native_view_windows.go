//go:build windows

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"arca/internal/config"
	"arca/internal/i18n"
	"arca/internal/shellapp"
	"arca/internal/stringutil"
	"arca/internal/ui/kit"
	"arca/internal/ui/kit/icons"
	"arca/internal/win32"
)

const (
	pageWorkbench = 0
	pageCatalog   = 1
	pagePrograms  = 2
	pageNirSoft   = 3
	pageSettings  = 4
)

type desktopState struct {
	window                *mygo.Window
	initialized           bool
	selected              int
	list                  native.ListState
	icons                 map[string]*native.Bitmap
	argsDirty             bool
	workingDirectoryDirty bool
	numberCommits         []func()
	frameNumberCommits    []func()
	frameBlurCommits      []func()
	exitPressed           bool
	orderOptions          []string
	pageTab               int
	detailTab             int
	detailFor             string
	split                 kit.SplitState
	removeID              string
	sidebarCollapsed      bool
	sidebarWorkspacesOpen bool
	deviceModel           string
	deviceCPU             string
	deviceLoaded          bool
	catalog               catalogState
	workbench             workbenchState
	nirsoft               nirsoftState
}

func nativeAction(c *native.Context, label string, icon *native.SVG) native.Element {
	return kit.Button(c, strings.TrimPrefix(label, "← "), icon, false).Label(label)
}

// The sidebar stays fixed on the base canvas while the active page floats
// inside a rounded outer frame with its radius controlled by Settings.RadiusLevel.
func (w *MainWindow) nativeView(c *native.Context) {
	c.SetTheme(kit.ThemeFor(c.Preferences(), w.settings.Theme, c.Theme().Dark, w.settings.RadiusLevel))
	w.desktop.frameNumberCommits = nil
	w.desktop.frameBlurCommits = nil
	w.desktop.exitPressed = false
	if !w.desktop.initialized {
		w.desktop.initialized = true
		w.desktop.selected = -1
		w.resetNativeList(0)
		w.desktop.split.Percent = 40
		w.desktop.sidebarWorkspacesOpen = true
	}
	if !w.desktop.deviceLoaded {
		w.desktop.deviceLoaded = true
		info := win32.ReadDeviceInfo()
		w.desktop.deviceModel = info.Model
		w.desktop.deviceCPU = info.CPU
	}
	if count := len(w.settings.ManagedApps); len(w.desktop.orderOptions) != count {
		w.desktop.orderOptions = make([]string, count)
		for i := range w.desktop.orderOptions {
			w.desktop.orderOptions[i] = strconv.Itoa(i + 1)
		}
	}
	m := i18n.For(w.settings.Language)
	p, t := kit.Colors(c), c.Theme()
	frameR := kit.FrameRadius(w.settings.RadiusLevel)
	contentTopPad := float32(10)
	if w.desktop.window != nil {
		contentTopPad = 0
	}
	var dropped, replacement []string
	native.Column(c).Fill().Background(p.Sidebar).Children(func() {
		w.nativeTitleBar(c)
		native.Row(c).Grow(1).MinHeight(0).FillWidth().Background(p.Sidebar).Children(func() {
			w.nativeSidebar(c, m)
			native.Column(c).Grow(1).MinWidth(0).FillHeight().Padding(contentTopPad, 10, 10, 0).Children(func() {
				native.Column(c).Grow(1).MinHeight(0).FillWidth().
					Background(t.Background).Radius(frameR).Border(1, t.Border).Padding(2).Children(func() {
					w.nativeHeader(c, m)
					dropped, replacement = w.nativePageContent(c, m)
				})
			})
		})
	})
	w.nativeCatalogEditModal(c, m)
	w.nativeCatalogDirsModal(c, m)
	w.nativeCatalogLeftoversModal(c, m)
	w.nativeCatalogRemoveModal(c, m)
	w.nativeWorkbenchWorkspaceModal(c, m)
	w.nativeWorkbenchItemModal(c, m)
	w.nativeWorkbenchBookmarkModal(c, m)
	w.nativeNirSoftAVModal(c, m)
	w.desktop.numberCommits = w.desktop.frameNumberCommits
	// Read the footer's exit gesture before blur saves. Pointer-down moves
	// focus first; do not block its matching click in a save/validation call.
	if !w.desktop.exitPressed && !w.closing.Load() {
		for _, commit := range w.desktop.frameBlurCommits {
			commit()
		}
	}
	// Finish rows and editor before changing their identities.
	if len(replacement) > 0 {
		w.nativeReplacePaths(replacement)
	} else if len(dropped) > 0 {
		w.nativeDropPaths(dropped)
	}
	if id := w.desktop.removeID; id != "" {
		w.desktop.removeID = ""
		w.nativeRemove(id)
	}
}

func (w *MainWindow) nativeHeaderTitleAndBadge(m i18n.Messages) (string, string) {
	switch w.desktop.pageTab {
	case pageWorkbench:
		title := m.WorkbenchTab
		for _, ws := range w.desktop.workbench.workspaces {
			if ws.ID == w.desktop.workbench.activeWorkspaceID {
				title = ws.Name
				break
			}
		}
		return title, fmt.Sprintf(m.HeaderItemCount, len(w.desktop.workbench.items))
	case pageCatalog:
		var totalKB int64
		for _, a := range w.desktop.catalog.apps {
			totalKB += a.EstimatedSizeKB
		}
		badge := fmt.Sprintf(m.HeaderItemCount, len(w.desktop.catalog.apps))
		if totalKB > 0 {
			badge += " · " + formatSizeKB(totalKB)
		}
		return m.CatalogTab, badge
	case pagePrograms:
		return m.ManagedListTitle, fmt.Sprintf(m.ManagedProgramCount, len(w.settings.ManagedApps))
	case pageNirSoft:
		return m.NirSoftTab, fmt.Sprintf(m.NirSoftCount, len(w.desktop.nirsoft.tools))
	case pageSettings:
		return m.SettingsTab, ""
	default:
		return m.WorkbenchTab, ""
	}
}

func (w *MainWindow) nativeHeader(c *native.Context, m i18n.Messages) {
	title, badge := w.nativeHeaderTitleAndBadge(m)
	p, t := kit.Colors(c), c.Theme()
	native.Row(c).Padding(12, 20).Gap(10).AlignItems(native.Center).Children(func() {
		if w.desktop.pageTab == pageWorkbench && w.desktop.sidebarCollapsed && len(w.desktop.workbench.workspaces) > 0 {
			wb := &w.desktop.workbench
			native.Row(c).Gap(6).AlignItems(native.Center).Wrap().Children(func() {
				for _, ws := range wb.workspaces {
					workspace := ws
					active := workspace.ID == wb.activeWorkspaceID
					pill := native.ButtonBase(c).MinHeight(30).Padding(0, 12).Radius(kit.PillRadius).
						Justify(native.Center).AlignItems(native.Center).Label(workspace.Name)
					if active {
						pill.Background(p.Selected).TextColor(t.Text)
					} else if pill.Hovered() {
						pill.Background(t.SurfaceHover).TextColor(t.Text)
					} else {
						pill.TextColor(t.TextMuted)
					}
					if pill.Children(func() {
						lbl := native.Text(c, workspace.Name).FontSize(13.5).SingleLine()
						if active {
							lbl.FontWeight(600)
						}
					}).Clicked() {
						w.commitNativeEdits()
						wb.activeWorkspaceID = workspace.ID
						wb.notice = ""
						w.loadWorkbenchAsync()
					}
				}
				addWs := native.ButtonBase(c).Size(26, 26).Radius(kit.PillRadius).
					Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
					Label(m.WorkbenchNewWorkspace).Tooltip(m.WorkbenchNewWorkspace)
				if addWs.Hovered() {
					addWs.Background(t.SurfaceHover).TextColor(t.Text)
				}
				if addWs.Children(func() {
					native.Icon(c, icons.Add).Size(14, 14)
				}).Clicked() {
					wb.wsModal = workbenchWorkspaceModalState{open: true}
				}
			})
		} else {
			kit.Title(c, title)
		}
		if badge != "" {
			kit.Badge(c, badge, kit.ToneNeutral)
		}
		native.Spacer(c)
		native.Toolbar(c, func() {
			t := c.Theme()
			if w.callbacks.OnRunSilently != nil {
				silentBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
					Justify(native.Center).AlignItems(native.Center).TextColor(t.Text).
					Label(m.RunSilently).Tooltip(m.RunSilentlyHint)
				if silentBtn.Pressed() {
					silentBtn.Background(t.SurfacePressed)
				} else if silentBtn.Hovered() {
					silentBtn.Background(t.SurfaceHover)
				}
				if silentBtn.Children(func() {
					native.Icon(c, icons.Minimize).Size(19, 19)
				}).Clicked() {
					w.commitNativeEdits()
					w.callbacks.OnRunSilently()
				}
			}

			themeIcon := icons.Moon
			if t.Dark {
				themeIcon = icons.Sun
			}
			themeBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.Text).
				Label(m.ThemeToggleLabel).Tooltip(m.ThemeToggleHint)
			if themeBtn.Pressed() {
				themeBtn.Background(t.SurfacePressed)
			} else if themeBtn.Hovered() {
				themeBtn.Background(t.SurfaceHover)
			}
			if themeBtn.Children(func() {
				native.Icon(c, themeIcon).Size(20, 20)
			}).Clicked() {
				if t.Dark {
					w.settings.Theme = "light"
				} else {
					w.settings.Theme = "dark"
				}
				w.save()
			}

			button := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.Text).
				Label(m.LanguageLabel).Tooltip(m.SwitchLanguageHint)
			if button.Pressed() {
				button.Background(t.SurfacePressed)
			} else if button.Hovered() {
				button.Background(t.SurfaceHover)
			}
			if button.Children(func() {
				native.Icon(c, icons.Translate).Size(20, 20)
			}).Clicked() {
				w.nativeSwitchLanguage()
			}
		}).Padding(0).Gap(6).Justify(native.End)
	})
}

func (w *MainWindow) nativeSidebar(c *native.Context, m i18n.Messages) {
	p, t := kit.Colors(c), c.Theme()
	collapsed := w.desktop.sidebarCollapsed
	var width float32 = 216
	if collapsed {
		width = 64
	}
	w.ensureWorkbenchInitialized()

	native.Column(c).Width(width).FillHeight().Shrink(0).
		Background(p.Sidebar).Children(func() {
		// Top row: collapse/expand toggle
		topAlign := native.Start
		if collapsed {
			topAlign = native.Center
		}
		native.Row(c).FillWidth().Padding(10, 10, 6, 10).Justify(topAlign).AlignItems(native.Center).Children(func() {
			toggle := native.ButtonBase(c).Size(36, 36).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.Text).
				Label(m.SidebarToggleLabel).Tooltip(m.SidebarToggleHint)
			if toggle.Pressed() {
				toggle.Background(t.SurfacePressed)
			} else if toggle.Hovered() {
				toggle.Background(t.SurfaceHover)
			}
			if toggle.Children(func() {
				native.Icon(c, icons.Sidebar).Size(20, 20)
			}).Clicked() {
				w.desktop.sidebarCollapsed = !w.desktop.sidebarCollapsed
			}
		})

		// Primary navigation list
		native.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			navPadX := float32(10)
			if collapsed {
				navPadX = 8
			}
			native.Column(c).FillWidth().Padding(4, navPadX, 8, navPadX).Gap(4).Children(func() {
				renderNavItem := func(tab int, label string, icon *native.SVG, trailing func()) {
					active := w.desktop.pageTab == tab
					if collapsed {
						item := native.ButtonBase(c).Size(44, 40).Radius(10).
							AlignItems(native.Center).Justify(native.Center).
							Label(label).Tooltip(label)
						if active {
							item.Background(p.Selected).TextColor(t.Text)
						} else if item.Pressed() {
							item.Background(t.SurfacePressed).TextColor(t.Text)
						} else if item.Hovered() {
							item.Background(t.SurfaceHover).TextColor(t.Text)
						} else {
							item.TextColor(t.TextMuted)
						}
						if item.Children(func() {
							if active {
								native.Box(c).Absolute().Left(0).Top(11).Width(3).Height(18).Radius(2).Background(t.Success)
							}
							native.Icon(c, icon).Size(20, 20)
						}).Clicked() {
							w.commitNativeEdits()
							w.desktop.pageTab = tab
						}
						return
					}

					row := native.Row(c).FillWidth().MinHeight(38).Radius(10).AlignItems(native.Center)
					if active {
						row.Background(p.Selected)
					} else if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.Children(func() {
						if active {
							native.Box(c).Width(3).Height(18).Radius(2).Background(t.Success).Shrink(0)
						}
						btn := native.ButtonBase(c).Grow(1).Shrink(1).MinWidth(0).MinHeight(38).
							Padding(0, 8, 0, 10).Gap(10).Radius(10).
							Justify(native.Start).AlignItems(native.Center).Label(label)
						if active {
							btn.TextColor(t.Text)
						} else {
							btn.TextColor(t.TextMuted)
						}
						if btn.Children(func() {
							native.Icon(c, icon).Size(18, 18).Shrink(0)
							text := native.Text(c, label).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							if active {
								text.FontWeight(600).TextColor(t.Text)
							}
						}).Clicked() {
							w.commitNativeEdits()
							w.desktop.pageTab = tab
						}
						if trailing != nil {
							trailing()
						}
					})
				}

				// Workbench (1st item) with expandable workspace submenu
				renderNavItem(pageWorkbench, m.WorkbenchTab, icons.Rocket, func() {
					chevIcon := icons.AltArrowRight
					if w.desktop.sidebarWorkspacesOpen {
						chevIcon = icons.AltArrowDown
					}
					chev := native.ButtonBase(c).Size(26, 26).Radius(kit.ItemRadius).
						Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
						Label(m.WorkbenchWorkspaces).Tooltip(m.WorkbenchWorkspaces)
					if chev.Hovered() {
						chev.Background(t.SurfaceHover).TextColor(t.Text)
					}
					if chev.Children(func() {
						native.Icon(c, chevIcon).Size(14, 14)
					}).Clicked() {
						w.desktop.sidebarWorkspacesOpen = !w.desktop.sidebarWorkspacesOpen
					}
					native.Box(c).Width(4).Shrink(0)
				})

				if !collapsed && w.desktop.sidebarWorkspacesOpen {
					wb := &w.desktop.workbench
					native.Column(c).FillWidth().Padding(2, 4, 4, 24).Gap(2).Children(func() {
						for _, ws := range wb.workspaces {
							workspace := ws
							wsActive := w.desktop.pageTab == pageWorkbench && workspace.ID == wb.activeWorkspaceID
							subRow := native.Row(c).Key("sb-ws-"+workspace.ID).FillWidth().MinHeight(30).
								Padding(0, 4).Radius(kit.ItemRadius).Gap(2).AlignItems(native.Center)
							subHovered := subRow.Hovered() || subRow.FocusWithin()
							if wsActive {
								subRow.Background(p.Selected)
							} else if subHovered {
								subRow.Background(t.SurfaceHover)
							}
							subRow.Children(func() {
								wsBtn := native.ButtonBase(c).Grow(1).Shrink(1).MinWidth(0).MinHeight(30).
									Padding(0, 6).Radius(kit.ItemRadius).Justify(native.Start).AlignItems(native.Center).
									Label(workspace.Name)
								if wsBtn.Children(func() {
									lbl := native.Text(c, workspace.Name).FontSize(kit.CaptionSize(c)).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
									if wsActive {
										lbl.FontWeight(600).TextColor(t.Text)
									} else {
										lbl.TextColor(t.TextMuted)
									}
								}).Clicked() {
									w.commitNativeEdits()
									wb.activeWorkspaceID = workspace.ID
									wb.notice = ""
									w.desktop.pageTab = pageWorkbench
									w.loadWorkbenchAsync()
								}
								if subHovered || wsActive {
									renameBtn := native.ButtonBase(c).Size(22, 22).Radius(kit.ItemRadius).
										Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
										Label(m.WorkbenchRenameWorkspace).Tooltip(m.WorkbenchRenameWorkspace)
									if renameBtn.Hovered() {
										renameBtn.Background(t.SurfacePressed).TextColor(t.Text)
									}
									if renameBtn.Children(func() {
										native.Icon(c, icons.Pen).Size(12, 12)
									}).Clicked() {
										wb.wsModal = workbenchWorkspaceModalState{open: true, rename: true, id: workspace.ID, name: workspace.Name}
									}
									if len(wb.workspaces) > 1 {
										delBtn := native.ButtonBase(c).Size(22, 22).Radius(kit.ItemRadius).
											Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
											Label(m.WorkbenchDeleteWorkspace).Tooltip(m.WorkbenchDeleteWorkspace)
										if delBtn.Hovered() {
											delBtn.Background(p.DangerSoft).TextColor(t.Danger)
										}
										if delBtn.Children(func() {
											native.Icon(c, icons.TrashBin).Size(12, 12)
										}).Clicked() {
											w.deleteWorkbenchWorkspace(workspace.ID)
										}
									}
								}
							})
						}
						addWsBtn := native.ButtonBase(c).FillWidth().MinHeight(28).Padding(0, 8).Gap(6).
							Radius(kit.ItemRadius).Justify(native.Start).AlignItems(native.Center).
							TextColor(t.TextMuted).Label(m.WorkbenchNewWorkspace).Tooltip(m.WorkbenchNewWorkspace)
						if addWsBtn.Hovered() {
							addWsBtn.Background(t.SurfaceHover).TextColor(t.Text)
						}
						if addWsBtn.Children(func() {
							native.Icon(c, icons.Add).Size(12, 12)
							native.Text(c, m.WorkbenchNewWorkspace).FontSize(kit.CaptionSize(c)).SingleLine()
						}).Clicked() {
							wb.wsModal = workbenchWorkspaceModalState{open: true}
						}
					})
				}

				renderNavItem(pageCatalog, m.CatalogTab, icons.WindowFrame, nil)
				renderNavItem(pageNirSoft, m.NirSoftTab, icons.Stopwatch, nil)
			})
		})

		// Sidebar footer: device model + CPU + Update & Settings icon buttons
		native.Box(c).FillWidth().Height(1).Background(p.Hairline)
		updateIcon := icons.Refresh
		updateLabel := m.CheckUpdate
		if w.checkingUpdate {
			updateIcon = icons.Loader
			updateLabel = m.CheckUpdateBusy
		}
		renderUpdateBtn := func() {
			upd := native.ButtonBase(c).Size(30, 30).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
				Label(updateLabel).Tooltip(updateLabel)
			if w.checkingUpdate {
				upd.Disabled(true)
			} else if upd.Pressed() {
				upd.Background(t.SurfacePressed).TextColor(t.Text)
			} else if upd.Hovered() {
				upd.Background(t.SurfaceHover).TextColor(t.Text)
			}
			if upd.Children(func() {
				if w.checkingUpdate {
					kit.Loader(c)
				} else {
					native.Icon(c, updateIcon).Size(16, 16)
				}
			}).Clicked() && w.callbacks.OnCheckUpdate != nil {
				w.checkingUpdate = true
				w.callbacks.OnCheckUpdate()
			}
		}
		renderSettingsBtn := func() {
			active := w.desktop.pageTab == pageSettings
			setBtn := native.ButtonBase(c).Size(30, 30).Radius(kit.ItemRadius).
				Justify(native.Center).AlignItems(native.Center).
				Label(m.SettingsTab).Tooltip(m.SettingsTab)
			if active {
				setBtn.Background(p.Selected).TextColor(t.Text)
			} else if setBtn.Pressed() {
				setBtn.Background(t.SurfacePressed).TextColor(t.Text)
			} else if setBtn.Hovered() {
				setBtn.Background(t.SurfaceHover).TextColor(t.Text)
			} else {
				setBtn.TextColor(t.TextMuted)
			}
			if setBtn.Children(func() {
				native.Icon(c, icons.Settings).Size(16, 16)
			}).Clicked() {
				w.commitNativeEdits()
				w.desktop.pageTab = pageSettings
			}
		}

		if collapsed {
			native.Column(c).FillWidth().Padding(10, 8).Gap(6).AlignItems(native.Center).Children(func() {
				renderUpdateBtn()
				renderSettingsBtn()
			})
		} else {
			native.Row(c).FillWidth().Padding(10, 10).Gap(6).AlignItems(native.Center).Children(func() {
				native.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					native.Text(c, w.desktop.deviceModel).FontSize(12.5).FontWeight(600).
						SingleLine().Ellipsis("…").Tooltip(w.desktop.deviceModel)
					if w.desktop.deviceCPU != "" {
						native.Text(c, w.desktop.deviceCPU).FontSize(11).TextColor(t.TextMuted).
							SingleLine().Ellipsis("…").Tooltip(w.desktop.deviceCPU)
					}
				})
				native.Row(c).Shrink(0).Gap(2).AlignItems(native.Center).Children(func() {
					renderUpdateBtn()
					renderSettingsBtn()
				})
			})
		}
	})
}

// Drop toolkit layout caches when the desktop closes, preserving position.
func (w *MainWindow) resetNativeList(first int) {
	w.desktop.list = native.ListState{
		Selected: &w.desktop.selected,
		Key:      func(i int) any { return w.settings.ManagedApps[i].ID },
		Label: func(i int) string {
			return i18n.For(w.settings.Language).ProgramsTab + ": " + w.settings.ManagedApps[i].Name
		},
		Reorder: func(rows []int, before int) {
			// Mygo reports an insertion boundary; the order selector uses the
			// final index. This single-selection table always moves one row.
			if len(rows) != 1 {
				return
			}
			to := before
			if rows[0] < to {
				to--
			}
			w.nativeSetOrder(rows[0], to)
		},
	}
	w.desktop.list.ScrollTo(first, native.Start)
}

// Dispatch the active page inside the right pane; only the page's inner panes scroll.
func (w *MainWindow) nativePageContent(c *native.Context, m i18n.Messages) ([]string, []string) {
	var dropped, replacement []string
	native.Column(c).Grow(1).MinHeight(0).Padding(0, 20, 12, 20).Gap(12).Children(func() {
		switch w.desktop.pageTab {
		case pageWorkbench:
			w.nativeWorkbench(c, m)
			return
		case pageCatalog:
			w.nativeCatalog(c, m)
			return
		case pagePrograms:
			dropped, replacement = w.nativeProgramsContent(c, m)
			return
		case pageNirSoft:
			w.nativeNirSoft(c, m)
			return
		case pageSettings:
			w.nativeSettings(c, m)
			return
		default:
			w.nativeWorkbench(c, m)
			return
		}
	})
	return dropped, replacement
}

func (w *MainWindow) nativeProgramsContent(c *native.Context, m i18n.Messages) ([]string, []string) {
	var dropped, replacement []string
	native.Row(c).GapX(16).GapY(8).Wrap().AlignItems(native.Center).Children(func() {
		if nativePrimaryAction(c, m.AddProgram, icons.Add).Tooltip(m.ManagedListHint).Clicked() {
			w.nativeChooseProgram(false)
		}
		if nativeAction(c, m.AddInstalledApps, icons.WindowFrame).Clicked() {
			w.commitNativeEdits()
			w.desktop.pageTab = pageCatalog
		}
		if !w.settings.RunAtLogon {
			p, t := kit.Colors(c), c.Theme()
			native.Row(c).Grow(1).Padding(6, 12).Gap(12).Radius(kit.ControlRadius).
				Background(p.WarningSoft).AlignItems(native.Center).Children(func() {
				kit.Help(c, m.LogonOffNotice).TextColor(t.Warning).Grow(1).Shrink(1).MinWidth(0)
				if kit.Button(c, m.LogonOffEnable, nil, false).Label(m.LogonOffEnable).Shrink(0).Clicked() {
					w.settings.RunAtLogon = true
					w.save()
				}
			})
		}
	})
	area := native.Column(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(kit.Colors(c).Hairline)
	area.Children(func() {
		width, _ := c.Size()
		if width < 908 {
			native.Column(c).FillWidth().Height(180).Shrink(0).Children(func() { dropped = w.nativeProgramTable(c, m) })
			native.Column(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(kit.Colors(c).Hairline).Children(func() { replacement = w.nativeEditor(c, m) })
		} else {
			// Keep WinOne's 40/60 default and proportional splitter limits;
			// settings wrap and scroll when the inspector is narrowed.
			kit.Split(c, &w.desktop.split, kit.SplitOptions{Label: m.ResizePanels, MinFirst: 34, MinSecond: 30}, func() { dropped = w.nativeProgramTable(c, m) }, func() { replacement = w.nativeEditor(c, m) }).Grow(1).MinHeight(0)
		}
	})
	return dropped, replacement
}

func (w *MainWindow) nativeSelected() (*config.ManagedAppEntry, bool) {
	i := w.desktop.selected
	if i < 0 || i >= len(w.settings.ManagedApps) {
		return nil, false
	}
	return &w.settings.ManagedApps[i], true
}

type numberEditor struct {
	text  string
	dirty bool
}

// Use the shared 120-DIP text field and arrow-key stepping. Only valid whole
// numbers commit on Enter, blur or close; an invalid entry stays visible.
func (w *MainWindow) nativeNumber(c *native.Context, value *int, low, high int, label string, handles ...*native.Handle) native.Element {
	box := native.Column(c).Width(120).Shrink(0).Gap(4)
	state := native.Local(box, "number", func() numberEditor { return numberEditor{text: strconv.Itoa(*value)} })
	parse := func() (int, bool) {
		n, err := strconv.Atoi(strings.TrimSpace(state.text))
		return n, err == nil && n >= low && n <= high
	}
	commit := func() {
		if !state.dirty {
			return
		}
		if n, ok := parse(); ok {
			state.dirty = false
			if n != *value {
				*value = n
				w.save()
			}
		}
	}
	w.desktop.frameNumberCommits = append(w.desktop.frameNumberCommits, commit)
	box.Children(func() {
		input := kit.TextInput(c, &state.text).FillWidth().Label(label)
		if len(handles) > 0 {
			input.Bind(handles[0])
		}
		if input.Changed() {
			state.dirty = true
		}
		step := func(delta int) {
			n, ok := parse()
			if !ok {
				n = *value
			}
			state.text = strconv.Itoa(min(high, max(low, n+delta)))
			state.dirty = true
		}
		if input.Shortcut(0, native.KeyUp) {
			step(1)
		}
		if input.Shortcut(0, native.KeyDown) {
			step(-1)
		}
		if _, ok := parse(); !ok {
			input.Error(fmt.Sprintf("%d–%d", low, high))
		}
		if state.dirty {
			if input.Submitted() {
				commit()
			} else if !input.Focused() {
				w.desktop.frameBlurCommits = append(w.desktop.frameBlurCommits, commit)
			}
		}
		if !state.dirty && !input.Focused() {
			state.text = strconv.Itoa(*value)
		}
	})
	return box
}

func (w *MainWindow) commitNativeEdits() {
	for _, commit := range w.desktop.numberCommits {
		commit()
	}
	for _, commit := range w.desktop.frameNumberCommits {
		commit()
	}
	if w.desktop.argsDirty || w.desktop.workingDirectoryDirty {
		w.desktop.argsDirty = false
		w.desktop.workingDirectoryDirty = false
		w.save()
	}
}

func (w *MainWindow) nativeCollect(row int, on bool) bool {
	if row < 0 || row >= len(w.settings.ManagedApps) {
		return false
	}
	entry := &w.settings.ManagedApps[row]
	if on && shouldDefaultLaunchHidden(entry.ExePath) {
		return false
	}
	if w.callbacks.OnToggleTrayBox != nil {
		if err := w.callbacks.OnToggleTrayBox(entry.ID, on); err != nil {
			w.ShowError(i18n.For(w.settings.Language).TrayBoxFailedTitle, err.Error())
			return false
		}
		entry.CollectTrayIcon = on
	} else {
		entry.CollectTrayIcon = on
		w.save()
	}
	return true
}

// nativeRemove runs only after the confirmation menu has selected an ID and
// the table has finished building. Selection or reordering cannot retarget it.
func (w *MainWindow) nativeRemove(id string) {
	i := slices.IndexFunc(w.settings.ManagedApps, func(entry config.ManagedAppEntry) bool { return entry.ID == id })
	if i < 0 {
		return
	}
	entry := w.settings.ManagedApps[i]
	if entry.CollectTrayIcon && !w.nativeCollect(i, false) {
		return
	}
	w.commitNativeEdits()
	w.settings.ManagedApps = slices.Delete(w.settings.ManagedApps, i, i+1)
	switch {
	case w.desktop.selected == i:
		w.desktop.selected = -1
	case w.desktop.selected > i:
		w.desktop.selected--
	}
	w.desktop.orderOptions = nil
	// Two entries may use the same executable. Keep their shared icon until
	// the last one is removed.
	if !slices.ContainsFunc(w.settings.ManagedApps, func(other config.ManagedAppEntry) bool { return other.ExePath == entry.ExePath }) {
		delete(w.desktop.icons, entry.ExePath)
	}
	w.save()
}

func (w *MainWindow) nativeSwitchLanguage() {
	w.commitNativeEdits()
	if i18n.Resolve(w.settings.Language) == i18n.LangEnUS {
		w.settings.Language = string(i18n.LangZhCN)
	} else {
		w.settings.Language = string(i18n.LangEnUS)
	}
	if w.desktop.window != nil {
		w.desktop.window.SetTitle(i18n.For(w.settings.Language).WindowTitle)
	}
	w.save()
}

// The selected number denotes the final position in the saved start order.
func (w *MainWindow) nativeSetOrder(from, to int) {
	if from < 0 || from >= len(w.settings.ManagedApps) || to < 0 || to >= len(w.settings.ManagedApps) {
		return
	}
	if from == to {
		return
	}
	w.commitNativeEdits()
	entry := w.settings.ManagedApps[from]
	w.settings.ManagedApps = slices.Delete(w.settings.ManagedApps, from, from+1)
	w.settings.ManagedApps = slices.Insert(w.settings.ManagedApps, to, entry)
	w.desktop.selected = to
	w.desktop.list.ScrollIntoView(to)
	w.save()
}

func (w *MainWindow) nativeChooseProgram(replace bool) {
	m := i18n.For(w.settings.Language)
	opts := mygo.OpenDialogOptions{Parent: w.desktop.window, Title: m.SelectManagedExe, Multiple: !replace, Filters: []mygo.FileFilter{
		{Name: m.SelectManagedExe, Extensions: []string{"exe", "bat", "cmd", "ps1", "py", "pyw", "ahk"}}, {Name: "*.*", Extensions: []string{"*"}},
	}}
	if entry, ok := w.nativeSelected(); replace && ok {
		opts.Title = m.SelectReplacementExe
		opts.DefaultPath = entry.ExePath
	}
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		w.ShowError(m.WindowTitle, err.Error())
		return
	}
	if len(paths) > 0 {
		w.nativeAddPaths(paths, replace)
	}
}

// Dropping files records their paths, never moves or runs them. Directories
// and unsupported types are reported together without rejecting valid files.
func (w *MainWindow) nativeDropPaths(paths []string) {
	var accepted, rejected []string
	for _, path := range paths {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".exe", ".bat", ".cmd", ".ps1", ".py", ".pyw", ".ahk":
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				accepted = append(accepted, path)
				continue
			}
		}
		rejected = append(rejected, path)
	}
	w.nativeAddPaths(accepted, false)
	if len(rejected) > 0 {
		m := i18n.For(w.settings.Language)
		w.ShowError(m.AddProgram, fmt.Sprintf(m.ManagedDropRejected, strings.Join(rejected, "\r\n")))
	}
}

// A file dropped on the location icon replaces only the selected program.
func (w *MainWindow) nativeReplacePaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	path := paths[0]
	supported := false
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".bat", ".cmd", ".ps1", ".py", ".pyw", ".ahk":
		info, err := os.Stat(path)
		supported = err == nil && info.Mode().IsRegular()
	}
	if !supported {
		m := i18n.For(w.settings.Language)
		w.ShowError(m.BrowseProgram, fmt.Sprintf(m.ManagedDropRejected, path))
		return
	}
	w.nativeAddPaths(paths[:1], true)
}

func (w *MainWindow) nativeAddPaths(paths []string, replace bool) {
	if len(paths) == 0 {
		return
	}
	if !replace {
		applications := make([]shellapp.Application, 0, len(paths))
		for _, path := range paths {
			applications = append(applications, shellapp.Application{Name: stringutil.TrimExt(filepath.Base(path)), Path: path})
		}
		w.nativeAddApplications(applications)
		return
	}
	w.commitNativeEdits()
	entry, ok := w.nativeSelected()
	if !ok {
		return
	}
	if entry.CollectTrayIcon && !w.nativeCollect(w.desktop.selected, false) {
		return
	}
	entry.ExePath, entry.Name = paths[0], stringutil.TrimExt(filepath.Base(paths[0]))
	if shouldDefaultLaunchHidden(entry.ExePath) && startModeOf(*entry) != startNormal {
		startHidden.applyTo(entry)
	}
	w.save()
	if w.desktop.window != nil {
		w.loadNativeIcons()
	}
}

func (w *MainWindow) nativeAddApplications(applications []shellapp.Application) {
	if len(applications) == 0 {
		return
	}
	w.commitNativeEdits()
	if w.desktop.icons == nil {
		w.desktop.icons = make(map[string]*native.Bitmap)
	}
	base := time.Now().UnixNano()
	for index, app := range applications {
		if app.Icon != nil {
			w.desktop.icons[app.Path] = native.NewBitmap(app.Icon)
		}
		w.settings.ManagedApps = append(w.settings.ManagedApps, config.ManagedAppEntry{
			ID: strconv.FormatInt(base+int64(index), 10), Name: app.Name, ExePath: app.Path,
			Args: app.Args, WorkingDirectory: app.WorkingDirectory,
			Schedule: config.Schedule{AutoExitMinutes: config.DefaultAutoExitMinutes, FrequencyDays: 1, FrequencyRuns: 1},
		})
	}
	w.desktop.selected = len(w.settings.ManagedApps) - 1
	w.desktop.list.ScrollIntoView(w.desktop.selected)
	w.save()
	if w.desktop.window != nil {
		w.loadNativeIcons()
	}
}
