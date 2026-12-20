<div align="center">

<img src="docs/brand/arca-logo.png" width="88" alt="Arca">

# Arca

**现代 Windows 本地应用、快捷工作台与极客工具中心**

*Windows 10 / 11 · x64 & ARM64 · 纯 Go + MyGo 原生绘制 · 零 WebView · 零 CGO*

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/github/v/release/He-Ruisi/Arca?style=flat-square&color=18181b&label=Release" alt="Latest Release"></a>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/badge/Platform-Windows%2010%20%2F%2011-0d9488?style=flat-square" alt="Platform"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-Pure%20Go%20%7C%20CGO%3D0-00ADD8?style=flat-square" alt="Pure Go"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/He-Ruisi/Arca?style=flat-square&color=64748b" alt="License"></a>
</p>

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><strong>下载最新正式版</strong></a> &nbsp;·&nbsp;
  <a href="CHANGELOG.md">更新日志</a> &nbsp;·&nbsp;
  <a href="https://github.com/He-Ruisi/Arca/issues">反馈问题</a>
</p>

<p>
  <strong>简体中文</strong> &nbsp;|&nbsp; <a href="README.en.md">English</a>
</p>

</div>

---

## <img src="https://api.iconify.design/lucide/sparkles.svg?color=%2364748b" width="18" height="18" align="absmiddle"> 核心亮点

- **纯 Go + MyGo 原生绘制**：无 React、无 Electron、无 WebView2，`CGO_ENABLED=0` 单文件直出，常驻低占用。
- **多工作区工作台 + 免插件书签导入**：统一收纳应用、网址与文件夹；支持 Omnibox 快添、拖放解析、直读 Edge / Chrome / Brave / Vivaldi 书签文件夹一键转工作区，以及三级 Favicon 抓取与莫兰迪色首字母底座。
- **本地应用中心 + `winget` 一键升级**：聚合注册表、UWP 与绿色目录；三组纯图标工具栏、全列可调宽、内嵌 `sayit` 式分栏详情抽屉，并支持 `winget upgrade` 更新检测与静默升级。
- **安全回收站卸载**：卸载残留与绿色软件移除一律调用 `SHFileOperationW` 移入回收站，内置系统路径保护黑名单与二次确认。
- **窗口/托盘托管与全局热键**：支持收入托盘、窗口置顶、全局快捷键（`Alt+Shift+A` / `Alt+Shift+H`），退出自动恢复全部隐藏窗口与托盘图标。
- **NirSoft 极客库（纯元数据）**：内置 21 款排障工具元数据，按中文故障场景搜索，按需从官网下载解压，含 SHA-256 校验与杀软误报提醒。
- **6 套极简配色 + 4 档圆角**：`清爽白 / 沉浸黑 / 薄荷青 / 暖杏色 / 暮光紫 / 暖砂金`，搭配 `直角 / 微圆 / 标准 / 大圆` 联动圆角（默认标准）。

---

## <img src="https://api.iconify.design/lucide/layout-grid.svg?color=%2364748b" width="18" height="18" align="absmiddle"> 功能模块

| 模块 | 能力说明 |
| :--- | :--- |
| <img src="https://api.iconify.design/lucide/rocket.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **工作台** | 多工作区、分组卡片/平铺切换、Omnibox 搜索与快添、文件拖放、一键打开整组、免插件书签导入、刷新图标、自动识别编辑弹窗。 |
| <img src="https://api.iconify.design/lucide/package.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **本地应用** | Win32 / UWP / 绿色目录扫描、拼音搜索、全列可拖拽调宽、`winget` 升级检测、启动计划分栏、提权运行、直达注册表、安全卸载。 |
| <img src="https://api.iconify.design/lucide/wrench.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **极客库** | 21 款 NirSoft 排障工具元数据清单，中文场景搜索、官网按需下载、SHA-256 与 Zip-Slip 防护、杀软误报提示。 |
| <img src="https://api.iconify.design/lucide/app-window.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **托盘托管** | 开机自启编排、延迟/间隔、计划任务、微信/QQ 登录等待、Win11 托盘收纳桥接与退出自动恢复。 |
| <img src="https://api.iconify.design/lucide/palette.svg?color=%2364748b" width="14" height="14" align="absmiddle"> **主题设置** | 6 套配色圆形色环（选中展开名称）、4 档圆角联动、中英双语、设备信息展示、快捷键速查、日志与重置。 |

---

## <img src="https://api.iconify.design/lucide/terminal.svg?color=%2364748b" width="18" height="18" align="absmiddle"> 快速开始

```powershell
# 开发运行
task dev

# 编译发布版（dist/Arca.exe）
task build

# 启动已构建程序
task run
```

| 快捷键 | 功能 |
| :--- | :--- |
| `Alt + Shift + A` | 呼出或隐藏 Arca 主窗口 |
| `Alt + Shift + H` | 隐藏当前前台窗口到托盘 |

---

## <img src="https://api.iconify.design/lucide/monitor.svg?color=%2364748b" width="18" height="18" align="absmiddle"> 平台支持与构建

- **Windows 10 / 11（x64 & ARM64）**：完整支持（安装版与便携版）。
- **macOS（Apple Silicon & Intel）**：*Coming Soon*（后续规划原生 `darwin` 适配层）。

```powershell
$env:CGO_ENABLED='0'
go vet ./...
go test -count=1 ./internal/config ./internal/i18n ./internal/win32 ./internal/service ./internal/store ./internal/nirsoft
```

---

## <img src="https://api.iconify.design/lucide/heart.svg?color=%2364748b" width="18" height="18" align="absmiddle"> 致谢

- [OUBIGFA/WinTray](https://github.com/OUBIGFA/WinTray) — 本项目基于 WinTray 的托盘托管、启动编排与原生 UI 基础演进而来。
- [egoist/mygo](https://github.com/egoist/mygo) — 提供轻量、高性能的纯 Go 原生界面框架支持。

---

## <img src="https://api.iconify.design/lucide/shield-check.svg?color=%2364748b" width="18" height="18" align="absmiddle"> 许可与反馈

- **安全原则**：不永久删除用户文件（统一走回收站）；不内置任何第三方可执行文件。
- **开源许可**：[LICENSE](LICENSE)
- **问题反馈**：[GitHub Issues](https://github.com/He-Ruisi/Arca/issues)
