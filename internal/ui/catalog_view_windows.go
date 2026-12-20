//go:build windows

package ui

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	"arca/internal/config"
	"arca/internal/i18n"
	"arca/internal/model"
	"arca/internal/ui/kit"
	"arca/internal/ui/kit/icons"
	"arca/internal/uninstaller"
	"arca/internal/win32"
)

type catalogEditState struct {
	open              bool
	appID             string
	rawName           string
	customName        string
	customDescription string
	categoryID        string
	customArgs        string
	customWorkingDir  string
	isFavorite        bool
	isHidden          bool
}

type catalogDirsState struct {
	open    bool
	sources []model.ScanSource
}

type catalogLeftoversState struct {
	open     bool
	cleaning bool
	app      model.MergedApp
	items    []uninstaller.LeftoverItem
}

type catalogRemoveState struct {
	open     bool
	busy     bool
	portable bool
	app      model.MergedApp
}

type catalogState struct {
	initialized    bool
	loading        bool
	scanning         bool
	checkingUpgrades bool
	upgradingID      string
	uninstalling     bool
	upgrades         map[string]win32.WingetUpgrade
	upgradeNotice    string
	query          string
	sourceFilter   string
	categoryFilter string
	onlyFavorites  bool
	onlyRunning    bool
	onlyManaged    bool
	showHidden     bool
	sortBy         string
	apps           []model.MergedApp
	categories     []model.Category
	selected       int
	detailOpen     bool
	detailTab      int
	detailFor      string
	nameColWidth   float32
	verColWidth    float32
	pubColWidth    float32
	sizeColWidth   float32
	dateColWidth   float32
	tableArea      native.Handle
	list           native.ListState
	split          kit.SplitState
	statusError    string
	edit           catalogEditState
	dirs           catalogDirsState
	leftovers      catalogLeftoversState
	remove         catalogRemoveState
	iconBitmaps    map[string]*native.Bitmap
	iconPending    map[string]bool
	iconFailed     map[string]bool
	iconCancel     context.CancelFunc
	iconCtx        context.Context
}

func (w *MainWindow) ensureCatalogInitialized() {
	cat := &w.desktop.catalog
	if cat.initialized {
		return
	}
	cat.initialized = true
	cat.selected = -1
	cat.detailOpen = true
	if cat.nameColWidth == 0 {
		cat.nameColWidth = 220
	}
	if cat.verColWidth == 0 {
		cat.verColWidth = 92
	}
	if cat.pubColWidth == 0 {
		cat.pubColWidth = 140
	}
	if cat.sizeColWidth == 0 {
		cat.sizeColWidth = 78
	}
	if cat.dateColWidth == 0 {
		cat.dateColWidth = 88
	}
	if cat.sourceFilter == "" {
		cat.sourceFilter = "all"
	}
	if cat.categoryFilter == "" {
		cat.categoryFilter = "all"
	}
	if cat.sortBy == "" {
		cat.sortBy = string(model.SortByName)
	}
	if cat.split.Percent == 0 {
		cat.split.Percent = 42
	}
	w.resetCatalogList(0)
	if w.callbacks.Catalog != nil {
		w.loadCatalogAsync(true)
	}
}

func (w *MainWindow) resetCatalogList(first int) {
	cat := &w.desktop.catalog
	cat.list = native.ListState{
		Selected: &cat.selected,
		Key:      func(i int) any { return w.desktop.catalog.apps[i].AppID },
		Label: func(i int) string {
			return w.desktop.catalog.apps[i].DisplayName
		},
	}
	cat.list.ScrollTo(first, native.Start)
}

func (w *MainWindow) loadCatalogAsync(autoScanIfEmpty bool) {
	svc := w.callbacks.Catalog
	if svc == nil {
		return
	}
	cat := &w.desktop.catalog
	cat.loading = true
	cat.statusError = ""
	filter := model.AppFilter{
		SourceType:    cat.sourceFilter,
		CategoryID:    cat.categoryFilter,
		OnlyFavorites: cat.onlyFavorites,
		IncludeHidden: cat.showHidden,
		SearchQuery:   cat.query,
		SortBy:        model.AppSort(cat.sortBy),
	}
	onlyRunning := cat.onlyRunning
	onlyManaged := cat.onlyManaged
	var managedPaths map[string]bool
	if onlyManaged {
		managedPaths = make(map[string]bool, len(w.settings.ManagedApps))
		for _, entry := range w.settings.ManagedApps {
			if p := strings.ToLower(strings.TrimSpace(entry.ExePath)); p != "" {
				managedPaths[p] = true
			}
		}
	}
	runtimeSvc := w.callbacks.Runtime
	go func() {
		ctx := context.Background()
		if runtimeSvc != nil {
			runtimeSvc.Refresh()
		}
		cats, catErr := svc.ListCategories(ctx)
		apps, err := svc.ListApps(ctx, filter)
		if err == nil && autoScanIfEmpty && len(apps) == 0 && filter.SourceType == "all" && strings.TrimSpace(filter.SearchQuery) == "" {
			if _, scanErr := svc.ScanAll(ctx); scanErr != nil {
				log.Printf("initial catalog scan failed: %v", scanErr)
			} else {
				apps, err = svc.ListApps(ctx, filter)
			}
		}
		if err == nil && onlyRunning && runtimeSvc != nil {
			var filtered []model.MergedApp
			for _, app := range apps {
				if _, ok := runtimeSvc.MatchApp(app.ExePath); ok {
					filtered = append(filtered, app)
				}
			}
			apps = filtered
		}
		if err == nil && onlyManaged {
			var filtered []model.MergedApp
			for _, app := range apps {
				if managedPaths[strings.ToLower(strings.TrimSpace(app.ExePath))] {
					filtered = append(filtered, app)
				}
			}
			apps = filtered
		}
		w.Synchronize(func() {
			state := &w.desktop.catalog
			state.loading = false
			if err != nil {
				state.statusError = err.Error()
				return
			}
			if catErr == nil && len(cats) > 0 {
				state.categories = cats
			}
			prevID := ""
			if state.selected >= 0 && state.selected < len(state.apps) {
				prevID = state.apps[state.selected].AppID
			}
			state.apps = apps
			state.selected = -1
			if prevID != "" {
				for i, item := range apps {
					if item.AppID == prevID {
						state.selected = i
						break
					}
				}
			}
			if state.selected < 0 && len(apps) > 0 {
				state.selected = 0
			}
			w.resetCatalogList(0)
		})
	}()
}

func (w *MainWindow) scanCatalogAsync() {
	svc := w.callbacks.Catalog
	if svc == nil || w.desktop.catalog.scanning {
		return
	}
	w.desktop.catalog.scanning = true
	w.desktop.catalog.statusError = ""
	go func() {
		_, err := svc.ScanAll(context.Background())
		w.Synchronize(func() {
			w.desktop.catalog.scanning = false
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
				return
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) nativeCatalog(c *native.Context, m i18n.Messages) {
	w.ensureCatalogInitialized()
	cat := &w.desktop.catalog
	if w.callbacks.Catalog == nil {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Help(c, m.CatalogUnavailable).TextAlign(native.Center)
		})
		return
	}

	p, t := kit.Colors(c), c.Theme()
	// 3-group top toolbar: Left text source filter + icon category/sort | Center search | Right 2-group icon actions.
	native.Row(c).FillWidth().Gap(10).AlignItems(native.Center).Wrap().Children(func() {
		// Left group: concise text source segmented + icon category/sort selects
		native.Row(c).Gap(6).Shrink(0).AlignItems(native.Center).Children(func() {
			if catalogTextSegmented(c, &cat.sourceFilter, []kit.SelectOption{
				{Value: "all", Label: m.CatalogSourceAll},
				{Value: "registry", Label: m.CatalogSourceRegistry},
				{Value: "portable", Label: m.CatalogSourcePortable},
				{Value: "uwp", Label: m.CatalogSourceUWP},
			}, m.CatalogTab) {
				w.loadCatalogAsync(false)
			}
			catOptions := []kit.SelectOption{{Value: "all", Label: m.CatalogCategoryAll}}
			for _, item := range cat.categories {
				catOptions = append(catOptions, kit.SelectOption{Value: item.ID, Label: item.Name})
			}
			if catalogIconSelect(c, &cat.categoryFilter, catOptions, icons.Grid, m.CatalogCategoryAll, cat.categoryFilter != "all") {
				w.loadCatalogAsync(false)
			}
			if catalogIconSelect(c, &cat.sortBy, []kit.SelectOption{
				{Value: string(model.SortByName), Label: m.CatalogSortName},
				{Value: string(model.SortByMostUsed), Label: m.CatalogSortMostUsed},
				{Value: string(model.SortByRecent), Label: m.CatalogSortRecent},
				{Value: string(model.SortBySize), Label: m.CatalogSortSize},
			}, icons.Sort, m.CatalogSortName, cat.sortBy != string(model.SortByName)) {
				w.loadCatalogAsync(false)
			}
		})

		// Center group: pill search input
		native.Box(c).Basis(180).Grow(1).MinWidth(120).Children(func() {
			if kit.TextInput(c, &cat.query).FillWidth().Radius(kit.PillRadius).
				Placeholder(m.CatalogSearchPlaceholder).Label(m.CatalogSearchPlaceholder).Changed() {
				w.loadCatalogAsync(false)
			}
		})

		// Right group: 2 sub-groups separated by a short vertical divider (Filters | Actions)
		native.Row(c).Gap(4).Shrink(0).AlignItems(native.Center).Children(func() {
			// Sub-group 1: view filters
			native.Row(c).Gap(2).Shrink(0).AlignItems(native.Center).Children(func() {
				if catalogToolbarIconToggle(c, icons.Star, m.CatalogOnlyFavorites, cat.onlyFavorites, t.Warning).Clicked() {
					cat.onlyFavorites = !cat.onlyFavorites
					w.loadCatalogAsync(false)
				}
				if w.callbacks.Runtime != nil {
					if catalogToolbarIconToggle(c, icons.Play, m.CatalogOnlyRunning, cat.onlyRunning, t.Success).Clicked() {
						cat.onlyRunning = !cat.onlyRunning
						w.loadCatalogAsync(false)
					}
				}
				if catalogToolbarIconToggle(c, icons.Stopwatch, m.ProgramsTab, cat.onlyManaged, t.Accent).Clicked() {
					cat.onlyManaged = !cat.onlyManaged
					w.loadCatalogAsync(false)
				}
				if catalogToolbarIconToggle(c, icons.Eye, m.CatalogShowHidden, cat.showHidden, t.Text).Clicked() {
					cat.showHidden = !cat.showHidden
					w.loadCatalogAsync(false)
				}
			})

			native.Box(c).Width(1).Height(16).Background(p.Hairline).Margin(0, 4).Shrink(0)

			// Sub-group 2: actions & panel toggle
			native.Row(c).Gap(2).Shrink(0).AlignItems(native.Center).Children(func() {
				if kit.IconButton(c, icons.FolderOpen, m.CatalogManageDirs).Clicked() {
					w.openCatalogDirsModal()
				}
				if kit.IconButton(c, icons.Add, m.AddProgram).Clicked() {
					w.nativeChooseProgram(false)
				}
				scanBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
					Justify(native.Center).AlignItems(native.Center).TextColor(t.Text).
					Label(m.CatalogScanAction).Tooltip(m.CatalogScanAction)
				if cat.scanning {
					scanBtn.Disabled(true)
				} else if scanBtn.Pressed() {
					scanBtn.Background(t.SurfacePressed)
				} else if scanBtn.Hovered() {
					scanBtn.Background(t.SurfaceHover)
				}
				if scanBtn.Children(func() {
					if cat.scanning {
						kit.Loader(c)
					} else {
						native.Icon(c, icons.Refresh).Size(16, 16)
					}
				}).Clicked() {
					w.scanCatalogAsync()
				}
				upgBtn := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
					Justify(native.Center).AlignItems(native.Center).TextColor(t.Text).
					Label(m.CatalogCheckUpgrades).Tooltip(m.CatalogCheckUpgrades)
				if cat.checkingUpgrades {
					upgBtn.Disabled(true)
				} else if upgBtn.Pressed() {
					upgBtn.Background(t.SurfacePressed)
				} else if upgBtn.Hovered() {
					upgBtn.Background(t.SurfaceHover)
				}
				if upgBtn.Children(func() {
					if cat.checkingUpgrades {
						kit.Loader(c)
					} else {
						native.Icon(c, icons.Upgrade).Size(16, 16)
					}
				}).Clicked() {
					w.checkCatalogUpgradesAsync()
				}
				if catalogToolbarIconToggle(c, icons.PanelRight, m.CatalogDetailToggle, cat.detailOpen, t.Text).Clicked() {
					cat.detailOpen = !cat.detailOpen
				}
			})
		})
	})

	if cat.statusError != "" {
		native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.DangerSoft).Children(func() {
			kit.Help(c, cat.statusError).TextColor(t.Danger)
		})
	} else if cat.upgradeNotice != "" {
		native.Row(c).FillWidth().Padding(8, 12).Radius(kit.ControlRadius).Background(p.SuccessSoft).Children(func() {
			kit.Help(c, cat.upgradeNotice).TextColor(t.Success)
		})
	}

	showDetail := cat.detailOpen && cat.selected >= 0 && cat.selected < len(cat.apps)
	native.Row(c).Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline).Children(func() {
		native.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			w.nativeCatalogList(c, m, showDetail)
		})
		if showDetail {
			native.Column(c).Width(296).Shrink(0).FillHeight().BorderWidth(0, 0, 0, 1).BorderColor(p.Hairline).Children(func() {
				w.nativeCatalogDetail(c, m)
			})
		}
	})
}

func catalogTextSegmented(c *native.Context, selected *string, options []kit.SelectOption, label string) bool {
	t, p := c.Theme(), kit.Colors(c)
	index := 0
	for i, option := range options {
		if option.Value == *selected {
			index = i
		}
	}
	before := index
	seg := native.SegmentedBase(c, &index, len(options))
	seg.Track.Padding(3).Gap(2).Radius(kit.ControlRadius).Background(t.Surface).Label(label).
		Children(func() {
			for i, option := range options {
				item := seg.Segment(i).Height(26).Padding(0, 8).Radius(kit.ItemRadius).
					Justify(native.Center).AlignItems(native.Center).Label(option.Label).Tooltip(option.Label)
				if i == index {
					item.Background(p.Panel).TextColor(t.Text)
					if t.Dark {
						item.Background(t.SurfacePressed)
					}
				} else if item.Hovered() {
					item.Background(t.SurfaceHover).TextColor(t.Text)
				} else {
					item.TextColor(t.TextMuted)
				}
				item.Children(func() {
					lbl := native.Text(c, option.Label).FontSize(kit.CaptionSize(c)).SingleLine()
					if i == index {
						lbl.FontWeight(600)
					}
				})
			}
		})
	if index != before && index < len(options) {
		*selected = options[index].Value
		return true
	}
	return false
}

func catalogFallbackIcon(c *native.Context, name string, size float32) {
	type swatch struct{ bg, fg string }
	lightPalette := []swatch{
		{bg: "#e0ecff", fg: "#1d4ed8"},
		{bg: "#dcfce7", fg: "#15803d"},
		{bg: "#f3e8ff", fg: "#7e22ce"},
		{bg: "#ffedd5", fg: "#c2410c"},
		{bg: "#cffafe", fg: "#0e7490"},
		{bg: "#fce7f3", fg: "#be185d"},
	}
	darkPalette := []swatch{
		{bg: "#1e3a5f", fg: "#93c5fd"},
		{bg: "#14532d", fg: "#86efac"},
		{bg: "#3b1d5e", fg: "#d8b4fe"},
		{bg: "#5c2d16", fg: "#fdba74"},
		{bg: "#164e63", fg: "#67e8f9"},
		{bg: "#5b1d3a", fg: "#f9a8d4"},
	}
	trimmed := strings.TrimSpace(name)
	initial := "?"
	if trimmed != "" {
		r := []rune(trimmed)[0]
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		initial = string(r)
	}
	var sum int
	for i := 0; i < len(trimmed); i++ {
		sum += int(trimmed[i])
	}
	palette := lightPalette
	if c.Theme().Dark {
		palette = darkPalette
	}
	sw := palette[sum%len(palette)]
	fontSize := size * 0.48
	if fontSize < 10 {
		fontSize = 10
	}
	radius := kit.ItemRadius
	if size >= 36 {
		radius = kit.ControlRadius
	}
	native.Box(c).Size(size, size).Radius(radius).Background(native.Hex(sw.bg)).
		Justify(native.Center).AlignItems(native.Center).Shrink(0).Children(func() {
		native.Text(c, initial).FontSize(fontSize).FontWeight(600).TextColor(native.Hex(sw.fg)).SingleLine()
	})
}

func catalogIconSelect(c *native.Context, selected *string, options []kit.SelectOption, icon *native.SVG, label string, active bool) bool {
	t, p := c.Theme(), kit.Colors(c)
	before := *selected
	sel := native.SelectBase(c, selected)
	tip := label
	for _, option := range options {
		if option.Value == *selected {
			tip = label + ": " + option.Label
			break
		}
	}
	b := sel.Trigger.Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
		Justify(native.Center).AlignItems(native.Center).Label(label).Tooltip(tip)
	if active {
		b.Background(p.Selected).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	} else {
		b.TextColor(t.TextMuted)
	}
	b.Children(func() {
		native.Icon(c, icon).Size(16, 16)
	})
	sel.Popup(func(panel native.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).Radius(kit.ControlRadius).Background(p.Panel).Border(1, t.Border).
			Shadow(0, 8, 24, 0, native.RGBA(0, 0, 0, 0.16))
		for _, option := range options {
			item := sel.Item(option.Value).Padding(6, 10).Gap(8).Radius(kit.ItemRadius).AlignItems(native.Center)
			chosen := option.Value == *selected
			if item.Highlighted() {
				item.Background(t.SurfaceHover)
			}
			item.Children(func() {
				lbl := native.Text(c, option.Label).SingleLine().Grow(1).MinWidth(0)
				if chosen {
					lbl.FontWeight(500)
					native.Icon(c, icons.Check).Size(14, 14).Shrink(0)
				}
			})
		}
	})
	return *selected != before
}

func catalogColDivider(c *native.Context, width *float32, minW, maxW float32, label string) {
	p, t := kit.Colors(c), c.Theme()
	handle := native.Box(c).Size(9, 20).Shrink(0).Margin(0, -4, 0, -4).
		Cursor(native.CursorResizeEW).Focusable().Role(native.RoleSplitter).
		Label(label).Tooltip(label)
	line := p.Hairline
	if handle.Hovered() || handle.Pressed() {
		line = t.Border
	}
	handle.Draw(func(painter *native.Painter, r native.Rect) {
		painter.Fill(native.Rect{X: r.X + 4, Y: r.Y + 2, W: 1, H: r.H - 4}, line, 0)
	})
	if dx, _, ok := handle.Dragged(); ok && dx != 0 {
		*width = min(max(minW, *width+dx), maxW)
	}
	if handle.Shortcut(0, native.KeyLeft) {
		*width = max(minW, *width-12)
	}
	if handle.Shortcut(0, native.KeyRight) {
		*width = min(maxW, *width+12)
	}
}

func catalogToolbarIconToggle(c *native.Context, icon *native.SVG, label string, active bool, activeColor native.Color) native.Element {
	p, t := kit.Colors(c), c.Theme()
	b := native.ButtonBase(c).Size(kit.ControlHeight, kit.ControlHeight).Radius(kit.ItemRadius).
		Justify(native.Center).AlignItems(native.Center).Label(label).Tooltip(label)
	if active {
		b.Background(p.Selected).TextColor(activeColor)
	} else if b.Pressed() {
		b.Background(t.SurfacePressed).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	} else {
		b.TextColor(t.TextMuted)
	}
	b.Children(func() {
		native.Icon(c, icon).Size(16, 16)
	})
	return b
}

func formatInstallDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 8 && isAllDigits(s) {
		return s[0:4] + "-" + s[4:6] + "-" + s[6:8]
	}
	if s == "" {
		return "—"
	}
	return s
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func (w *MainWindow) nativeCatalogList(c *native.Context, m i18n.Messages, detailOpen bool) {
	cat := &w.desktop.catalog
	p, theme := kit.Colors(c), c.Theme()
	winW, _ := c.Size()
	compact := detailOpen && winW < 1180

	area := native.Column(c).Fill().MinHeight(0).Bind(&cat.tableArea)
	tableW := cat.tableArea.Bounds(c).W
	if cat.nameColWidth < 120 {
		cat.nameColWidth = 220
	}
	if cat.verColWidth < 56 {
		cat.verColWidth = 92
	}
	if cat.pubColWidth < 72 {
		cat.pubColWidth = 140
	}
	if cat.sizeColWidth < 56 {
		cat.sizeColWidth = 78
	}
	if cat.dateColWidth < 64 {
		cat.dateColWidth = 88
	}
	var maxNameW, maxVerW, maxPubW, maxSizeW, maxDateW float32 = 420, 220, 320, 140, 160
	if tableW > 0 {
		maxNameW = max(140, tableW-260)
		maxPubW = max(100, tableW-280)
	}
	cat.nameColWidth = min(cat.nameColWidth, maxNameW)
	cat.verColWidth = min(cat.verColWidth, maxVerW)
	cat.pubColWidth = min(cat.pubColWidth, maxPubW)
	cat.sizeColWidth = min(cat.sizeColWidth, maxSizeW)
	cat.dateColWidth = min(cat.dateColWidth, maxDateW)
	nameW := cat.nameColWidth
	verW := cat.verColWidth
	pubW := cat.pubColWidth
	sizeW := cat.sizeColWidth
	dateW := cat.dateColWidth

	area.Children(func() {
		if cat.loading && len(cat.apps) == 0 {
			native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
				kit.Loader(c)
			})
			return
		}
		if len(cat.apps) == 0 {
			native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
				kit.Help(c, m.CatalogEmpty).TextAlign(native.Center)
			})
			return
		}

		// Fixed sortable column header row with flexible Name column and aligned numeric columns.
		const quickActionW float32 = 28
		native.Row(c).FillWidth().Shrink(0).Padding(8, 10+programScrollbarGutter, 8, 10).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Hairline).AlignItems(native.Center).Children(func() {
			nameHeader := m.CatalogSortName
			if cat.sortBy == string(model.SortByName) {
				nameHeader += " ^"
			}
			nameBtn := native.ButtonBase(c).Grow(1).Shrink(1).MinWidth(160).Justify(native.Start).
				AlignItems(native.Center).Label(m.CatalogSortName)
			if nameBtn.Children(func() {
				kit.Caption(c, nameHeader).FontWeight(600).SingleLine()
			}).Clicked() {
				cat.sortBy = string(model.SortByName)
				w.loadCatalogAsync(false)
			}

			kit.Caption(c, m.CatalogVersion).Width(verW).Shrink(0).FontWeight(600).SingleLine()
			catalogColDivider(c, &cat.verColWidth, 56, maxVerW, m.ResizePanels)

			if !compact {
				kit.Caption(c, m.CatalogPublisher).Width(pubW).Shrink(0).FontWeight(600).SingleLine()
				catalogColDivider(c, &cat.pubColWidth, 72, maxPubW, m.ResizePanels)
			}

			sizeHeader := m.CatalogSize
			if cat.sortBy == string(model.SortBySize) {
				sizeHeader += " ^"
			}
			sizeBtn := native.ButtonBase(c).Width(sizeW).Shrink(0).Justify(native.End).
				AlignItems(native.Center).Label(m.CatalogSize)
			if sizeBtn.Children(func() {
				kit.Caption(c, sizeHeader).FontWeight(600).SingleLine().TextAlign(native.End)
			}).Clicked() {
				cat.sortBy = string(model.SortBySize)
				w.loadCatalogAsync(false)
			}

			if !compact {
				catalogColDivider(c, &cat.sizeColWidth, 56, maxSizeW, m.ResizePanels)
				kit.Caption(c, m.CatalogColDate).Width(dateW).Shrink(0).FontWeight(600).SingleLine()
				catalogColDivider(c, &cat.dateColWidth, 64, maxDateW, m.ResizePanels)
				kit.Caption(c, m.CatalogColSource).Width(48).Shrink(0).FontWeight(600).SingleLine().TextAlign(native.End)
			}
			native.Box(c).Width(quickActionW).Shrink(0)
		})

		_ = nameW
		prevSelected := cat.selected
		listTheme := *theme
		listTheme.Accent, listTheme.AccentText = p.Selected, theme.Text
		c.SetTheme(&listTheme)
		native.List(c, &cat.list, len(cat.apps), func(index int) {
			c.SetTheme(theme)
			defer c.SetTheme(&listTheme)
			app := cat.apps[index]
			row := native.Row(c).FillWidth().MinHeight(34).Padding(5, 10).Gap(10).AlignItems(native.Center)
			if index%2 == 1 && index != cat.selected {
				row.Background(theme.Surface.Mix(theme.Background, 0.55))
			}
			showQuickLaunch := (row.Hovered() || index == cat.selected) && w.callbacks.Launcher != nil && app.ExePath != ""
			row.Children(func() {
				native.Row(c).Grow(1).Shrink(1).MinWidth(160).Gap(8).AlignItems(native.Center).Children(func() {
					if bmp := w.catalogIcon(app.IconCacheFile); bmp != nil {
						native.Image(c, bmp).Size(20, 20).Shrink(0)
					} else {
						catalogFallbackIcon(c, app.DisplayName, 20)
					}
					name := native.Text(c, app.DisplayName).SingleLine().Ellipsis("…").Tooltip(app.DisplayName).Shrink(1).MinWidth(0)
					if app.IsHidden {
						name.TextColor(theme.TextMuted)
					}
					if w.callbacks.Runtime != nil {
						if _, running := w.callbacks.Runtime.MatchApp(app.ExePath); running {
							native.Box(c).Size(7, 7).Radius(kit.PillRadius).Background(theme.Success).Shrink(0)
						}
					}
					if app.IsFavorite {
						native.Icon(c, icons.Star).Size(12, 12).TextColor(theme.Warning).Shrink(0)
					}
				})
				ver := app.Version
				if ver == "" {
					ver = "—"
				}
				if up, hasUp := cat.upgrades[app.AppID]; hasUp && up.Available != "" {
					verLabel := ver + " → " + up.Available
					kit.Caption(c, verLabel).Width(verW).Shrink(0).SingleLine().Ellipsis("…").TextColor(theme.Success).Tooltip(verLabel)
				} else {
					kit.Caption(c, ver).Width(verW).Shrink(0).SingleLine().Ellipsis("…").Tooltip(ver)
				}
				if !compact {
					pub := app.Publisher
					if pub == "" {
						pub = "—"
					}
					kit.Caption(c, pub).Width(pubW).Shrink(0).SingleLine().Ellipsis("…").Tooltip(pub)
				}
				sizeText := "—"
				if app.EstimatedSizeKB > 0 {
					sizeText = formatSizeKB(app.EstimatedSizeKB)
				}
				kit.Caption(c, sizeText).Width(sizeW).Shrink(0).SingleLine().TextAlign(native.End)
				if !compact {
					kit.Caption(c, formatInstallDate(app.InstallDate)).Width(dateW).Shrink(0).SingleLine()
					srcLabel, _ := catalogSourceBadge(m, app.SourceType)
					kit.Caption(c, srcLabel).Width(48).Shrink(0).SingleLine().TextAlign(native.End)
				}
				native.Box(c).Width(quickActionW).Height(24).Shrink(0).Justify(native.Center).AlignItems(native.Center).Children(func() {
					if showQuickLaunch {
						playBtn := native.ButtonBase(c).Size(24, 24).Radius(kit.ItemRadius).
							Justify(native.Center).AlignItems(native.Center).
							TextColor(theme.TextMuted).Label(m.CatalogLaunch + " " + app.DisplayName).Tooltip(m.CatalogLaunch)
						if playBtn.Pressed() {
							playBtn.Background(theme.SurfacePressed).TextColor(theme.Text)
						} else if playBtn.Hovered() {
							playBtn.Background(theme.SurfaceHover).TextColor(theme.Text)
						}
						if playBtn.Children(func() {
							native.Icon(c, icons.Play).Size(13, 13)
						}).Clicked() {
							w.launchCatalogApp(app, false)
						}
					}
				})
			})
		}).Grow(1).MinHeight(0).Padding(0, programScrollbarGutter, 0, 0).Gap(1).Label(m.CatalogTab)
		c.SetTheme(theme)
		if cat.selected != prevSelected && cat.selected >= 0 {
			cat.detailOpen = true
		}
	})
}

func (w *MainWindow) nativeCatalogDetail(c *native.Context, m i18n.Messages) {
	cat := &w.desktop.catalog
	if cat.selected < 0 || cat.selected >= len(cat.apps) {
		native.Column(c).Fill().Justify(native.Center).AlignItems(native.Center).Padding(24).Children(func() {
			kit.Help(c, m.CatalogSelectHint).TextAlign(native.Center)
		})
		return
	}
	app := cat.apps[cat.selected]
	inManaged := w.isAppInManagedList(app.ExePath)
	var runningWin bool
	var rwInfo win32.RunningWindow
	if w.callbacks.Runtime != nil {
		rwInfo, runningWin = w.callbacks.Runtime.MatchApp(app.ExePath)
	}
	t := c.Theme()

	native.Scroll(c).Fill().Padding(14, 16).Children(func() {
		native.Column(c).FillWidth().Gap(12).Children(func() {
			// Drawer Header: Icon + Name + Publisher + Close (X)
			native.Row(c).FillWidth().Gap(10).AlignItems(native.Start).Children(func() {
				if bmp := w.catalogIcon(app.IconCacheFile); bmp != nil {
					native.Image(c, bmp).Size(40, 40).Shrink(0)
				} else {
					catalogFallbackIcon(c, app.DisplayName, 40)
				}
				native.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					native.Text(c, app.DisplayName).FontSize(15).FontWeight(600).SingleLine().Ellipsis("…").Tooltip(app.DisplayName)
					if app.Publisher != "" {
						kit.Caption(c, app.Publisher).SingleLine().Ellipsis("…").Tooltip(app.Publisher)
					}
				})
				if kit.IconButton(c, icons.Close, m.CatalogCancel).Clicked() {
					cat.detailOpen = false
				}
			})

			trimmedDesc := strings.TrimSpace(app.DisplayDescription)
			trimmedName := strings.TrimSpace(app.DisplayName)
			if trimmedDesc != "" && !strings.EqualFold(trimmedDesc, trimmedName) && !strings.HasPrefix(strings.ToLower(trimmedName), strings.ToLower(trimmedDesc)) {
				kit.Caption(c, trimmedDesc)
			}

			// Available winget upgrade CTA (when detected)
			up, hasUpgrade := cat.upgrades[app.AppID]
			if hasUpgrade && up.Available != "" {
				isUpgrading := cat.upgradingID == up.ID
				upLabel := fmt.Sprintf(m.CatalogUpgradeTo, up.Available)
				if isUpgrading {
					upLabel = m.CatalogUpgrading
				}
				if kit.PrimaryButton(c, upLabel, icons.Upgrade, isUpgrading).FillWidth().
					Disabled(cat.upgradingID != "").Clicked() {
					w.upgradeCatalogApp(app, up)
				}
			}

			// Primary Action Row: Launch (flex) + Run as Admin + Open Location
			canLaunch := w.callbacks.Launcher != nil && app.ExePath != ""
			locTarget := app.ExePath
			if locTarget == "" || app.SourceType == "uwp" {
				locTarget = app.InstallLocation
			}
			canOpenLoc := locTarget != "" && (w.callbacks.Launcher != nil || w.callbacks.OnOpenProgramLocation != nil)
			native.Row(c).FillWidth().Gap(8).AlignItems(native.Center).Children(func() {
				if hasUpgrade && up.Available != "" {
					if kit.Button(c, m.CatalogLaunch, icons.Play, false).Grow(1).Disabled(!canLaunch).Clicked() {
						w.launchCatalogApp(app, false)
					}
				} else {
					if kit.PrimaryButton(c, m.CatalogLaunch, icons.Play, false).Grow(1).Disabled(!canLaunch).Clicked() {
						w.launchCatalogApp(app, false)
					}
				}
				if kit.Button(c, "", icons.Shield, false).Size(kit.ControlHeight, kit.ControlHeight).Padding(0).
					Label(m.CatalogRunAsAdmin).Tooltip(m.CatalogRunAsAdmin).Disabled(!canLaunch || app.SourceType == "uwp").Clicked() {
					w.launchCatalogApp(app, true)
				}
				if kit.Button(c, "", icons.FolderOpen, false).Size(kit.ControlHeight, kit.ControlHeight).Padding(0).
					Label(m.CatalogOpenLocation).Tooltip(m.CatalogOpenLocation).Disabled(!canOpenLoc).Clicked() {
					w.openCatalogLocation(app, locTarget)
				}
			})

			// Secondary Row: Exit | Uninstall/Remove | Force Remove
			native.Row(c).FillWidth().Gap(6).AlignItems(native.Center).Children(func() {
				canExit := w.callbacks.Runtime != nil && runningWin
				if kit.Button(c, m.ExitApp, icons.Stop, false).Grow(1).Padding(0, 6).Gap(4).
					Tooltip(m.ExitApp).Disabled(!canExit).Clicked() {
					w.closeCatalogApp(app)
				}
				if w.callbacks.Uninstaller != nil {
					if app.SourceType == "portable" {
						if kit.QuietDangerButton(c, m.CatalogRemovePortable, icons.TrashBin, false).Grow(1).Padding(0, 6).Gap(4).Border(1, t.Border).Clicked() {
							w.openCatalogRemoveModal(app, true)
						}
					} else {
						canUninstall := (app.SourceType == "uwp" && app.UWPPackageFullName != "") || strings.TrimSpace(app.UninstallString) != "" || strings.TrimSpace(app.QuietUninstallString) != ""
						unLabel := m.CatalogUninstall
						if cat.uninstalling {
							unLabel = m.CatalogUninstalling
						}
						if kit.QuietDangerButton(c, unLabel, icons.TrashBin, cat.uninstalling).Grow(1).Padding(0, 6).Gap(4).Border(1, t.Border).Disabled(!canUninstall || cat.uninstalling).Clicked() {
							w.startCatalogUninstall(app)
						}
						if kit.QuietDangerButton(c, m.CatalogForceRemove, icons.TrashBin, cat.uninstalling).Grow(1).Padding(0, 6).Gap(4).Border(1, t.Border).Disabled(cat.uninstalling).Clicked() {
							w.openCatalogRemoveModal(app, false)
						}
					}
				}
			})

			// Converged single-row action strip: Favorite, Hide, Send to Workbench, running controls, and low-frequency menu.
			native.Row(c).FillWidth().Gap(2).AlignItems(native.Center).Children(func() {
				favTip := m.CatalogFavorite
				if app.IsFavorite {
					favTip = m.CatalogUnfavorite
				}
				if catalogDrawerIconBtn(c, icons.Star, favTip, app.IsFavorite, t.Warning, false).Clicked() {
					w.toggleCatalogFavorite(app)
				}
				hideTip := m.CatalogHide
				if app.IsHidden {
					hideTip = m.CatalogUnhide
				}
				if catalogDrawerIconBtn(c, icons.Eye, hideTip, app.IsHidden, t.Text, false).Clicked() {
					w.toggleCatalogHidden(app)
				}
				if w.callbacks.Workbench != nil && app.ExePath != "" {
					if catalogDrawerIconBtn(c, icons.Rocket, m.WorkbenchSendToWorkbench, false, t.Text, false).Clicked() {
						w.sendCatalogAppToWorkbench(app)
					}
				}
				if runningWin && w.callbacks.Runtime != nil {
					native.Box(c).Width(1).Height(16).Background(kit.Colors(c).Hairline).Margin(0, 2).Shrink(0)
					if catalogDrawerIconBtn(c, icons.Minimize, m.CatalogHideToTray, false, t.Success, false).Clicked() {
						w.hideRunningAppToTray(rwInfo)
					}
					topTip := m.CatalogToggleTopMost
					if rwInfo.AlwaysOnTop {
						topTip = m.CatalogUnpinTopMost
					}
					if catalogDrawerIconBtn(c, icons.Pin, topTip, rwInfo.AlwaysOnTop, t.Accent, false).Clicked() {
						w.toggleRunningAppTopMost(rwInfo.HWND)
					}
				}
				native.Spacer(c)
				moreBtn := native.ButtonBase(c).Height(28).Padding(0, 8).Radius(kit.ItemRadius).Gap(4).
					Justify(native.Center).AlignItems(native.Center).TextColor(t.TextMuted).
					Label(m.MoreSettings).Tooltip(m.MoreSettings)
				if moreBtn.Pressed() {
					moreBtn.Background(t.SurfacePressed).TextColor(t.Text)
				} else if moreBtn.Hovered() {
					moreBtn.Background(t.SurfaceHover).TextColor(t.Text)
				}
				moreBtn.Children(func() {
					native.Text(c, "⋯").FontSize(14).FontWeight(600).SingleLine()
				}).Menu(func(menu *native.Menu) {
					if menu.Item(m.CatalogOpenRegistry).Disabled(w.callbacks.Launcher == nil || app.RegistryKeyPath == "").Chosen() {
						w.openCatalogRegistry(app)
					}
					managedTip := m.CatalogAddToManaged
					if inManaged {
						managedTip = m.CatalogAddedToManaged
					}
					if menu.Item(managedTip).Disabled(inManaged || app.ExePath == "").Chosen() {
						w.addCatalogAppToManaged(app)
					}
				})
			})

			// Reset drawer subtab when switching apps.
			if cat.detailFor != app.AppID {
				cat.detailFor = app.AppID
				cat.detailTab = 0
			}
			// SayIt-style underline tabs below the icon action strip: 详情 | 启动与计划 | 程序信息.
			kit.SubTabs(c, &cat.detailTab, []string{m.CatalogDetailsTitle, m.CommonSettings, m.MoreSettings}, func(apply func()) {
				w.commitNativeEdits()
				apply()
			})

			managedIdx := w.findManagedAppIndex(app.ExePath)
			switch cat.detailTab {
			case 0:
				// Basic Info card (reference visual rhythm for all three tabs)
				kit.Panel(c, func() {
					if app.Version != "" {
						catalogMetaRow(c, m.CatalogVersion, app.Version, true)
					}
					if hasUpgrade && up.Available != "" {
						catalogMetaRow(c, m.CatalogLatestVersion, up.Available, true)
					}
					if app.EstimatedSizeKB > 0 {
						catalogMetaRow(c, m.CatalogSize, formatSizeKB(app.EstimatedSizeKB), true)
					}
					if app.Publisher != "" {
						catalogMetaRow(c, m.CatalogPublisher, app.Publisher, false)
					}
					if app.InstallDate != "" {
						catalogMetaRow(c, m.CatalogColDate, formatInstallDate(app.InstallDate), true)
					}
					srcLabel, _ := catalogSourceBadge(m, app.SourceType)
					catalogMetaRow(c, m.CatalogColSource, srcLabel, false)
					if app.CategoryID != "" {
						catalogMetaRow(c, m.CatalogCategory, w.catalogCategoryName(app.CategoryID), false)
					}
					if app.LaunchCount > 0 {
						catalogMetaRow(c, m.CatalogLaunchCount, strconv.Itoa(app.LaunchCount), true)
					}
				})
			case 1:
				if managedIdx < 0 {
					kit.Panel(c, func() {
						native.Row(c).FillWidth().Padding(12, kit.RowPadX).Gap(10).AlignItems(native.Center).Children(func() {
							kit.Caption(c, m.CatalogAddToManaged).Grow(1).Shrink(1).MinWidth(0)
							if kit.Button(c, m.AddProgram, icons.Add, false).Shrink(0).Disabled(app.ExePath == "").Clicked() {
								w.addCatalogAppToManaged(app)
							}
						})
					})
				} else {
					entry := &w.settings.ManagedApps[managedIdx]
					mode := startModeOf(*entry)
					current := strconv.Itoa(int(mode))
					choices := []kit.SelectOption{
						{Value: "0", Label: m.ManagedLaunchOnly},
						{Value: "1", Label: m.ManagedAutoHide},
						{Value: "2", Label: m.ManagedLaunchHidden},
						{Value: "3", Label: m.ManagedTaskLaunch},
					}
					if shouldDefaultLaunchHidden(entry.ExePath) {
						choices = []kit.SelectOption{choices[0], choices[2]}
					}
					plan := &entry.Schedule
					native.Column(c).Key("cat-sched-"+entry.ID).FillWidth().Gap(10).Children(func() {
						// Card 1: Launch behavior (compact panel style)
						kit.Panel(c, func() {
							native.Row(c).FillWidth().Padding(10, kit.RowPadX).Gap(10).AlignItems(native.Center).Children(func() {
								kit.Caption(c, m.ManagedModeLabel).Shrink(0)
								native.Spacer(c)
								changed, trigger := kit.Select(c, &current, choices)
								trigger.Label(m.ManagedModeLabel).Width(128).Shrink(0)
								if changed {
									choice, _ := strconv.Atoi(current)
									startMode(choice).applyTo(entry)
									w.save()
								}
							})
							if mode == startNormal {
								native.Column(c).FillWidth().Padding(8, kit.RowPadX).Children(func() {
									kit.Caption(c, m.ManagedLaunchOnlyHint).FillWidth()
								})
							}
							if mode == startToTray && !config.WaitForLoginBeforeTray(*entry) {
								catalogCompactNumberRow(c, m.ManagedCloseDelay, m.ManagedCloseDelayHint, func(h *native.Handle) {
									w.nativeNumber(c, &entry.TrayBehavior.CloseDelaySeconds, 0, 600, m.ManagedCloseDelay, h)
								})
							}
							if config.IsWeChatExecutable(entry.ExePath) {
								if catalogCompactToggle(c, &entry.WeChatAutoLogin, m.ManagedWeChatAutoLogin, m.ManagedWeChatAutoLoginHint).Disabled(mode == startHidden).Changed() {
									w.save()
								}
							}
							if config.IsQQExecutable(entry.ExePath) {
								if catalogCompactToggle(c, &entry.QQWaitForLogin, m.ManagedQQWaitForLogin, m.ManagedQQWaitForLoginHint).Disabled(mode != startToTray).Changed() {
									w.save()
								}
							}
						})

						// Card 2: Schedule & frequency (compact panel style)
						kit.Panel(c, func() {
							if catalogCompactToggle(c, &plan.Enabled, m.ManagedSchedule, "").Changed() {
								w.save()
							}
							if plan.Enabled {
								catalogCompactNumberRow(c, m.ManagedScheduleStart, m.ManagedScheduleRangeHint, func(h *native.Handle) {
									w.nativeNumber(c, &plan.StartDelayMinutes, 0, 1440, m.ManagedScheduleStart, h)
								})
								catalogCompactNumberRow(c, m.ManagedScheduleExit, m.ManagedScheduleRangeHint, func(h *native.Handle) {
									w.nativeNumber(c, &plan.AutoExitMinutes, 0, 1440, m.ManagedScheduleExit, h)
								})
							}
							freqTip := m.ManagedFrequencyHint
							if !plan.Enabled {
								freqTip = m.ScheduleRequired
							}
							if catalogCompactToggle(c, &plan.FrequencyEnabled, m.ManagedFrequency, freqTip).Disabled(!plan.Enabled).Changed() {
								w.save()
							}
							if plan.Enabled && plan.FrequencyEnabled {
								catalogCompactNumberRow(c, m.FrequencyDaysLabel, m.ManagedFrequencyHint, func(h *native.Handle) {
									w.nativeNumber(c, &plan.FrequencyDays, 1, 365, m.FrequencyDaysLabel, h)
								})
								catalogCompactNumberRow(c, m.FrequencyRunsLabel, m.ManagedFrequencyHint, func(h *native.Handle) {
									w.nativeNumber(c, &plan.FrequencyRuns, 1, 1000, m.FrequencyRunsLabel, h)
								})
							}
						})
					})
				}
			case 2:
				native.Column(c).FillWidth().Gap(10).Children(func() {
					// Card 1: Paths & Commands (always visible, compact meta rows)
					hasInstallLoc := app.InstallLocation != "" && !strings.EqualFold(app.InstallLocation, app.ExePath)
					if app.ExePath != "" || hasInstallLoc || app.RegistryKeyPath != "" || app.UninstallString != "" {
						kit.Panel(c, func() {
							if app.ExePath != "" {
								catalogCompactPathRow(c, m.CatalogExePath, app.ExePath)
							}
							if hasInstallLoc {
								catalogCompactPathRow(c, m.CatalogInstallLocation, app.InstallLocation)
							}
							if app.RegistryKeyPath != "" {
								catalogCompactPathRow(c, m.CatalogRegistryPath, app.RegistryKeyPath)
							}
							if app.UninstallString != "" {
								catalogCompactPathRow(c, m.CatalogUninstallCmd, app.UninstallString)
							}
						})
					}

					// Card 2: Managed entry configuration (compact panel style)
					if managedIdx < 0 {
						kit.Panel(c, func() {
							native.Row(c).FillWidth().Padding(10, kit.RowPadX).Gap(10).AlignItems(native.Center).Children(func() {
								kit.Caption(c, m.CatalogAddToManaged).Grow(1).Shrink(1).MinWidth(0)
								if kit.Button(c, m.AddProgram, icons.Add, false).Shrink(0).Disabled(app.ExePath == "").Clicked() {
									w.addCatalogAppToManaged(app)
								}
							})
						})
					} else {
						entry := &w.settings.ManagedApps[managedIdx]
						native.Box(c).Key("cat-info-" + entry.ID).FillWidth().Children(func() {
							kit.Panel(c, func() {
								catalogCompactInputRow(c, m.ProgramName, "", func(handle *native.Handle) {
									w.nativeProgramName(c, m, entry, handle)
								})
								catalogCompactInputRow(c, m.ManagedAppArgs, m.ManagedArgsHint, func(handle *native.Handle) {
									input := kit.TextInput(c, &entry.Args).FillWidth().Placeholder(m.ManagedArgsPlaceholder).Label(m.ManagedAppArgs).Bind(handle)
									if input.Changed() {
										w.desktop.argsDirty = true
									}
									if input.Submitted() {
										w.commitNativeEdits()
									} else if !input.Focused() && w.desktop.argsDirty {
										w.desktop.frameBlurCommits = append(w.desktop.frameBlurCommits, w.commitNativeEdits)
									}
								})
								catalogCompactInputRow(c, m.ManagedWorkingDirectory, m.ManagedWorkingDirectoryHint, func(handle *native.Handle) {
									input := kit.TextInput(c, &entry.WorkingDirectory).FillWidth().Label(m.ManagedWorkingDirectory).Bind(handle)
									if input.Changed() {
										w.desktop.workingDirectoryDirty = true
									}
									if input.Submitted() {
										w.commitNativeEdits()
									} else if !input.Focused() && w.desktop.workingDirectoryDirty {
										w.desktop.frameBlurCommits = append(w.desktop.frameBlurCommits, w.commitNativeEdits)
									}
								})
							})
						})
					}
				})
			}
		})
	})
}

func catalogDrawerIconBtn(c *native.Context, icon *native.SVG, label string, active bool, activeColor native.Color, disabled bool) native.Element {
	p, t := kit.Colors(c), c.Theme()
	b := native.ButtonBase(c).Size(28, 28).Radius(kit.ItemRadius).
		Justify(native.Center).AlignItems(native.Center).Label(label).Tooltip(label)
	if disabled {
		b.Disabled(true).TextColor(t.TextMuted)
	} else if active {
		b.Background(p.Selected).TextColor(activeColor)
	} else if b.Pressed() {
		b.Background(t.SurfacePressed).TextColor(t.Text)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	} else {
		b.TextColor(t.TextMuted)
	}
	b.Children(func() {
		native.Icon(c, icon).Size(15, 15)
	})
	return b
}

func catalogMetaRow(c *native.Context, label, value string, mono bool) {
	native.Row(c).FillWidth().Padding(10, kit.RowPadX).Gap(8).AlignItems(native.Center).Children(func() {
		kit.Caption(c, label).Shrink(0)
		native.Spacer(c)
		if mono {
			kit.Mono(c, value).SingleLine().Ellipsis("…").Selectable().Tooltip(value)
		} else {
			native.Text(c, value).FontSize(kit.CaptionSize(c)).FontWeight(500).SingleLine().Ellipsis("…").Selectable().Tooltip(value)
		}
	})
}

func catalogCompactPathRow(c *native.Context, label, value string) {
	native.Row(c).FillWidth().Padding(10, kit.RowPadX).Gap(12).AlignItems(native.Center).Children(func() {
		kit.Caption(c, label).Shrink(0)
		kit.Mono(c, value).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TextAlign(native.End).Selectable().Tooltip(value)
	})
}

func catalogCompactToggle(c *native.Context, value *bool, label, tooltip string) native.Element {
	t := c.Theme()
	sw := native.SwitchBase(c, value).FillWidth().Padding(10, kit.RowPadX).Gap(10).
		AlignItems(native.Center).Label(label).Cursor(native.CursorPointer)
	if tooltip != "" {
		sw.Tooltip(tooltip)
	}
	on := float32(0)
	if *value {
		on = 1
	}
	pos := sw.Animate("knob", on, 140*time.Millisecond)
	hovered := sw.Hovered()
	sw.Children(func() {
		kit.Caption(c, label).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		off := t.Border.Mix(t.Text, 0.15)
		if hovered {
			off = t.Border.Mix(t.Text, 0.25)
		}
		knobColor := native.RGB(255, 255, 255).Mix(t.AccentText, pos)
		native.Box(c).Size(t.Space(8), t.Space(4.5)).Radius(t.Space(2.25)).Shrink(0).Background(off.Mix(t.Accent, pos)).
			Children(func() {
				native.Box(c).Size(t.Space(3.5), t.Space(3.5)).Radius(kit.PillRadius).Background(knobColor).
					Absolute().Top(t.Space(0.5)).Left(t.Space(0.5) + pos*t.Space(3.5))
			})
	})
	return sw
}

func catalogCompactNumberRow(c *native.Context, label, tooltip string, control func(*native.Handle)) {
	row := native.Row(c).FillWidth().Padding(8, kit.RowPadX).Gap(10).AlignItems(native.Center)
	if tooltip != "" {
		row.Tooltip(tooltip)
	}
	handle := native.Local(row, "cat-num-handle", func() native.Handle { return native.Handle{} })
	row.Children(func() {
		lbl := kit.Caption(c, label).Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		if lbl.Clicked() {
			handle.Focus()
		}
		native.Box(c).Shrink(0).Children(func() {
			control(handle)
		})
	})
}

func catalogCompactInputRow(c *native.Context, label, tooltip string, control func(*native.Handle)) {
	col := native.Column(c).FillWidth().Padding(10, kit.RowPadX).Gap(6)
	if tooltip != "" {
		col.Tooltip(tooltip)
	}
	handle := native.Local(col, "cat-inp-handle", func() native.Handle { return native.Handle{} })
	col.Children(func() {
		lbl := kit.Caption(c, label)
		if lbl.Clicked() {
			handle.Focus()
		}
		control(handle)
	})
}

func (w *MainWindow) closeCatalogApp(app model.MergedApp) {
	if w.callbacks.Runtime == nil {
		return
	}
	go func() {
		_, _ = w.callbacks.Runtime.CloseAppProcesses(app)
		w.callbacks.Runtime.Refresh()
		w.Synchronize(func() {
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) toggleCatalogFavorite(app model.MergedApp) {
	svc := w.callbacks.Catalog
	if svc == nil {
		return
	}
	var customName, customDesc, catID *string
	if app.DisplayName != app.RawName {
		v := app.DisplayName
		customName = &v
	}
	if app.DisplayDescription != "" {
		v := app.DisplayDescription
		customDesc = &v
	}
	if app.CategoryID != "" {
		v := app.CategoryID
		catID = &v
	}
	override := model.UserOverride{
		AppID:             app.AppID,
		CustomName:        customName,
		CustomDescription: customDesc,
		CategoryID:        catID,
		CustomArgs:        app.CustomArgs,
		CustomWorkingDir:  app.EffectiveWorkingDir,
		RunAsAdmin:        app.RunAsAdmin,
		IsFavorite:        !app.IsFavorite,
		IsHidden:          app.IsHidden,
	}
	go func() {
		if err := svc.SaveOverride(context.Background(), override); err != nil {
			w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
			return
		}
		w.Synchronize(func() { w.loadCatalogAsync(false) })
	}()
}

func (w *MainWindow) openCatalogEditModal(app model.MergedApp) {
	customName := ""
	if app.DisplayName != app.RawName {
		customName = app.DisplayName
	}
	workingDir := ""
	if app.EffectiveWorkingDir != app.WorkingDir {
		workingDir = app.EffectiveWorkingDir
	}
	w.desktop.catalog.edit = catalogEditState{
		open:              true,
		appID:             app.AppID,
		rawName:           app.RawName,
		customName:        customName,
		customDescription: app.DisplayDescription,
		categoryID:        app.CategoryID,
		customArgs:        app.CustomArgs,
		customWorkingDir:  workingDir,
		isFavorite:        app.IsFavorite,
		isHidden:          app.IsHidden,
	}
}

func (w *MainWindow) nativeCatalogEditModal(c *native.Context, m i18n.Messages) {
	ed := &w.desktop.catalog.edit
	if !ed.open {
		return
	}
	width, _ := c.Size()
	native.Modal(c, &ed.open, func() {
		native.Column(c).Width(min(520, max(360, width-80))).Gap(16).Children(func() {
			kit.Heading(c, m.CatalogEditTitle)
			kit.Panel(c, func() {
				kit.Stack(c, m.CatalogCustomName, "", func() {
					kit.TextInput(c, &ed.customName).FillWidth().Placeholder(ed.rawName).Label(m.CatalogCustomName)
				})
				kit.Stack(c, m.CatalogCustomDesc, "", func() {
					kit.TextInput(c, &ed.customDescription).FillWidth().Label(m.CatalogCustomDesc)
				})
				if len(w.desktop.catalog.categories) > 0 {
					options := make([]kit.SelectOption, 0, len(w.desktop.catalog.categories))
					for _, item := range w.desktop.catalog.categories {
						options = append(options, kit.SelectOption{Value: item.ID, Label: item.Name})
					}
					kit.Row(c, m.CatalogCategory, "", func() {
						native.Box(c).Width(180).Children(func() {
							kit.Select(c, &ed.categoryID, options)
						})
					})
				}
				kit.Stack(c, m.CatalogCustomArgs, "", func() {
					kit.TextInput(c, &ed.customArgs).FillWidth().Label(m.CatalogCustomArgs)
				})
				kit.Stack(c, m.CatalogCustomWorkingDir, "", func() {
					kit.TextInput(c, &ed.customWorkingDir).FillWidth().Label(m.CatalogCustomWorkingDir)
				})
			})
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Clicked() {
					ed.open = false
				}
				if kit.PrimaryButton(c, m.CatalogSave, nil, false).Clicked() {
					w.saveCatalogEditModal()
				}
			})
		})
	})
}

func (w *MainWindow) saveCatalogEditModal() {
	svc := w.callbacks.Catalog
	if svc == nil {
		w.desktop.catalog.edit.open = false
		return
	}
	ed := w.desktop.catalog.edit
	var customName, customDesc, catID *string
	if v := strings.TrimSpace(ed.customName); v != "" {
		customName = &v
	}
	if v := strings.TrimSpace(ed.customDescription); v != "" {
		customDesc = &v
	}
	if v := strings.TrimSpace(ed.categoryID); v != "" {
		catID = &v
	}
	override := model.UserOverride{
		AppID:             ed.appID,
		CustomName:        customName,
		CustomDescription: customDesc,
		CategoryID:        catID,
		CustomArgs:        strings.TrimSpace(ed.customArgs),
		CustomWorkingDir:  strings.TrimSpace(ed.customWorkingDir),
		IsFavorite:        ed.isFavorite,
		IsHidden:          ed.isHidden,
	}
	w.desktop.catalog.edit.open = false
	go func() {
		if err := svc.SaveOverride(context.Background(), override); err != nil {
			w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
			return
		}
		w.Synchronize(func() { w.loadCatalogAsync(false) })
	}()
}

func (w *MainWindow) findManagedAppIndex(exePath string) int {
	target := strings.ToLower(strings.TrimSpace(exePath))
	if target == "" {
		return -1
	}
	for i, entry := range w.settings.ManagedApps {
		if strings.ToLower(strings.TrimSpace(entry.ExePath)) == target {
			return i
		}
	}
	return -1
}

func (w *MainWindow) isAppInManagedList(exePath string) bool {
	return w.findManagedAppIndex(exePath) >= 0
}

func (w *MainWindow) addCatalogAppToManaged(app model.MergedApp) {
	if app.ExePath == "" || w.isAppInManagedList(app.ExePath) {
		return
	}
	w.settings.ManagedApps = append(w.settings.ManagedApps, config.ManagedAppEntry{
		ID:               strconv.FormatInt(time.Now().UnixNano(), 10),
		Name:             app.DisplayName,
		ExePath:          app.ExePath,
		Args:             app.CustomArgs,
		WorkingDirectory: app.EffectiveWorkingDir,
		Schedule: config.Schedule{
			AutoExitMinutes: config.DefaultAutoExitMinutes,
			FrequencyDays:   1,
			FrequencyRuns:   1,
		},
	})
	w.desktop.selected = len(w.settings.ManagedApps) - 1
	w.save()
}

func (w *MainWindow) catalogCategoryName(id string) string {
	for _, c := range w.desktop.catalog.categories {
		if c.ID == id {
			return c.Name
		}
	}
	return id
}

func catalogSourceBadge(m i18n.Messages, sourceType string) (string, kit.BadgeTone) {
	switch sourceType {
	case "uwp":
		return m.CatalogSourceUWP, kit.ToneAccent
	case "portable":
		return m.CatalogSourcePortable, kit.ToneSuccess
	default:
		return m.CatalogSourceRegistry, kit.ToneNeutral
	}
}

func formatSizeKB(kb int64) string {
	if kb >= 1024*1024 {
		return fmt.Sprintf("%.2f GB", float64(kb)/(1024*1024))
	}
	if kb >= 1024 {
		return fmt.Sprintf("%.1f MB", float64(kb)/1024)
	}
	return fmt.Sprintf("%d KB", kb)
}

// catalogIcon returns a cached *native.Bitmap for cacheFile or schedules an
// asynchronous disk decode without blocking the current UI frame.
func (w *MainWindow) catalogIcon(cacheFile string) *native.Bitmap {
	if cacheFile == "" || w.callbacks.Catalog == nil {
		return nil
	}
	cat := &w.desktop.catalog
	if bmp := cat.iconBitmaps[cacheFile]; bmp != nil {
		return bmp
	}
	if cat.iconFailed[cacheFile] || cat.iconPending[cacheFile] {
		return nil
	}
	path := w.callbacks.Catalog.IconCachePath(cacheFile)
	if path == "" {
		return nil
	}
	if cat.iconBitmaps == nil {
		cat.iconBitmaps = make(map[string]*native.Bitmap)
	}
	if cat.iconPending == nil {
		cat.iconPending = make(map[string]bool)
	}
	if cat.iconFailed == nil {
		cat.iconFailed = make(map[string]bool)
	}
	if cat.iconCtx == nil {
		cat.iconCtx, cat.iconCancel = context.WithCancel(context.Background())
	}
	ctx := cat.iconCtx
	cat.iconPending[cacheFile] = true
	go func() {
		bmp, err := loadPNGAsBitmap(path)
		w.Synchronize(func() {
			if ctx.Err() != nil {
				return
			}
			delete(w.desktop.catalog.iconPending, cacheFile)
			if err != nil || bmp == nil {
				if w.desktop.catalog.iconFailed != nil {
					w.desktop.catalog.iconFailed[cacheFile] = true
				}
				return
			}
			if w.desktop.catalog.iconBitmaps != nil {
				w.desktop.catalog.iconBitmaps[cacheFile] = bmp
			}
		})
	}()
	return nil
}

func (w *MainWindow) clearCatalogIcons() {
	cat := &w.desktop.catalog
	if cat.iconCancel != nil {
		cat.iconCancel()
		cat.iconCancel = nil
	}
	cat.iconCtx = nil
	cat.iconBitmaps = nil
	cat.iconPending = nil
	cat.iconFailed = nil
}

func loadPNGAsBitmap(path string) (*native.Bitmap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		b := img.Bounds()
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	}
	return native.NewBitmap(rgba), nil
}

func (w *MainWindow) launchCatalogApp(app model.MergedApp, forceAdmin bool) {
	svc := w.callbacks.Launcher
	if svc == nil {
		return
	}
	w.desktop.catalog.statusError = ""
	go func() {
		err := svc.LaunchApp(context.Background(), app, forceAdmin)
		w.Synchronize(func() {
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
				return
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) openCatalogLocation(app model.MergedApp, fallbackTarget string) {
	if w.callbacks.Launcher != nil {
		w.desktop.catalog.statusError = ""
		go func() {
			if err := w.callbacks.Launcher.OpenLocation(app); err != nil {
				w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
			}
		}()
		return
	}
	if w.callbacks.OnOpenProgramLocation != nil {
		w.callbacks.OnOpenProgramLocation(config.ManagedAppEntry{Name: app.DisplayName, ExePath: fallbackTarget})
	}
}

func (w *MainWindow) openCatalogRegistry(app model.MergedApp) {
	if w.callbacks.Launcher == nil {
		return
	}
	w.desktop.catalog.statusError = ""
	go func() {
		if err := w.callbacks.Launcher.OpenRegistry(app); err != nil {
			w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
		}
	}()
}

func (w *MainWindow) openCatalogDirsModal() {
	w.desktop.catalog.dirs.open = true
	w.refreshCatalogDirs()
}

func (w *MainWindow) refreshCatalogDirs() {
	svc := w.callbacks.Catalog
	if svc == nil {
		return
	}
	go func() {
		sources, err := svc.ListScanSources(context.Background())
		w.Synchronize(func() {
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
				return
			}
			var portable []model.ScanSource
			for _, src := range sources {
				if src.SourceType == "portable_dir" {
					portable = append(portable, src)
				}
			}
			w.desktop.catalog.dirs.sources = portable
		})
	}()
}

func (w *MainWindow) nativeCatalogDirsModal(c *native.Context, m i18n.Messages) {
	dirs := &w.desktop.catalog.dirs
	if !dirs.open {
		return
	}
	width, _ := c.Size()
	native.Modal(c, &dirs.open, func() {
		native.Column(c).Width(min(540, max(360, width-80))).Gap(16).Children(func() {
			kit.Heading(c, m.CatalogDirsTitle)
			if len(dirs.sources) == 0 {
				kit.Panel(c, func() {
					native.Column(c).FillWidth().Padding(20, 16).AlignItems(native.Center).Children(func() {
						kit.Help(c, m.CatalogDirsEmpty).TextAlign(native.Center)
					})
				})
			} else {
				kit.Panel(c, func() {
					for _, src := range dirs.sources {
						source := src
						kit.Row(c, source.Name, kit.Visible(source.Path), func() {
							if kit.QuietDangerButton(c, m.CatalogRemoveDir, icons.TrashBin, false).Clicked() {
								w.removeCatalogPortableDir(source.ID)
							}
						})
					}
				})
			}
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Clicked() {
					dirs.open = false
				}
				if kit.PrimaryButton(c, m.CatalogAddDir, icons.Add, false).Clicked() {
					w.chooseCatalogPortableDir(m.CatalogDirsTitle)
				}
			})
		})
	})
}

func (w *MainWindow) chooseCatalogPortableDir(title string) {
	svc := w.callbacks.Catalog
	if svc == nil {
		return
	}
	parent := w.desktop.window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    parent,
			Title:     title,
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		if _, err := svc.AddPortableDir(context.Background(), paths[0]); err != nil {
			w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
			return
		}
		w.Synchronize(func() {
			w.refreshCatalogDirs()
			w.scanCatalogAsync()
		})
	}()
}

func (w *MainWindow) removeCatalogPortableDir(id string) {
	svc := w.callbacks.Catalog
	if svc == nil {
		return
	}
	go func() {
		if err := svc.DeleteScanSource(context.Background(), id); err != nil {
			w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
			return
		}
		w.Synchronize(func() {
			w.refreshCatalogDirs()
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) toggleCatalogHidden(app model.MergedApp) {
	w.saveCatalogFlagOverride(app, app.IsFavorite, !app.IsHidden)
}

func (w *MainWindow) saveCatalogFlagOverride(app model.MergedApp, favorite, hidden bool) {
	svc := w.callbacks.Catalog
	if svc == nil {
		return
	}
	var customName, customDesc, catID *string
	if app.DisplayName != app.RawName {
		v := app.DisplayName
		customName = &v
	}
	if app.DisplayDescription != "" {
		v := app.DisplayDescription
		customDesc = &v
	}
	if app.CategoryID != "" {
		v := app.CategoryID
		catID = &v
	}
	override := model.UserOverride{
		AppID:             app.AppID,
		CustomName:        customName,
		CustomDescription: customDesc,
		CategoryID:        catID,
		CustomArgs:        app.CustomArgs,
		CustomWorkingDir:  app.EffectiveWorkingDir,
		RunAsAdmin:        app.RunAsAdmin,
		IsFavorite:        favorite,
		IsHidden:          hidden,
	}
	go func() {
		if err := svc.SaveOverride(context.Background(), override); err != nil {
			w.Synchronize(func() { w.desktop.catalog.statusError = err.Error() })
			return
		}
		w.Synchronize(func() { w.loadCatalogAsync(false) })
	}()
}

func (w *MainWindow) startCatalogUninstall(app model.MergedApp) {
	svc := w.callbacks.Uninstaller
	if svc == nil || w.desktop.catalog.uninstalling {
		return
	}
	if w.callbacks.Runtime != nil {
		w.callbacks.Runtime.Refresh()
		if _, running := w.callbacks.Runtime.MatchApp(app.ExePath); running {
			m := i18n.For(w.settings.Language)
			if !w.Confirm(m.CatalogRunningUninstallTitle, fmt.Sprintf(m.CatalogRunningUninstallBody, app.DisplayName)) {
				return
			}
			_, _ = w.callbacks.Runtime.CloseAppProcesses(app)
		}
	}
	w.desktop.catalog.uninstalling = true
	w.desktop.catalog.statusError = ""
	go func() {
		ctx := context.Background()
		err := svc.RunStandardUninstall(ctx, app)
		if err != nil {
			w.Synchronize(func() {
				w.desktop.catalog.uninstalling = false
				w.desktop.catalog.statusError = err.Error()
			})
			return
		}
		leftovers := svc.ScanLeftovers(ctx, app)
		svc.MarkRemovedIfUninstalled(ctx, app)
		w.Synchronize(func() {
			w.desktop.catalog.uninstalling = false
			if len(leftovers) > 0 {
				w.desktop.catalog.leftovers = catalogLeftoversState{
					open:  true,
					app:   app,
					items: leftovers,
				}
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) nativeCatalogLeftoversModal(c *native.Context, m i18n.Messages) {
	st := &w.desktop.catalog.leftovers
	if !st.open {
		return
	}
	width, _ := c.Size()
	native.Modal(c, &st.open, func() {
		native.Column(c).Width(min(580, max(380, width-80))).Gap(14).Children(func() {
			kit.Heading(c, m.CatalogLeftoversTitle)
			kit.Help(c, m.CatalogLeftoversHint)
			if len(st.items) == 0 {
				kit.Panel(c, func() {
					native.Column(c).FillWidth().Padding(20, 16).AlignItems(native.Center).Children(func() {
						kit.Help(c, m.CatalogLeftoversEmpty)
					})
				})
			} else {
				native.Scroll(c).MaxHeight(300).FillWidth().Children(func() {
					kit.Panel(c, func() {
						for i := range st.items {
							item := &st.items[i]
							native.Row(c).FillWidth().Padding(8, 12).Gap(10).AlignItems(native.Center).Children(func() {
								native.Checkbox(c, &item.Selected, "").Grow(1).Shrink(1).MinWidth(0).Children(func() {
									kit.Mono(c, item.Path).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0).Tooltip(item.Path)
								})
								if item.SizeKB > 0 {
									kit.Caption(c, formatSizeKB(item.SizeKB))
								}
								confLabel, tone := m.CatalogConfidenceMed, kit.ToneNeutral
								if item.Confidence == "high" {
									confLabel, tone = m.CatalogConfidenceHigh, kit.ToneWarning
								}
								kit.Badge(c, confLabel, tone)
							})
						}
					})
				})
			}
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Children(func() {
				if kit.Button(c, m.CatalogLeftoversSkip, nil, false).Disabled(st.cleaning).Clicked() {
					st.open = false
				}
				if kit.DangerButton(c, m.CatalogLeftoversClean, icons.TrashBin, st.cleaning).Disabled(st.cleaning).Clicked() {
					w.executeCleanLeftovers()
				}
			})
		})
	})
}

func (w *MainWindow) executeCleanLeftovers() {
	svc := w.callbacks.Uninstaller
	st := &w.desktop.catalog.leftovers
	if svc == nil || st.cleaning {
		st.open = false
		return
	}
	st.cleaning = true
	app := st.app
	items := append([]uninstaller.LeftoverItem(nil), st.items...)
	go func() {
		err := svc.CleanLeftovers(context.Background(), app, items)
		w.Synchronize(func() {
			w.desktop.catalog.leftovers.cleaning = false
			w.desktop.catalog.leftovers.open = false
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) openCatalogRemoveModal(app model.MergedApp, portable bool) {
	w.desktop.catalog.remove = catalogRemoveState{
		open:     true,
		portable: portable,
		app:      app,
	}
}

func (w *MainWindow) nativeCatalogRemoveModal(c *native.Context, m i18n.Messages) {
	st := &w.desktop.catalog.remove
	if !st.open {
		return
	}
	width, _ := c.Size()
	native.Modal(c, &st.open, func() {
		native.Column(c).Width(min(520, max(360, width-80))).Gap(16).Children(func() {
			if st.portable {
				kit.Heading(c, m.CatalogRemovePortable)
				kit.Body(c, fmt.Sprintf(m.CatalogPortableBody, st.app.DisplayName))
				native.Row(c).FillWidth().Justify(native.End).Gap(8).Wrap().Children(func() {
					if kit.Button(c, m.CatalogCancel, nil, false).Disabled(st.busy).Clicked() {
						st.open = false
					}
					if kit.Button(c, m.CatalogPortableHideOnly, icons.Eye, false).Disabled(st.busy).Clicked() {
						app := st.app
						st.open = false
						w.saveCatalogFlagOverride(app, app.IsFavorite, true)
					}
					if kit.DangerButton(c, m.CatalogPortableRecycle, icons.TrashBin, st.busy).Disabled(st.busy).Clicked() {
						w.executePortableRecycle()
					}
				})
				return
			}
			kit.Heading(c, m.CatalogForceTitle)
			kit.Body(c, fmt.Sprintf(m.CatalogForceConfirmBody, st.app.DisplayName))
			native.Row(c).FillWidth().Justify(native.End).Gap(8).Children(func() {
				if kit.Button(c, m.CatalogCancel, nil, false).Disabled(st.busy).Clicked() {
					st.open = false
				}
				if kit.DangerButton(c, m.CatalogForceConfirmAction, icons.TrashBin, st.busy).Disabled(st.busy).Clicked() {
					w.executeForceRemove()
				}
			})
		})
	})
}

func (w *MainWindow) executeForceRemove() {
	svc := w.callbacks.Uninstaller
	st := &w.desktop.catalog.remove
	if svc == nil || st.busy {
		st.open = false
		return
	}
	st.busy = true
	app := st.app
	go func() {
		err := svc.ForceRemove(context.Background(), app)
		w.Synchronize(func() {
			w.desktop.catalog.remove.busy = false
			w.desktop.catalog.remove.open = false
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) executePortableRecycle() {
	svc := w.callbacks.Uninstaller
	st := &w.desktop.catalog.remove
	if svc == nil || st.busy {
		st.open = false
		return
	}
	st.busy = true
	app := st.app
	go func() {
		err := svc.RemovePortableToRecycleBin(context.Background(), app)
		w.Synchronize(func() {
			w.desktop.catalog.remove.busy = false
			w.desktop.catalog.remove.open = false
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) hideRunningAppToTray(rw win32.RunningWindow) {
	svc := w.callbacks.Runtime
	if svc == nil {
		return
	}
	w.desktop.catalog.statusError = ""
	go func() {
		err := svc.HideWindowToTray(rw)
		w.Synchronize(func() {
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
				return
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) toggleRunningAppTopMost(hwnd uintptr) {
	svc := w.callbacks.Runtime
	if svc == nil {
		return
	}
	w.desktop.catalog.statusError = ""
	go func() {
		_, err := svc.ToggleAlwaysOnTop(hwnd)
		w.Synchronize(func() {
			if err != nil {
				w.desktop.catalog.statusError = err.Error()
				return
			}
			w.loadCatalogAsync(false)
		})
	}()
}

func (w *MainWindow) checkCatalogUpgradesAsync() {
	svc := w.callbacks.Catalog
	if svc == nil || w.desktop.catalog.checkingUpgrades {
		return
	}
	w.desktop.catalog.checkingUpgrades = true
	w.desktop.catalog.statusError = ""
	w.desktop.catalog.upgradeNotice = ""
	appsSnapshot := append([]model.MergedApp(nil), w.desktop.catalog.apps...)
	go func() {
		matched, err := svc.CheckWingetUpgrades(context.Background(), appsSnapshot)
		w.Synchronize(func() {
			cat := &w.desktop.catalog
			cat.checkingUpgrades = false
			m := i18n.For(w.settings.Language)
			if err != nil {
				cat.statusError = err.Error()
				return
			}
			cat.upgrades = matched
			if len(matched) > 0 {
				cat.upgradeNotice = fmt.Sprintf(m.CatalogUpgradesFound, len(matched))
			} else {
				cat.upgradeNotice = m.CatalogNoUpgrades
			}
		})
	}()
}

func (w *MainWindow) upgradeCatalogApp(app model.MergedApp, up win32.WingetUpgrade) {
	svc := w.callbacks.Catalog
	if svc == nil || w.desktop.catalog.upgradingID != "" {
		return
	}
	w.desktop.catalog.upgradingID = up.ID
	w.desktop.catalog.statusError = ""
	w.desktop.catalog.upgradeNotice = ""
	go func() {
		err := svc.UpgradeApp(context.Background(), up.ID)
		if err == nil {
			_, _ = svc.ScanRegistry(context.Background())
		}
		w.Synchronize(func() {
			cat := &w.desktop.catalog
			cat.upgradingID = ""
			m := i18n.For(w.settings.Language)
			if err != nil {
				cat.statusError = err.Error()
				return
			}
			delete(cat.upgrades, app.AppID)
			cat.upgradeNotice = fmt.Sprintf(m.CatalogUpgradeDone, app.DisplayName)
			w.loadCatalogAsync(false)
		})
	}()
}

