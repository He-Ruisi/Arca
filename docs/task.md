# task.md — Arca 分阶段开发任务清单

> 执行规则：严格按顺序每次完成 1~2 个任务，通过 `CGO_ENABLED=0 go vet ./...` 与 `go test ./...` 后再勾选 `[x]`，并同步更新根目录 `todo.md`。

---

## Milestone v0.1：本地应用管理 + Geek 级安全卸载器（P0 底座）

### Sprint 0：数据库层、原生 UI 骨架与图标缓存
- [x] **T0.1 数据库层与自动化 Migration**
  - 引入纯 Go 驱动 `modernc.org/sqlite`（严禁 CGO），实现 `internal/store/db.go`，自动读取并执行 `docs/schema.sql`。
  - 实现基础 Repository 方法（`UpsertScannedApps`、`UpsertUserOverride`、`ListMergedApps`、`ManageScanSources`）并编写单元测试，验证“重新扫描绝不覆盖 `user_overrides` 用户自定义字段”。
- [x] **T0.2 保留并扩展 WinTray 原生界面骨架 (`internal/ui/`)**
  - 完整保留 WinTray 原有“程序管理 / 启动设置”页面与 `internal/ui/kit/` 组件库（列表、分栏、标签页、Solar 图标、主题配色与字体体系），延续其双栏/标签页原生交互风格。
  - 在统一视觉风格下扩展 Arca 本地应用管理视图：顶部搜索与来源/分类筛选栏、应用列表与详情操作区、信息编辑弹窗、自定义绿色目录管理弹窗及卸载残留确认原生弹窗。
- [x] **T0.3 原生异步图标缓存与懒加载**
  - 后台 Worker 异步提取图标并保存为本地 PNG 缓存（`%LocalAppData%\Arca\icons\<hash>.png`）。
  - 在 UI 层实现按需懒加载为 `*native.Bitmap`（`mygo/ui.Bitmap`）并做内存缓存，严禁在渲染帧中同步阻塞提取图标。

### Sprint 1：多源智能扫描与元数据引擎
- [x] **T1.1 实现 Windows 注册表三路径扫描 (`internal/win32/registry.go`)**
  - 声明 `//go:build windows` 并暴露纯 Go Interface。
  - 读取 `HKLM`（64 位）、`HKLM\WOW6432Node`（32 位）、`HKCU` 卸载项；过滤 `SystemComponent == 1`、无 `DisplayName` 及系统补丁项，提取完整字段与注册表路径并编写单元测试。
- [x] **T1.2 实现图标与 PE 元数据提取缓存 (`internal/win32/icon.go`, `pe.go`)**
  - 解析 `DisplayIcon`（正确处理带引号路径与 `app.exe,-101` 资源索引格式）并回退扫描 `InstallLocation` 主 exe。
  - 提取高清图标转 PNG 保存到图标缓存目录（已存在则跳过）；读取 `.exe` PE VersionInfo (`FileDescription`, `ProductName`, `FileVersion`)，后台异步估算缺失的目录体积。
- [x] **T1.3 实现自定义绿色目录扫描器与 UWP 扫描器**
  - `internal/scanner/portable.go`：递归扫描用户添加目录的 `.exe`，过滤 `unins*`/`setup*`/`update*`/`crashreporter*` 等噪音文件与系统目录。
  - `internal/scanner/uwp.go`：复用并扩展现有 `internal/shellapp` 发现能力（结合后台 `Get-AppxPackage` 补充包全名与版本信息）。
- [x] **T1.4 整合并发 `ScannerService` 并联调原生 UI**
  - 使用 Worker Pool 并发提取图标与元数据，异步刷新原生界面状态，实现“首次扫描 -> 展示真实电脑应用列表”。

### Sprint 2：启动管理与 Geek 级安全卸载器
- [x] **T2.1 实现 `LauncherService` 与极客快捷操作 (`internal/launcher/`)**
  - 一键启动（强制设置 `WorkingDir` 为 `.exe` 所在目录或用户自定义工作目录）、支持附加 `custom_args`、支持 UAC 管理员提权 (`ShellExecuteW("runas")`)、支持 UWP (`shellapp`) 启动。
  - 实现“打开文件所在位置”（Explorer 选中文件）与“直达注册表项”（写 `Regedit\LastKey` 并拉起 `regedit.exe`）。
  - 每次启动更新 `launch_count` 和 `last_launched_at`。
- [x] **T2.2 完善 `CatalogService` 搜索、排序与编辑能力 (`internal/service/`)**
  - 支持应用名、路径、**中文拼音首字母**实时模糊搜索；支持按最常使用/最近打开/名称/体积排序；打通收藏、隐藏、自定义编辑与扫描目录管理。
- [x] **T2.3 实现子进程树追踪卸载 (`internal/win32/jobobject.go`, `internal/uninstaller/`)**
  - 正确解析 `UninstallString`（引号/参数/MSI `/I` 转 `/X`），提权拉起卸载程序。
  - 用 Win32 **Job Object** 追踪卸载父子进程树，直至所有卸载子进程退出；同时支持 UWP `Remove-AppxPackage` 卸载。
- [x] **T2.4 实现保守式安全残留扫描 + 移入回收站**
  - 实现 `internal/win32/recyclebin.go`（调用 `SHFileOperationW` 将文件/目录安全移入回收站，严禁 `os.RemoveAll`）。
  - 实现带系统路径白名单保护的残留扫描器（检查 `InstallLocation`、`%AppData%`/`%LocalAppData%`/`%ProgramData%`、`HKCU/HKLM\Software`），返回置信度分级列表供原生弹窗勾选清理。
- [x] **T2.5 实现强制删除（Force Removal）与绿色软件移除**
  - 强制删除：检测并结束 `InstallLocation` 下关联进程 -> 移入回收站 -> 删除注册表卸载键。
  - 绿色软件：支持“仅从列表隐藏”或“将软件目录移入回收站”。

---

## Milestone v0.1.5：工作台（多工作区快捷启动中心）
- [x] **TW.1 工作区与快捷方式 SQLite 存储 (`docs/schema.sql`, `internal/store/workbench.go`)**
  - 新增 `workspaces` 与 `workbench_items`（`ON DELETE CASCADE`）表及默认工作区种子数据。
- [x] **TW.2 `WorkbenchService` 与异步图标/Favicon 缓存 (`internal/service/workbench.go`)**
  - 支持应用、网址、文件夹三类快捷方式，支持拼音首字母检索、网址 Favicon 异步抓取与一键从「本地应用」发送至工作台。
- [x] **TW.3 原生工作台界面 (`internal/ui/workbench_view_windows.go`)**
  - 左侧工作区边栏（新建/重命名/删除）+ 右侧按分类分组展示图标、名称与描述，点击直接打开。

---

## Milestone v0.2：运行态窗口与托盘托管（深度融合 WinTray 能力）
- [ ] **T3.1 实时运行状态探测与卸载前联动**
  - 后台枚举可见桌面窗口与进程，在应用列表/卡片显示“运行中”状态标记，新增「运行中」筛选视图；卸载前检测占用进程并支持一键关闭。
- [ ] **T3.2 复用并打通现有托盘托管与 Win11 托盘收纳 (`internal/tray/`, `internal/traybox/`, `internal/orchestrator/`)**
  - 打通任意运行中窗口一键收入系统托盘、点击托盘菜单切换显示/隐藏、Win11 托盘图标收纳、窗口置顶切换与多显示器原位恢复。
- [ ] **T3.3 规则引擎与全局热键**
  - 对接 `window_rules` 表，支持按进程/标题配置“启动自动隐藏”“点 X 最小化到托盘”；支持全局热键一键隐藏当前窗口/呼出主面板，兼容现有启动编排延迟与间隔配置。
- [ ] **T3.4 安全兜底与系统集成**
  - 复用并验证退出时强制恢复所有已隐藏窗口与托管图标（Exit Auto-Restore）、Mutex 单实例运行锁（`internal/ipc`）与可选开机自启（`internal/startup`）。

---

## Milestone v0.3：NirSoft 极客工具商店集成（NirStore）
- [ ] **T4.1 离线 NirSoft PAD 抓取与 AI 汉化生成脚本**
  - 编写独立 Go CLI 工具抓取 NirSoft 官方清单并生成带中文简介、场景标签、风险标记的 `nirsoft_catalog.json`（仓库绝不内嵌任何可执行文件）。
- [ ] **T4.2 极客库商店原生视图与中文场景搜索 (`internal/ui/`, `internal/nirsoft/`)**
  - 沿用 WinTray 原生组件风格新增「NirSoft 极客库」标签/视图，支持按故障场景搜索（如“蓝屏”“端口”“右键卡顿”）及风险标签展示。
- [ ] **T4.3 官方直链按需下载、解压、版本校验与生态打通**
  - 点击「获取」自动拉取 64 位/32 位 ZIP 解压至受管目录并写入 `nirsoft_installed` & `scanned_apps`，自动接入启动、收藏与 v0.2 托盘托管。
- [ ] **T4.4 杀软误报风控交互**
  - 敏感工具首次下载弹窗提示，提供一键复制受管目录路径以引导添加 Windows Defender 排除项。
