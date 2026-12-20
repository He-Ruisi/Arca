# Changelog

All notable changes to **Arca** are documented in this file.

## [v1.0.0] - 2026-12-20

First public release of **Arca** — a modern Windows local app catalog, shortcut workbench, and geek utility hub built with pure Go + MyGo native UI (`CGO_ENABLED=0`, zero WebView).

### Added
- **Multi-Workspace Workbench**: Create/rename/delete workspaces in a collapsible left sidebar submenu (auto-promoted to header pills when collapsed). Includes an Omnibox (search or paste URL/path + Enter to add), file/folder drag-and-drop, grouped cards vs flat grid toggle, one-click open group, Morandi colored monogram fallback tiles, and a compact auto-detecting shortcut edit modal with collapsible advanced options.
- **Zero-Plugin Browser Bookmark Import**: Automatically discovers Chromium-family bookmark folders (`Edge`, `Chrome`, `Brave`, `Vivaldi`) directly from local `Bookmarks` JSON and imports any folder as a categorized workspace while preserving bookmark titles.
- **Enhanced Favicon Pipeline**: 3-tier favicon discovery (site `<link>` tags → root icons → public favicon aggregators) with a pure-Go 32/24-bit uncompressed BMP-in-ICO decoder and session auto-backfill.
- **Local Apps Catalog + `winget` Silent Upgrades**: Multi-source discovery (Win32 Registry, UWP/Store, custom portable folders) with async PNG icon caching, 3-group pure-icon toolbar, resizable columns, `sayit`-style tabbed detail drawer (`Info / Startup & schedule / Program details`), and silent `winget upgrade` detection & one-click updates.
- **Safe Geek Uninstaller**: Job Object uninstall tracking, leftover scanning with system-path protection whitelist, and Win32 Recycle Bin (`SHFileOperationW`) removal only.
- **Runtime Window & Tray Host**: Live running badges, one-click hide-to-tray, always-on-top pinning, global hotkeys (`Alt+Shift+A` / `Alt+Shift+H`), and automatic window/tray restore on exit.
- **NirSoft Geek Store (Metadata Only)**: 21 curated troubleshooting utilities with scenario/pinyin search, on-demand official `nirsoft.net` downloads, SHA-256 verification, Zip-Slip protection, and AV false-positive guidance.
- **6 Minimalist Themes & 4-Level Corner Radius**: Inspired by `Neinote_ReX` (`Light`, `Dark`, `Teal`, `Claude`, `Twilight`, `Sand`) with color-ring swatches, synchronized `None / Small / Medium / Large` corner radius (default: `Medium`), and full device model & CPU display in Settings.
- **Bilingual Support & Release Pipeline**: Full `zh-CN` / `en-US` UI, refreshed `README.md` / `README.en.md`, brand SVG wordmarks, and FlClash-style automated GitHub Release workflow.
