<div align="center">
  <img src="internal/branding/assets/logo.png" alt="Arca 标志" width="88">
  <h1>Arca</h1>
  <p>基于 WinTray 演进的轻量级原生 Windows 本地应用商店与极客工具中心。</p>
  <p>
    <img src="https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4" alt="Windows 10 和 11">
    <img src="https://img.shields.io/badge/Go-Pure%20Go%20%2B%20MyGo-00ADD8" alt="Pure Go + MyGo">
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-238636" alt="MIT 许可证"></a>
  </p>
  <p>简体中文 · <a href="README.en.md">English (上游 WinTray 说明)</a></p>
</div>

## 项目说明

**Arca** 基于开源项目 [WinTray](https://github.com/OUBIGFA/WinTray) 的纯 Go 原生框架演进，沿用 **Go + MyGo 原生绘制**技术栈（零 React、零 WebView），致力于将日常软件管理与极客工具集于一身：

1. **统一本地应用商店**：像逛应用商店一样管理注册表已安装程序、Microsoft Store (UWP) 应用，以及散落在硬盘各处的绿色便携 `.exe`。
2. **Geek 级安全卸载器**：对标 Geek Uninstaller，支持卸载子进程树追踪、保守式残留扫描、一键强力清理，以及全流程“移入回收站”防误删保护。
3. **运行态窗口与托盘托管**：完整继承 WinTray 的核心能力——支持程序启动编排、运行状态识别、窗口一键收入系统托盘、Win11 托盘图标收纳，以及程序退出时自动恢复所有隐藏窗口。
4. **NirSoft 极客工具商店**：采用 Scoop 式纯元数据清单与官方直链按需下载，结合中文故障排查场景检索与杀软误报引导提示。

## 技术栈亮点

- **100% 纯 Go 原生界面**：直接基于 `github.com/egoist/mygo`（`mygo/ui`）与自建 `internal/ui/kit` 组件库绘制，彻底告别浏览器套壳，启动迅速、内存占用低。
- **纯 Go 构建（`CGO_ENABLED=0`）**：Go 主程序零 CGO 依赖，计划采用纯 Go SQLite 驱动 `modernc.org/sqlite` 持久化数据。
- **数据分离与安全护栏**：机器扫描态与用户自定义配置分表保存，重扫不丢失重命名/分类/收藏；文件清理一律通过 Win32 回收站 API 移入回收站，并内置系统目录防误删黑名单。

## 开发路线图（Roadmap）

- **Milestone v0.1 — 本地应用商店 + Geek 安全卸载器**：注册表 / UWP / 绿色软件多源扫描、异步图标缓存、卡片启动与右键管理、Job Object 卸载追踪与回收站残留清理。
- **Milestone v0.2 — 运行态窗口与托盘托管融合**：复用并整合 WinTray 的窗口托管、托盘收纳与启动规则，提供卡片运行状态指示与退出自动恢复兜底。
- **Milestone v0.3 — NirSoft 极客工具商店**：引入纯元数据清单索引、中文场景搜索、按需直链下载解压与杀软风控提示。

> 详细需求请参见 [docs/PRD.md](docs/PRD.md)，开发与架构规范请参见 [AGENTS.md](AGENTS.md)。

## 开发与构建

在 Windows 环境下，使用纯 Go 模式编译并运行基础测试：

```powershell
$env:CGO_ENABLED = '0'
go build ./cmd/wintray
go test ./...
```

如需构建 Windows 11 托盘图标收纳所需的独立原生辅助组件（`native/traybridge`），请参阅 [build/README.md](build/README.md) 与 [native/README.md](native/README.md)。

## 来源与许可

- 本项目基于 [WinTray](https://github.com/OUBIGFA/WinTray) 开源代码演进，遵循 [MIT 许可证](LICENSE)。
- 界面线性图标来源于 480 Design 设计的 Solar 图标集，遵循 CC BY 4.0 协议（[internal/ui/icons/LICENSE.solar](internal/ui/icons/LICENSE.solar)）。
