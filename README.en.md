<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/arca-wordmark-light.svg">
  <img src="docs/brand/arca-wordmark.svg" width="300" alt="Arca">
</picture>

# Arca

**A modern Windows local app catalog, shortcut workbench, and geek utility hub.**

*Windows 10 / 11 · x64 & ARM64 · Pure Go + MyGo Native UI · Zero WebView · Zero CGO*

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/github/v/release/He-Ruisi/Arca?style=flat-square&color=18181b&label=Release" alt="Latest Release"></a>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/badge/Platform-Windows%2010%20%2F%2011-0d9488?style=flat-square" alt="Platform"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-Pure%20Go%20%7C%20CGO%3D0-00ADD8?style=flat-square" alt="Pure Go"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/He-Ruisi/Arca?style=flat-square&color=64748b" alt="License"></a>
</p>

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><strong>⬇️ Download Latest Release</strong></a> &nbsp;·&nbsp;
  <a href="CHANGELOG.md">Changelog</a> &nbsp;·&nbsp;
  <a href="https://github.com/He-Ruisi/Arca/issues">Issues</a>
</p>

<p>
  <a href="README.md">简体中文</a> &nbsp;|&nbsp; <strong>English</strong>
</p>

</div>

> [!IMPORTANT]
> **💖 Enjoying Arca? A Star means a lot!**
> Arca is **100% free, open source, ad-free, and WebView-free**. Evolved from WinTray, it is built with **pure Go + MyGo native immediate-mode UI** and pure Go SQLite (`modernc.org/sqlite`).

---

## ✨ Highlights

- **⚡ Pure Go + MyGo Native UI**: Zero React, zero TypeScript, zero Electron, zero WebView2, compiled with `CGO_ENABLED=0`. Uses Windows 11 dirty-rect CPU rendering by default for snappy, low-overhead residency.
- **🗂️ Multi-Workspace Workbench + Zero-Plugin Bookmark Import**: Organize apps, URLs, and folders across workspaces (collapsible sidebar submenu, auto-promoted to header pills when collapsed). Includes an Omnibox (search or paste URL/path + Enter to add), file/folder drag-and-drop, **direct Edge / Chrome / Brave / Vivaldi bookmark folder import**, 3-tier favicon fetching with pure-Go 32/24-bit BMP-in-ICO decoding, and Morandi monogram fallbacks.
- **📦 Local Apps Catalog + `winget` Silent Upgrades**: Discovers Win32 registry apps, Microsoft Store (UWP) apps, and custom portable folders with async cached PNG icons. Features a 3-group icon-first toolbar, resizable table columns, a `sayit`-style tabbed detail drawer (`Info / Startup & schedule / Program details`), and silent **`winget upgrade`** detection & one-click updates.
- **🛡️ Safe Geek Uninstaller**: Never permanently deletes user files — leftovers and portable removals always go through Win32 Recycle Bin (`SHFileOperationW`) with system-path protection guards and explicit confirmation modals.
- **🪟 Window/Tray Runtime Host & Global Hotkeys**: Live running status indicators, one-click hide-to-tray, always-on-top pinning, process closing, and global hotkeys (`Alt+Shift+A` toggle Arca, `Alt+Shift+H` hide foreground window to tray) with guaranteed auto-restore on exit.
- **🧰 NirSoft Geek Store (Metadata Only)**: Ships zero third-party binaries. Curates 21 essential troubleshooting tools with Chinese/English scenario search, on-demand official `nirsoft.net` downloads, SHA-256 verification, Zip-Slip protection, and AV false-positive warnings.
- **🎨 6 Minimalist Themes + 4-Level Corner Radius**: Includes `Light`, `Dark`, `Teal`, `Claude`, `Twilight`, and `Sand` palettes plus synchronized `None / Small / Medium / Large` corner-radius presets (default: **Medium**). Full device model & CPU specs displayed at the top of Settings.

---

## 🧩 Core Features

| Module | Description |
| :--- | :--- |
| **🚀 Workbench** | Multiple workspaces, grouped cards & flat grid toggle, Omnibox quick-add, drag-and-drop, one-click open group, **zero-plugin browser bookmark import**, bookmark title preservation, manual icon refresh, auto-detect edit modal with collapsible advanced settings. |
| **📦 Local Apps** | Win32 / UWP / portable discovery, pinyin search, 3-group icon toolbar, all-column resizable widths, **`winget` update check & silent upgrade**, embedded startup scheduling tabs, run as admin, jump to registry, Recycle-Bin safe uninstall & leftover cleanup. |
| **🧰 Geek Store** | 21 curated NirSoft utilities (metadata only), scenario search, on-demand official download & extraction, SHA-256 & Zip-Slip defense, AV warning modal with managed folder copy. |
| **🪟 Tray & Startup** | Inherited WinTray sign-in orchestration, delays/intervals, scheduled tasks, WeChat/QQ login waits, Win11 tray boxing bridge, and automatic window/tray restore on exit. |
| **🎨 Themes & Settings** | 6 color ring swatches (selected expands label), 4-level radius control, zh-CN / en-US toggle, global shortcut reference, logs, reset data, and About/Updates. |

---

## 🚀 Quick Start

```powershell
# Run in dev mode (build & launch)
task dev

# Build release binary (dist/Arca.exe)
task build

# Launch built binary
task run
```

### Global Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `Alt + Shift + A` | Toggle Arca main window |
| `Alt + Shift + H` | Hide active foreground window to system tray |

---

## 🗺️ Platform Support

- **Windows 10 / 11 (x64 & ARM64)**: Full support (installer + portable).
- **macOS (Apple Silicon & Intel)**: *Coming Soon* — planned as a native `darwin` adapter layer (`/Applications` scanner + Homebrew upgrades).

---

## 🏗️ Build & Test

```powershell
$env:CGO_ENABLED='0'
go vet ./...
go test -count=1 ./internal/win32 ./internal/service ./internal/store ./internal/config ./internal/i18n ./internal/nirsoft
```

---

## ⚖️ License & Feedback

- **License**: See [LICENSE](LICENSE).
- **Issues**: Report bugs or feature requests at [GitHub Issues](https://github.com/He-Ruisi/Arca/issues) with your **Arca version, Windows version, steps to reproduce, and screenshots**.
