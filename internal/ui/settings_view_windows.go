//go:build windows

package ui

import (
	"fmt"

	native "github.com/egoist/mygo/ui"
	"arca/internal/i18n"
	"arca/internal/ui/kit"
	"arca/internal/ui/kit/icons"
	"arca/internal/version"
)

// Settings organize appearance (6 Neinote_ReX palettes + 4 corner-radius levels),
// startup/timing controls, global shortcuts, maintenance, and About/Exit actions.
func (w *MainWindow) nativeSettings(c *native.Context, m i18n.Messages) {
	t, p := c.Theme(), kit.Colors(c)
	isZh := i18n.Resolve(w.settings.Language) == i18n.LangZhCN
	native.Scroll(c).Grow(1).MinHeight(0).FillWidth().Padding(16, 20, 24, 20).Children(func() {
		kit.Page(c, func() {
			// Device identity header (full model & CPU without truncation)
			kit.Panel(c, func() {
				native.Column(c).FillWidth().Padding(14, kit.RowPadX).Gap(4).Children(func() {
					native.Text(c, w.desktop.deviceModel).FontSize(16).FontWeight(600).Selectable()
					if w.desktop.deviceCPU != "" {
						native.Text(c, w.desktop.deviceCPU).FontSize(12.5).TextColor(t.TextMuted).Selectable()
					}
				})
			})

			// Group 1: Appearance & Theme (6 palettes + 4 corner-radius levels + language)
			kit.Group(c, icons.Sun, m.SettingsAppearanceTitle, "", func() {
				kit.Stack(c, m.SettingsThemeLabel, "", func() {
					native.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
						activeTheme := w.settings.Theme
						if activeTheme == "" {
							if t.Dark {
								activeTheme = "dark"
							} else {
								activeTheme = "light"
							}
						}
						for _, preset := range kit.Presets() {
							pr := preset
							selected := activeTheme == pr.ID
							label := pr.NameEn
							if isZh {
								label = pr.NameZh
							}
							var card native.Element
							if selected {
								card = native.ButtonBase(c).MinHeight(34).Padding(6, 12).Gap(8).
									Radius(kit.PillRadius).AlignItems(native.Center).Justify(native.Start).
									Background(pr.Bg).Border(2, t.Accent).Label(label).Tooltip(label)
							} else {
								card = native.ButtonBase(c).Size(34, 34).
									Radius(kit.PillRadius).AlignItems(native.Center).Justify(native.Center).
									Background(pr.Bg).Label(label).Tooltip(label)
								if card.Hovered() {
									card.Border(1, t.Border)
								} else {
									card.Border(1, p.Hairline)
								}
							}
							if card.Children(func() {
								native.Row(c).Size(18, 18).Radius(999).Background(pr.Sidebar).
									Border(1, pr.Accent).Justify(native.Center).AlignItems(native.Center).Shrink(0).Children(func() {
									native.Box(c).Size(8, 8).Radius(999).Background(pr.Accent)
								})
								if selected {
									textColor := native.Hex("#1f1c18")
									if pr.Dark {
										textColor = native.Hex("#fafafa")
									}
									native.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(textColor).SingleLine()
								}
							}).Clicked() {
								w.settings.Theme = pr.ID
								w.save()
							}
						}
					})
				})

				radiusVal := w.settings.RadiusLevel
				if radiusVal == "" {
					radiusVal = "md"
				}
				kit.Row(c, m.SettingsRadiusLabel, "", func() {
					if kit.Segmented(c, &radiusVal, []kit.SelectOption{
						{Value: "none", Label: m.RadiusNone},
						{Value: "sm", Label: m.RadiusSm},
						{Value: "md", Label: m.RadiusMd},
						{Value: "lg", Label: m.RadiusLg},
					}, m.SettingsRadiusLabel) {
						w.settings.RadiusLevel = radiusVal
						w.save()
					}
				})

				langVal := w.settings.Language
				kit.Row(c, m.LanguageLabel, "", func() {
					if kit.Segmented(c, &langVal, []kit.SelectOption{
						{Value: "zh-CN", Label: m.LanguageZhLabel},
						{Value: "en-US", Label: m.LanguageEnLabel},
					}, m.LanguageLabel) {
						w.settings.Language = langVal
						w.save()
					}
				})
			})

			// Group 2: Startup & Timing
			kit.Group(c, icons.Rocket, m.SettingsStartupTitle, "", func() {
				if kit.Toggle(c, &w.settings.RunAtLogon, m.RunAtLogon, m.RunAtLogonHint).Changed() {
					w.save()
				}
				if kit.Toggle(c, &w.settings.StartMinimizedToTray, m.StartHidden, "").Disabled(!w.settings.RunAtLogon).Changed() {
					w.save()
				}
				if kit.Toggle(c, &w.settings.ExitAfterManagedAppsCompleted, m.ExitOnDone, kit.Visible(m.ExitOnDoneHint)).Disabled(!w.settings.RunAtLogon).Changed() {
					w.save()
				}
			})
			kit.Group(c, icons.Stopwatch, m.SettingsTimingTitle, "", func() {
				w.nativeNumberRow(c, m.StartupInterval, m.StartupIntervalHint, &w.settings.StartupIntervalSeconds, 0, 120)
				w.nativeNumberRow(c, m.RetrySeconds, m.RetrySecondsHint, &w.settings.CloseWindowRetrySeconds, 0, 120)
			})

			// Group 3: Global Shortcuts (read-only reference)
			kit.Group(c, icons.WindowFrame, m.SettingsShortcutsTitle, "", func() {
				kit.Row(c, m.ShortcutToggleArca, "", func() {
					kit.Badge(c, "Alt + Shift + A", kit.ToneAccent)
				})
				kit.Row(c, m.ShortcutHideWindow, "", func() {
					kit.Badge(c, "Alt + Shift + H", kit.ToneAccent)
				})
			})

			// Group 4: Maintenance & About (hosts items moved from the removed footer)
			kit.Group(c, icons.Settings, m.SettingsTroubleshootTitle, "", func() {
				for _, action := range []struct {
					title, hint, label string
					run                func()
				}{
					{m.LogsTitle, "", m.OpenLogs, w.callbacks.OnOpenLogs},
					{m.RemoveLogonTaskTitle, m.RemoveLogonTaskHint, m.RemoveLogonTask, w.callbacks.OnRemoveLogon},
					{m.CleanupRestoreTitle, m.CleanupRestoreHint, m.CleanupRestore, w.callbacks.OnCleanupRestore},
				} {
					kit.Row(c, action.title, kit.Visible(action.hint), func() {
						if kit.Button(c, action.label, nil, false).Label(action.label).Clicked() && action.run != nil {
							action.run()
						}
					})
				}
			})

			kit.Group(c, icons.Info, m.SettingsAboutTitle, "", func() {
				kit.Row(c, fmt.Sprintf(m.VersionLabel, version.Number), "", func() {
					native.Row(c).Gap(8).AlignItems(native.Center).Children(func() {
						if kit.Button(c, m.GitHubLink, nil, false).Label(m.GitHubLink).Clicked() && w.callbacks.OnOpenRepository != nil {
							w.callbacks.OnOpenRepository()
						}
						updLabel := m.CheckUpdate
						if w.checkingUpdate {
							updLabel = m.CheckUpdateBusy
						}
						if kit.Button(c, updLabel, nil, w.checkingUpdate).Label(updLabel).Clicked() && w.callbacks.OnCheckUpdate != nil {
							w.checkingUpdate = true
							w.callbacks.OnCheckUpdate()
						}
						exit := kit.QuietDangerButton(c, m.ExitApp, nil, false).Label(m.ExitApp)
						w.desktop.exitPressed = exit.Pressed()
						if exit.Clicked() && w.callbacks.OnExit != nil {
							w.callbacks.OnExit()
						}
					})
				})
			})
		})
	})
}
