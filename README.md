<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/arca-wordmark-light.svg">
  <img src="docs/brand/arca-wordmark.svg" width="300" alt="Arca">
</picture>

# Arca

**现代 Windows 本地应用、快捷工作台与极客工具中心。**

*Windows 10 / 11 · x64 · 纯 Go + MyGo 原生绘制 · 零 WebView · 零 CGO*

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/github/v/release/He-Ruisi/Arca?style=flat-square&color=18181b&label=Release" alt="Latest Release"></a>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><img src="https://img.shields.io/badge/Platform-Windows%2010%20%2F%2011%20x64-0d9488?style=flat-square" alt="Platform"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-Pure%20Go%20%7C%20CGO%3D0-00ADD8?style=flat-square" alt="Pure Go"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/He-Ruisi/Arca?style=flat-square&color=64748b" alt="License"></a>
</p>

<p>
  <a href="https://github.com/He-Ruisi/Arca/releases/latest"><strong>⬇️ 下载最新正式版</strong></a> &nbsp;·&nbsp;
  <a href="https://github.com/He-Ruisi/Arca/issues">反馈问题</a> &nbsp;·&nbsp;
  <a href="docs/PRD.md">产品需求</a> &nbsp;·&nbsp;
  <a href="docs/task.md">开发进度</a>
</p>

<p>
  <strong>简体中文</strong> &nbsp;|&nbsp; <a href="README.en.md">English</a>
</p>

</div>

> [!IMPORTANT]
> **💖 喜欢 Arca？点个 Star 就是最好的支持！**
> Arca 坚持 **100% 免费开源、无广告、零弹窗、零浏览器内核**。基于开源项目 WinTray 演进而来，全面采用 **纯 Go + MyGo 原生即时模式绘制** 与纯 Go SQLite（`modernc.org/sqlite`）。如果它让你的 Windows 桌面更清爽、更高效，欢迎点亮 Star！

---

## ✨ 核心亮点

- **⚡ 纯 Go + MyGo 原生绘制**：无 React、无 TypeScript、无 Electron、无 WebView2，`CGO_ENABLED=0` 单文件直出；针对 Windows 11 自动启用脏矩形 CPU 渲染策略，轻巧流畅、常驻低占用。
- **🗂️ 多工作区工作台 + 免插件书签导入**：支持创建多个工作区（侧栏二级菜单展开，折叠后自动抬升至顶栏），统一收纳应用、网址与文件夹；内置 Omnibox（搜索/粘贴网址或路径回车即添）、文件/文件夹拖放解析、**直读 Edge / Chrome / Brave / Vivaldi 书签文件夹一键转工作区**、三级 Favicon 抓取 + 32/24 位 BMP-in-ICO 纯 Go 解码，以及莫兰迪色首字母兜底底座。
- **📦 本地应用中心 + `winget` 一键升级**：聚合注册表安装版、Microsoft Store（UWP）与自定义绿色软件目录，异步提取缓存图标；全列可拖拽调整宽度、分组纯图标工具栏，内嵌 `sayit` 式分栏详情抽屉（`详情 / 启动与计划 / 程序信息`）；后台静默调用系统 **`winget upgrade`** 自动检测可更新版本并支持一键静默升级。
- **🛡️ 极客级安全卸载**：全程拒绝永久删除——卸载残留与绿色软件移除一律调用 Win32 回收站 API（`SHFileOperationW`）移入回收站，并内置系统核心路径保护黑名单与二次确认弹窗。
- **🪟 窗口/托盘运行时托管 & 全局热键**：实时标识运行中应用，支持一键收入托盘、窗口置顶/取消置顶、关闭进程；内置全局快捷键 `Alt+Shift+A`（呼出/隐藏 Arca）与 `Alt+Shift+H`（隐藏当前前台窗口到托盘），退出时自动恢复所有隐藏窗口与收纳托盘图标。
- **🧰 NirSoft 极客库（纯元数据清单）**：不打包任何第三方可执行文件，内置 21 款高频排障工具元数据，支持按**中文故障场景**（如看端口、蓝屏、右键卡顿）与拼音搜索，按需从 `nirsoft.net` 官网下载解压（含 SHA-256 校验与 Zip-Slip 防护），高敏感工具自带杀软误报提醒与受管目录复制。
- **🎨 6 套现代极简配色 + 4 档圆角程度**：内置 `清爽白`、`沉浸黑`、`薄荷青`、`暖杏色`、`暮光紫`、`暖砂金` 6 套配色与 `直角 / 微圆 / 标准 / 大圆` 4 档圆角联动（默认**标准**），设置页顶部完整展示当前设备型号与 CPU 信息。

---

## 🧩 核心功能

| 模块 | 能力说明 |
| :--- | :--- |
| **🚀 工作台** | 多工作区管理、分组卡片与全平铺视图一键切换、Omnibox 搜索/快添、文件拖放、一键打开整组、**免插件导入浏览器书签文件夹**、保留书签原始标题与手动刷新图标、编辑弹窗自动识别类型与折叠高级设置。 |
| **📦 本地应用** | 多源扫描（Win32 / UWP / 绿色目录）、拼音搜索、三组纯图标工具栏、全列可拖拽调整宽度、**`winget` 更新检测与一键静默升级**、内嵌启动编排与时间计划分栏、提权运行、直达注册表、回收站安全卸载与残留扫描。 |
| **🧰 极客库** | 21 款精选 NirSoft 系统排障工具（纯元数据清单），中文故障场景搜索、按需官方下载解压、SHA-256 与 Zip-Slip 安全防护、杀软误报前置提示。 |
| **🪟 托盘与启动编排** | 继承 WinTray 成熟的开机自启、延迟/间隔编排、计划任务、微信/QQ 登录等待与托盘图标收纳桥接能力，程序退出自动兜底恢复隐藏窗口与托盘图标。 |
| **🎨 主题与设置** | 6 套极简配色圆形色环（选中展开名称）、4 档圆角联动（外框 / 面板 / 控件同步变化）、中英双语切换、全局快捷键速查、日志与重置数据入口。 |

---

## 🚀 快速开始

### 环境与本地运行

```powershell
# 1. 开发热运行（自动构建并启动）
task dev

# 2. 编译无黑窗发布版（输出至 dist/Arca.exe）
task build

# 3. 启动已构建的应用
task run
```

也可以直接双击运行 `dist/Arca.exe`。首次启动后可通过系统托盘图标或全局快捷键 **`Alt + Shift + A`** 随时呼出/隐藏主窗口。

### 全局快捷键

| 快捷键 | 功能 |
| :--- | :--- |
| `Alt + Shift + A` | 呼出或隐藏 Arca 主窗口 |
| `Alt + Shift + H` | 将当前前台窗口快速隐藏到系统托盘 |

---

## 🏗️ 技术架构与源码构建

Arca 坚持 **纯 Go + 原生 UI、零 WebView、零 CGO** 架构：

- **主程序与 UI 层**：`Go` + `github.com/egoist/mygo`（`mygo/ui` 原生即时模式 UI）+ `internal/ui/kit`
- **本地持久化**：`modernc.org/sqlite`（纯 Go SQLite，机器态 `scanned_apps` 与用户态 `user_overrides` 严格分离）
- **Win32 底层隔离**：`internal/win32/`（注册表扫描、图标 PNG 缓存、PE 解析、回收站、`winget` 静默调用、窗口控制、硬件信息读取）
- **独立辅助组件**：`native/traybridge/`（Win11 托盘收纳独立构建，不通过 CGO 链接进 Go 主程序）

```powershell
# 静态检查
$env:CGO_ENABLED='0'
go vet ./...

# 运行核心单元测试
$env:CGO_ENABLED='0'
go test -count=1 ./internal/win32 ./internal/service ./internal/store ./internal/config ./internal/i18n ./internal/nirsoft ./internal/ui
```

---

## ⚖️ 安全护栏、许可与反馈

- **安全原则**：严禁永久删除用户文件（统一走 Windows 回收站）；内置系统根目录保护白名单；不内置任何第三方闭源或敏感工具二进制。
- **开源许可**：详情见 [LICENSE](LICENSE)。
- **问题反馈**：欢迎在 [GitHub Issues](https://github.com/He-Ruisi/Arca/issues) 提交建议或缺陷报告，附上 **Arca 版本、Windows 版本、复现步骤与截图**。
