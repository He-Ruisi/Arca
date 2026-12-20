<div align="center">

<img src="docs/brand/arca-logo.png" width="88" alt="Arca">

# Arca

**A modern Windows local app catalog, shortcut workbench, and geek utility hub**

*Windows 10 / 11 · x64 & ARM64 · Pure Go + MyGo Native UI · Zero WebView · Zero CGO*

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/github/v/release/He-Ruisi/Arca?style=flat-square&color=18181b&label=Release" alt="Latest Release"></a>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/badge/Platform-Windows%2010%20%2F%2011-0d9488?style=flat-square" alt="Platform"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-Pure%20Go%20%7C%20CGO%3D0-00ADD8?style=flat-square" alt="Pure Go"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/He-Ruisi/Arca?style=flat-square&color=64748b" alt="License"></a>
</p>

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><strong>Download Latest Release</strong></a> &nbsp;·&nbsp;
  <a href="CHANGELOG.md">Changelog</a> &nbsp;·&nbsp;
  <a href="https://github.com/He-Ruisi/Arca/issues">Issues</a>
</p>

<p>
  <a href="README.md">简体中文</a> &nbsp;|&nbsp; <strong>English</strong>
</p>

</div>

---

## <img src="https://api.iconify.design/lucide/sparkles.svg?color=%2364748b" width="18" height="18" align="absmiddle"> Highlights

- **Pure Go + MyGo Native UI**: Zero React, zero Electron, zero WebView2, compiled with `CGO_ENABLED=0` for snappy, low-overhead residency.
- **Multi-Workspace Workbench + Zero-Plugin Bookmark Import**: Organize apps, URLs, and folders across workspaces with Omnibox quick-add, drag-and-drop, direct Edge / Chrome / Brave / Vivaldi bookmark folder import, 3-tier favicon fetching, and Morandi monogram fallbacks.
- **Local Apps Catalog + `winget` Silent Upgrades**: Discovers Win32, UWP, and portable apps with a 3-group icon toolbar, resizable columns, `sayit`-style tabbed detail drawer, and silent `winget upgrade` detection & updates.
- **Safe Recycle-Bin Uninstaller**: Leftovers and portable removals always use Win32 Recycle Bin (`SHFileOperationW`) with system-path guards and confirmation modals.
- **Window/Tray Host & Global Hotkeys**: Live running badges, hide-to-tray, always-on-top pinning, `Alt+Shift+A` / `Alt+Shift+H` hotkeys, and automatic restore on exit.
- **NirSoft Geek Store (Metadata Only)**: 21 curated troubleshooting utilities with scenario search, on-demand `nirsoft.net` downloads, SHA-256 verification, and AV warnings.
- **6 Minimalist Themes + 4-Level Corner Radius**: `Light / Dark / Teal / Claude / Twilight / Sand` palettes with synchronized `None / Small / Medium / Large` radii (default: Medium).

---

## <img src="https://api.iconify.design/lucide/layout-grid.svg?color=%2364748b" width="18" height="18" align="absmiddle"> Features

| Module | Description |
| :--- | :--- |
| <img src="https://api.iconify.design/lucide/rocket.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **Workbench** | Multiple workspaces, grouped/flat toggle, Omnibox quick-add, drag-and-drop, open group, bookmark import, icon refresh, auto-detect edit modal. |
| <img src="https://api.iconify.design/lucide/package.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **Local Apps** | Win32 / UWP / portable scan, pinyin search, resizable columns, `winget` upgrades, embedded startup tabs, admin launch, registry jump, safe uninstall. |
| <img src="https://api.iconify.design/lucide/wrench.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **Geek Store** | 21 NirSoft utilities (metadata only), scenario search, official download & extraction, SHA-256 & Zip-Slip defense, AV notice. |
| <img src="https://api.iconify.design/lucide/app-window.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **Tray Host** | Sign-in orchestration, delays/intervals, scheduled tasks, WeChat/QQ login waits, Win11 tray boxing, auto-restore on exit. |
| <img src="https://api.iconify.design/lucide/palette.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **Themes** | 6 color ring swatches, 4-level radius control, zh-CN / en-US toggle, device specs, shortcut reference, logs, reset data. |

---

## <img src="https://api.iconify.design/lucide/terminal.svg?color=%2364748b" width="18" height="18" align="absmiddle"> Quick Start

```powershell
# Dev run
task dev

# Release build (dist/Arca.exe)
task build

# Run built binary
task run
```

| Shortcut | Action |
| :--- | :--- |
| `Alt + Shift + A` | Toggle Arca main window |
| `Alt + Shift + H` | Hide foreground window to tray |

---

## <img src="https://api.iconify.design/lucide/monitor.svg?color=%2364748b" width="18" height="18" align="absmiddle"> Platform Support & Build

- **Windows 10 / 11 (x64 & ARM64)**: Full support (installer + portable).
- **macOS (Apple Silicon & Intel)**: *Coming Soon* (planned native `darwin` adapter).

```powershell
$env:CGO_ENABLED='0'
go vet ./...
go test -count=1 ./internal/config ./internal/i18n ./internal/win32 ./internal/service ./internal/store ./internal/nirsoft
```

---

## <img src="https://api.iconify.design/lucide/heart.svg?color=%2364748b" width="18" height="18" align="absmiddle"> Acknowledgements

- [OUBIGFA/WinTray](https://github.com/OUBIGFA/WinTray) — Arca evolved from WinTray's tray hosting, startup orchestration, and native UI foundation.
- [egoist/mygo](https://github.com/egoist/mygo) — Powers Arca's lightweight, high-performance pure Go native UI.

---

## <img src="https://api.iconify.design/lucide/shield-check.svg?color=%2364748b" width="18" height="18" align="absmiddle"> License & Feedback

- **Safety**: Never permanently deletes user files (Recycle Bin only); ships zero third-party executables.
- **License**: [LICENSE](LICENSE)
- **Issues**: [GitHub Issues](https://github.com/He-Ruisi/Arca/issues)
