// Package kit reuses WinOne's design system on MyGo's native UI: the theme,
// text roles, layout of settings pages and the few compositions every page
// shares. Pages use these instead of their own colors and sizes, so one
// change here restyles the whole window.
//
// WinOne's neutral grays, Windows' system font, MyGo's own controls, a
// fixed type ramp, tight rows inside groups and generous space between
// groups. Semantic colors appear only where they carry meaning.
package kit

import (
	"github.com/egoist/mygo/ui"
	"arca/internal/ui/kit/design"
)

// Shared surface roles are also used by the independent result window.
type Palette = design.Palette

var (
	lightTheme   = design.Base(false)
	darkTheme    = design.Base(true)
	lightPalette = design.Colors(false)
	darkPalette  = design.Colors(true)
)

const MonoFont = design.MonoFont

// Theme returns the light or dark theme for the desktop's preferences:
// Windows' text size scales every role of the type ramp, and high
// contrast darkens borders and secondary text as MyGo's own theme does.
// The result is shared; do not change it.
func Theme(p ui.Preferences, dark bool) *ui.Theme {
	id := "light"
	if dark {
		id = "dark"
	}
	return ThemeFor(p, id, dark, "md")
}

// Presets returns all 6 curated minimalist color themes.
func Presets() []design.PresetInfo { return design.Presets() }

// FrameRadius returns the outer rounded frame radius in DIPs for level.
func FrameRadius(level string) float32 { return design.FrameRadius(level) }

// ThemeFor resolves a curated palette preset and 4-level corner radius into a
// cached *ui.Theme and updates the active palette read by Colors(c).
func ThemeFor(p ui.Preferences, presetID string, darkFallback bool, radiusLevel string) *ui.Theme {
	t, pal := design.PresetTheme(presetID, darkFallback)
	currentPalette = pal
	currentPaletteDark = t.Dark
	currentPaletteSet = true
	key := themeKey{preset: presetID, dark: t.Dark, radius: radiusLevel, scale: p.TextScale, contrast: p.HighContrast}
	if cached, ok := themes[key]; ok {
		return cached
	}
	t.Radius = design.ControlRadiusFor(radiusLevel)
	if p.TextScale > 0 {
		t.FontSize = 14 * p.TextScale
	}
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus = t.Accent
	}
	themes[key] = &t
	return &t
}

type themeKey struct {
	preset         string
	dark, contrast bool
	radius         string
	scale          float32
}

// themes and currentPalette are touched on the UI thread only.
var (
	themes             = map[themeKey]*ui.Theme{}
	currentPalette     Palette
	currentPaletteDark bool
	currentPaletteSet  bool
)

// Colors returns the palette matching the active preset/theme.
func Colors(c *ui.Context) Palette {
	if currentPaletteSet && currentPaletteDark == c.Theme().Dark {
		return currentPalette
	}
	if c.Theme().Dark {
		return darkPalette
	}
	return lightPalette
}
