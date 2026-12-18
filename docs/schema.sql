-- Arca Unified SQLite Schema (Compatible with v0.1, v0.2, v0.3)
-- Runtime Pragmas (execute on connection open):
-- PRAGMA journal_mode = WAL;
-- PRAGMA foreign_keys = ON;

-- 1. 扫描数据源配置表（内置源 + 用户自定义绿色软件目录）
CREATE TABLE IF NOT EXISTS scan_sources (
    id              TEXT PRIMARY KEY,              -- 如 'builtin_registry', 'builtin_uwp', 或 UUID
    source_type     TEXT NOT NULL,                 -- 'registry' | 'uwp' | 'portable_dir' | 'nirsoft_dir'
    name            TEXT NOT NULL,                 -- 展示名称，如 "D:\Tools 绿色软件"
    path            TEXT NOT NULL DEFAULT '',      -- 目录路径（portable_dir / nirsoft_dir 必填）
    recursive       INTEGER NOT NULL DEFAULT 1,    -- 是否递归扫描子目录 (0/1)
    max_depth       INTEGER NOT NULL DEFAULT 3,    -- 防止深层目录扫描卡死
    enabled         INTEGER NOT NULL DEFAULT 1,
    last_scanned_at DATETIME,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 预置内置扫描源
INSERT OR IGNORE INTO scan_sources (id, source_type, name, path, recursive, max_depth, enabled) VALUES
    ('builtin_registry', 'registry', '系统已安装程序 (注册表)', '', 0, 1, 1),
    ('builtin_uwp',      'uwp',      'Microsoft Store (UWP)',   '', 0, 1, 1);

-- 2. 应用分类表（左侧边栏分类）
CREATE TABLE IF NOT EXISTS categories (
    id          TEXT PRIMARY KEY,                  -- 如 'dev', 'system', 'network', 'media', 'other'
    name        TEXT NOT NULL,                     -- 中文名称
    icon        TEXT NOT NULL DEFAULT 'folder',    -- internal/ui/kit/icons 中的 Solar 图标键名
    sort_order  INTEGER NOT NULL DEFAULT 100,
    is_system   INTEGER NOT NULL DEFAULT 0,        -- 1=内置不可删, 0=用户自定义
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 预置默认分类
INSERT OR IGNORE INTO categories (id, name, icon, sort_order, is_system) VALUES
    ('ai',       'AI 与效率',  'sparkles',   10, 1),
    ('dev',      '开发工具',   'code',       20, 1),
    ('system',   '系统工具',   'settings',   30, 1),
    ('network',  '网络代理',   'globe',      40, 1),
    ('media',    '影音图像',   'play',       50, 1),
    ('office',   '办公文档',   'file-text',  60, 1),
    ('comm',     '社交通讯',   'message',    70, 1),
    ('games',    '游戏娱乐',   'gamepad',    80, 1),
    ('geek',     '极客运维',   'terminal',   90, 1),
    ('other',    '未分类',     'box',       999, 1);

-- 3. 机器扫描原始表（每次重新扫描可安全覆盖更新）
CREATE TABLE IF NOT EXISTS scanned_apps (
    app_id                 TEXT PRIMARY KEY,       -- SHA256(source_type + ":" + normalized_unique_key)
    source_type            TEXT NOT NULL,          -- 'registry' | 'uwp' | 'portable' | 'nirsoft'
    source_id              TEXT NOT NULL,          -- 关联 scan_sources.id
    raw_name               TEXT NOT NULL,
    publisher              TEXT NOT NULL DEFAULT '',
    version                TEXT NOT NULL DEFAULT '',
    description            TEXT NOT NULL DEFAULT '',
    exe_path               TEXT NOT NULL DEFAULT '', -- 主可执行文件路径（用于启动和提取图标）
    install_location       TEXT NOT NULL DEFAULT '', -- 安装根目录（用于卸载残留扫描和体积估算）
    working_dir            TEXT NOT NULL DEFAULT '', -- 默认工作目录
    icon_source            TEXT NOT NULL DEFAULT '', -- 原始 DisplayIcon 字符串或 exe 路径
    icon_cache_file        TEXT NOT NULL DEFAULT '', -- 本地缓存的 PNG 文件名，如 "<hash>.png"
    estimated_size_kb      INTEGER NOT NULL DEFAULT 0,
    install_date           TEXT NOT NULL DEFAULT '', -- YYYYMMDD 或 ISO 格式
    registry_key_path      TEXT NOT NULL DEFAULT '', -- 完整注册表路径（支持一键跳转 regedit）
    uninstall_string       TEXT NOT NULL DEFAULT '', -- 卸载命令
    quiet_uninstall_string TEXT NOT NULL DEFAULT '', -- 静默卸载命令
    uwp_package_full_name  TEXT NOT NULL DEFAULT '', -- UWP 包全名（用于 Remove-AppxPackage）
    uwp_app_user_model_id  TEXT NOT NULL DEFAULT '', -- UWP AppUserModelID（用于复用 internal/shellapp 启动）
    auto_category_id       TEXT NOT NULL DEFAULT 'other', -- 扫描器按关键词自动推断的分类
    is_missing             INTEGER NOT NULL DEFAULT 0, -- 1=上次扫描未发现（可能已被外部卸载）
    first_seen_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at           DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_scanned_apps_source ON scanned_apps(source_type, is_missing);
CREATE INDEX IF NOT EXISTS idx_scanned_apps_exe ON scanned_apps(exe_path);

-- 4. 用户自定义覆写表（严禁被扫描器覆盖！）
CREATE TABLE IF NOT EXISTS user_overrides (
    app_id             TEXT PRIMARY KEY,
    custom_name        TEXT,                       -- NULL 表示回退使用 raw_name
    custom_description TEXT,                       -- NULL 表示回退使用 description
    category_id        TEXT,                       -- NULL 表示回退使用 auto_category_id
    custom_args        TEXT NOT NULL DEFAULT '',   -- 自定义启动命令行参数
    custom_working_dir TEXT NOT NULL DEFAULT '',   -- 自定义工作目录（兼容 WinTray 既有配置）
    run_as_admin       INTEGER NOT NULL DEFAULT 0, -- 1=默认以管理员身份启动
    is_favorite        INTEGER NOT NULL DEFAULT 0,
    is_hidden          INTEGER NOT NULL DEFAULT 0, -- 1=用户手动隐藏/忽略
    launch_count       INTEGER NOT NULL DEFAULT 0,
    last_launched_at   DATETIME,
    updated_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5. (v0.2 预留) WinTray 风格运行态窗口托管规则表
CREATE TABLE IF NOT EXISTS window_rules (
    id                 TEXT PRIMARY KEY,
    app_id             TEXT,                       -- 可选关联本地应用（也可针对任意外部进程生效）
    name               TEXT NOT NULL DEFAULT '',
    match_process      TEXT NOT NULL DEFAULT '',   -- 进程名匹配，如 'notepad.exe'
    match_title_regex  TEXT NOT NULL DEFAULT '',   -- 窗口标题正则匹配
    auto_hide_on_start INTEGER NOT NULL DEFAULT 0, -- 启动时自动收入托盘
    minimize_on_close  INTEGER NOT NULL DEFAULT 0, -- 点击 X 时最小化到托盘而非退出
    always_on_top      INTEGER NOT NULL DEFAULT 0, -- 默认置顶
    hotkey             TEXT NOT NULL DEFAULT '',   -- 独立快捷键，如 'Ctrl+Shift+1'
    enabled            INTEGER NOT NULL DEFAULT 1,
    created_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_window_rules_process ON window_rules(match_process);

-- 6. (v0.3 预留) NirSoft 本地已安装工具记录表
CREATE TABLE IF NOT EXISTS nirsoft_installed (
    tool_slug         TEXT PRIMARY KEY,            -- 如 'currports', 'bluescreenview'
    app_id            TEXT NOT NULL,               -- 关联 scanned_apps.app_id
    installed_version TEXT NOT NULL,
    arch              TEXT NOT NULL DEFAULT 'x64', -- 'x64' | 'x86'
    install_dir       TEXT NOT NULL,
    exe_path          TEXT NOT NULL,
    sha256            TEXT NOT NULL DEFAULT '',
    is_av_sensitive   INTEGER NOT NULL DEFAULT 0,  -- 1=密码/取证类易误报工具
    installed_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7. 全局应用设置表 (KV)
CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8. 合并视图：供原生 UI 展示与查询（用户覆写优先于机器扫描）
CREATE VIEW IF NOT EXISTS v_apps_merged AS
SELECT
    s.app_id,
    s.source_type,
    s.source_id,
    COALESCE(NULLIF(u.custom_name, ''), s.raw_name) AS display_name,
    s.raw_name,
    s.publisher,
    s.version,
    COALESCE(NULLIF(u.custom_description, ''), s.description) AS display_description,
    COALESCE(NULLIF(u.category_id, ''), s.auto_category_id, 'other') AS category_id,
    s.exe_path,
    s.install_location,
    s.working_dir,
    COALESCE(NULLIF(u.custom_working_dir, ''), s.working_dir) AS effective_working_dir,
    s.icon_cache_file,
    s.estimated_size_kb,
    s.install_date,
    s.registry_key_path,
    s.uninstall_string,
    s.quiet_uninstall_string,
    s.uwp_package_full_name,
    s.uwp_app_user_model_id,
    COALESCE(u.custom_args, '') AS custom_args,
    COALESCE(u.run_as_admin, 0) AS run_as_admin,
    COALESCE(u.is_favorite, 0) AS is_favorite,
    COALESCE(u.is_hidden, 0) AS is_hidden,
    COALESCE(u.launch_count, 0) AS launch_count,
    u.last_launched_at,
    s.is_missing
FROM scanned_apps s
LEFT JOIN user_overrides u ON s.app_id = u.app_id
WHERE s.is_missing = 0;

-- 9. 工作台工作区表（支持建立多工作区）
CREATE TABLE IF NOT EXISTS workspaces (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 100,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT OR IGNORE INTO workspaces (id, name, sort_order) VALUES
    ('default', '默认工作区', 10);

-- 10. 工作台快捷方式条目表（应用 / 网址 / 文件夹）
CREATE TABLE IF NOT EXISTS workbench_items (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    category        TEXT NOT NULL DEFAULT '常用',
    item_type       TEXT NOT NULL,                 -- 'app' | 'url' | 'folder'
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    target          TEXT NOT NULL,
    args            TEXT NOT NULL DEFAULT '',
    working_dir     TEXT NOT NULL DEFAULT '',
    app_id          TEXT NOT NULL DEFAULT '',
    icon_cache_file TEXT NOT NULL DEFAULT '',
    run_as_admin    INTEGER NOT NULL DEFAULT 0,
    sort_order      INTEGER NOT NULL DEFAULT 100,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_workbench_items_ws ON workbench_items(workspace_id, category, sort_order);
