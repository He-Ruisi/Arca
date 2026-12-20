// Package design defines WinTray's theme values, adapted from WinOne.
package design

import "github.com/egoist/mygo/ui"

// Shared corner radius scale in DIPs, 8 to 40 by size and layer. Nested
// surfaces step concentrically (outer radius = inner radius + padding) so
// corners align cleanly.
const (
	// RadiusMark rounds only a check box glyph: at 16 DIPs a larger radius
	// would turn it into a radio dot.
	RadiusMark float32 = 4
	RadiusXS   float32 = 6   // micro badges, compact tags, placeholders
	RadiusSM   float32 = 6   // items inside panels/popovers, segmented tabs, compact icon buttons
	RadiusMD   float32 = 8   // standard controls: buttons, inputs, selects, nav items, tabs
	RadiusLG   float32 = 12  // panels, disclosures, popovers, notices, result regions
	RadiusXL   float32 = 16  // dialogs and other large modal panels
	RadiusFull float32 = 999 // pills, circular buttons, switch tracks, radio dots
)

// Palette holds the colors of the theme that ui.Theme has no slot for.
type Palette struct {
	// Panel is the face of grouped settings, one step from the canvas.
	Panel ui.Color
	// Sidebar is the navigation layer beside the content.
	Sidebar ui.Color
	// Selected fills the chosen navigation item and list row.
	Selected ui.Color
	// Hairline separates rows within a group and regions of the shell.
	Hairline ui.Color
	// DangerSoft and DangerLine tint an error notice; InfoSoft and AccentSoft
	// tint neutral and accent badges.
	DangerSoft, DangerLine, InfoSoft, AccentSoft ui.Color
	// SuccessSoft and WarningSoft tint status badges.
	SuccessSoft, WarningSoft ui.Color
	// Skeleton fills placeholders while content loads.
	Skeleton ui.Color
}

var (
	lightTheme = ui.Theme{
		// Quiet neutral canvas with a subtle step up to white grouped panels.
		Background:     ui.Hex("#f7f7f8"),
		Surface:        ui.Hex("#efeff1"),
		SurfaceHover:   ui.Hex("#e6e6ea"),
		SurfacePressed: ui.Hex("#dcdce1"),
		Border:         ui.Hex("#d4d4d9"),
		Text:           ui.Hex("#171717"),
		TextMuted:      ui.Hex("#5c5c62"),
		Accent:         ui.Hex("#181818"),
		AccentHover:    ui.Hex("#2e2e32"),
		AccentPressed:  ui.Hex("#0a0a0c"),
		AccentText:     ui.Hex("#ffffff"),
		Danger:         ui.Hex("#dc2626"),
		Warning:        ui.Hex("#b45309"),
		Success:        ui.Hex("#16a34a"),
		Selection:      ui.RGBA(23, 23, 23, 0.14),
		Focus:          ui.RGBA(23, 23, 23, 0.55),
		Inverse:        ui.Hex("#171717"),
		InverseText:    ui.Hex("#fafafa"),
		Scrollbar:      ui.RGBA(0, 0, 0, 0.26),
		Radius:         RadiusMD,
		Spacing:        4,
		FontSize:       14,
		Font:           SystemFont,
	}
	lightPalette = Palette{
		Panel:       ui.Hex("#ffffff"),
		Sidebar:     ui.Hex("#efeff1"),
		Selected:    ui.Hex("#e8e8ec"),
		Hairline:    ui.RGBA(23, 23, 23, 0.08),
		DangerSoft:  ui.RGBA(220, 38, 38, 0.08),
		DangerLine:  ui.RGBA(220, 38, 38, 0.28),
		InfoSoft:    ui.Hex("#ededf0"),
		AccentSoft:  ui.RGBA(24, 24, 24, 0.08),
		SuccessSoft: ui.RGBA(22, 163, 74, 0.10),
		WarningSoft: ui.RGBA(180, 83, 9, 0.10),
		Skeleton:    ui.Hex("#e8e8ec"),
	}
	darkTheme = ui.Theme{
		Dark:           true,
		Background:     ui.Hex("#16161d"),
		Surface:        ui.Hex("#252530"),
		SurfaceHover:   ui.Hex("#2e2e3b"),
		SurfacePressed: ui.Hex("#383847"),
		Border:         ui.Hex("#343442"),
		Text:           ui.Hex("#ededed"),
		TextMuted:      ui.Hex("#9d9da8"),
		Accent:         ui.Hex("#ededed"),
		AccentHover:    ui.Hex("#ffffff"),
		AccentPressed:  ui.Hex("#d4d4dc"),
		AccentText:     ui.Hex("#16161d"),
		Danger:         ui.Hex("#e5484d"),
		Warning:        ui.Hex("#f5b841"),
		Success:        ui.Hex("#4cc38a"),
		Selection:      ui.RGBA(237, 237, 237, 0.20),
		Focus:          ui.RGBA(237, 237, 237, 0.60),
		Inverse:        ui.Hex("#ededed"),
		InverseText:    ui.Hex("#16161d"),
		Scrollbar:      ui.RGBA(255, 255, 255, 0.26),
		Radius:         RadiusMD,
		Spacing:        4,
		FontSize:       14,
		Font:           SystemFont,
	}
	darkPalette = Palette{
		Panel:       ui.Hex("#1e1e27"),
		Sidebar:     ui.Hex("#111117"),
		Selected:    ui.Hex("#2b2b38"),
		Hairline:    ui.RGBA(237, 237, 237, 0.08),
		DangerSoft:  ui.RGBA(229, 72, 77, 0.12),
		DangerLine:  ui.RGBA(229, 72, 77, 0.35),
		InfoSoft:    ui.Hex("#252530"),
		AccentSoft:  ui.RGBA(237, 237, 237, 0.12),
		SuccessSoft: ui.RGBA(76, 195, 138, 0.14),
		WarningSoft: ui.RGBA(245, 184, 65, 0.14),
		Skeleton:    ui.Hex("#292935"),
	}
)

// Use a UI face with Chinese coverage as the primary family. The remaining
// installed Windows families cover fallback glyphs without a font download.
const SystemFont = "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"

// MonoFont is the face of code, paths and identifiers that are compared
// character by character.
const MonoFont = "Cascadia Mono, Consolas, Microsoft YaHei UI"

// Base returns a value, so a window can apply accessibility preferences
// without mutating another window's theme.
func Base(dark bool) ui.Theme {
	if dark {
		return darkTheme
	}
	return lightTheme
}

// Colors returns the surface roles for the requested theme.
func Colors(dark bool) Palette {
	if dark {
		return darkPalette
	}
	return lightPalette
}

// PresetInfo describes one of Arca's 6 curated minimalist color themes (inspired by Neinote_ReX).
type PresetInfo struct {
	ID      string
	NameZh  string
	NameEn  string
	Dark    bool
	Bg      ui.Color
	Sidebar ui.Color
	Accent  ui.Color
}

var themePresets = []PresetInfo{
	{ID: "light", NameZh: "清爽白", NameEn: "Light", Dark: false, Bg: ui.Hex("#ffffff"), Sidebar: ui.Hex("#eaecf0"), Accent: ui.Hex("#18181b")},
	{ID: "dark", NameZh: "沉浸黑", NameEn: "Dark", Dark: true, Bg: ui.Hex("#1c1c21"), Sidebar: ui.Hex("#0c0c0f"), Accent: ui.Hex("#6366f1")},
	{ID: "teal", NameZh: "薄荷青", NameEn: "Teal", Dark: false, Bg: ui.Hex("#ffffff"), Sidebar: ui.Hex("#e4eef2"), Accent: ui.Hex("#0d9488")},
	{ID: "claude", NameZh: "暖杏色", NameEn: "Claude", Dark: false, Bg: ui.Hex("#faf9f5"), Sidebar: ui.Hex("#e8e3d8"), Accent: ui.Hex("#b5490f")},
	{ID: "twilight", NameZh: "暮光紫", NameEn: "Twilight", Dark: false, Bg: ui.Hex("#faf8ff"), Sidebar: ui.Hex("#e8e0f8"), Accent: ui.Hex("#7c3aed")},
	{ID: "sand", NameZh: "暖砂金", NameEn: "Sand", Dark: false, Bg: ui.Hex("#fffdf7"), Sidebar: ui.Hex("#ede3ce"), Accent: ui.Hex("#b45309")},
}

// Presets returns all 6 curated color themes in display order.
func Presets() []PresetInfo {
	return append([]PresetInfo(nil), themePresets...)
}

// FrameRadius maps the 4 corner-radius levels to Neinote_ReX-inspired outer frame radii in DIPs.
func FrameRadius(level string) float32 {
	switch level {
	case "none":
		return 0
	case "sm":
		return 6
	case "lg":
		return 14
	default:
		return 10
	}
}

// ControlRadiusFor maps the 4 corner-radius levels to Neinote_ReX-inspired control radii in DIPs.
func ControlRadiusFor(level string) float32 {
	switch level {
	case "none":
		return 2
	case "sm":
		return 4
	case "lg":
		return 10
	default:
		return 6
	}
}

// PresetTheme returns the ui.Theme and Palette for one of the 6 curated palettes.
// An empty or unknown presetID falls back to the system light/dark theme.
func PresetTheme(id string, darkFallback bool) (ui.Theme, Palette) {
	switch id {
	case "light":
		return makeLightPreset("#ffffff", "#eaecf0", "#ffffff", "#d8dce2", "#09090b", "#646a73", "#18181b", "#27272a", "#3f3f46", "#e4e7ec")
	case "teal":
		return makeLightPreset("#ffffff", "#e4eef2", "#ffffff", "#cfe0e6", "#0f172a", "#475569", "#0d9488", "#0f766e", "#115e59", "#ccfbf1")
	case "claude":
		return makeLightPreset("#faf9f5", "#e8e3d8", "#fdfcf9", "#d5cec1", "#1f1c18", "#6e665e", "#b5490f", "#9a3d0c", "#7c3109", "#ece6db")
	case "twilight":
		return makeLightPreset("#faf8ff", "#e8e0f8", "#ffffff", "#d9cff0", "#1b1525", "#695d7a", "#7c3aed", "#6d28d9", "#5b21b6", "#ede9fe")
	case "sand":
		return makeLightPreset("#fffdf7", "#ede3ce", "#fffef9", "#ddd1b8", "#201b15", "#706556", "#b45309", "#92400e", "#78350f", "#fef3c7")
	case "dark":
		t := darkTheme
		t.Background = ui.Hex("#1c1c21")
		t.Surface = ui.Hex("#27272d")
		t.SurfaceHover = ui.Hex("#32323a")
		t.SurfacePressed = ui.Hex("#3c3c46")
		t.Border = ui.Hex("#383842")
		t.Text = ui.Hex("#fafafa")
		t.TextMuted = ui.Hex("#a1a1aa")
		t.Accent = ui.Hex("#6366f1")
		t.AccentHover = ui.Hex("#818cf8")
		t.AccentPressed = ui.Hex("#4f46e5")
		t.AccentText = ui.Hex("#ffffff")
		p := darkPalette
		p.Panel = ui.Hex("#232329")
		p.Sidebar = ui.Hex("#0c0c0f")
		p.Selected = ui.Hex("#2d2d38")
		p.Hairline = ui.RGBA(255, 255, 255, 0.10)
		p.AccentSoft = ui.RGBA(99, 102, 241, 0.18)
		p.InfoSoft = ui.Hex("#27272d")
		return t, p
	default:
		if darkFallback {
			return darkTheme, darkPalette
		}
		return lightTheme, lightPalette
	}
}

func makeLightPreset(bg, sidebar, panel, border, text, muted, accent, accentHover, accentPressed, accentSoft string) (ui.Theme, Palette) {
	t := lightTheme
	t.Background = ui.Hex(bg)
	t.Surface = ui.Hex(sidebar)
	t.SurfaceHover = ui.Hex(sidebar).Mix(ui.Hex(text), 0.06)
	t.SurfacePressed = ui.Hex(sidebar).Mix(ui.Hex(text), 0.11)
	t.Border = ui.Hex(border)
	t.Text = ui.Hex(text)
	t.TextMuted = ui.Hex(muted)
	t.Accent = ui.Hex(accent)
	t.AccentHover = ui.Hex(accentHover)
	t.AccentPressed = ui.Hex(accentPressed)
	t.AccentText = ui.Hex("#ffffff")
	t.Selection = ui.Hex(accent).Mix(ui.Transparent, 0.80)
	t.Focus = ui.Hex(accent).Mix(ui.Transparent, 0.45)

	p := lightPalette
	p.Panel = ui.Hex(panel)
	p.Sidebar = ui.Hex(sidebar)
	p.Selected = ui.Hex(accentSoft)
	p.Hairline = ui.Hex(text).Mix(ui.Transparent, 0.91)
	p.AccentSoft = ui.Hex(accentSoft)
	p.InfoSoft = ui.Hex(sidebar)
	return t, p
}
