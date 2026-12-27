# Kept — 设计与功能架构文档

> 原生 macOS 书签与版本管理桌面客户端，视觉设计借鉴 [txchen/govault](https://github.com/txchen/govault)，同步协议完全兼容 [demon471/GistBookmarkSync](https://github.com/demon471/GistBookmarkSync)。

## 1. 产品命名与定位

- **应用名称**：`Kept`（对应 `GoVault` 命名风格：简洁、克制、原生书签保险库）
- **目录**：`/Users/johnbebee/program/kept`
- **技术栈**：原生 **`Go 1.27`** + **[NSGo v0.7.0](https://github.com/nsgo-dev/nsgo)**（零 CGO，macOS AppKit / Linux GTK4 / Windows Win32）
  - 直接使用 NSGo 原生 `core.WebView`（macOS 上底层即为内置 `WKWebView`）、`ClipboardChangeCount` / `ReadClipboard`、`desktop.RegisterHotKey`、`desktop.NewTray` 与 `desktop.SetTitleBar`。
  - 复用 GoVault 的核心架构思路：**UI 无关的 `internal/markcore` 核心库** + 响应式桌面壳 `cmd/kept/ui`。

## 2. UI 视觉设计（对标 GoVault `vault-light` / `vault-dark`）

采用 macOS 原生三栏布局（默认 `1120 × 700`，最小 `860 × 540`）：

1. **左栏：半透明侧边栏（Sidebar，宽 220–260px，可拖拽）**
   - 顶部留出 macOS 红黄绿交通灯区域，紧跟两个主项：
     - `全部书签`（蓝色圆角图标）
     - `收藏夹`（黄色星标圆角图标）
   - `分类` 分组（彩色圆角方形图标 + 右对齐等宽计数）：
     - `剪贴板收件箱`（靛青/青色，角标提示未收藏的新 URL）
     - `最近添加`（绿色）
     - `重复链接`（橙色，自动检测同 URL 重复书签）
     - `已隐藏域名`（灰色，对应配置中的 `hiddenHosts`）
   - `文件夹` 分组（带 `+` 新建按钮，支持层级折叠与拖拽移动书签）：
     - 显示同步树中的所有文件夹及书签数，支持右键重命名/新建子目录/删除
   - `工具` 分组：
     - `版本历史`（WebDAV 远端快照 + 本地快照 Diff 与恢复）
     - `同步日志`
   - 底部状态条（严格复刻 GoVault）：
     - 圆形用户/提供方徽章 + 当前模式（WebDAV / GitHub Gist）
     - 状态圆点：`● 已同步 2 分钟前` / 同步中动画 / 离线提示 / 错误高亮，点击即可跳转设置或触发同步

2. **中栏：书签列表栏（List，宽 280–340px，可拖拽）**
   - 顶部标题栏：当前视图名称 + 数量 + 前进/后退导航箭头
   - 搜索栏：圆角浅灰输入框 + 右侧 `⌘F` 提示胶囊 + 排序按钮（名称 A–Z / Z–A、最近添加、域名）
   - **智能剪贴板提示条**（仅当剪贴板存在未收藏 URL 时平滑浮现）：显示域名、URL 摘要，提供 `[预览]`（内置 WebKit）、`[一键收藏]`、`[忽略]`
   - 列表行（对标 GoVault 的高信息密度与克制层次）：
     - 左侧 32×32 圆角方形首字母徽章（按域名哈希分配 GoVault 同款饱和度色板）或站点图标
     - 标题（Semibold）+ 副标题（域名或路径）
     - 右侧轻量状态图标（星标、重复提示、隐藏标记）
     - 选中态：macOS 原生亮蓝（`#0A84FF` / `NSColor.controlAccentColor`）大圆角高亮底色，白字反显
     - 支持多选批量移动/删除、右键菜单（快速预览、收藏、复制 URL、在浏览器打开、编辑、移至文件夹、设为隐藏域名、删除）

3. **右栏：详情与内置 WebKit 预览区（Detail）**
   - 顶部工具栏：`同步`、`预览悬浮窗 (⌘P)`、`主蓝色 + 新建书签 (⌘N)`
   - 详情头部（复刻 GoVault Cloudflare 卡片）：
     - 56×56 圆角彩色首字母/图标徽章
     - 大号标题 + 元数据胶囊（`书签`、`所属文件夹`、`域名`、`隐藏域名`）
     - 右上角轻量操作按钮：`★` 收藏、`预览/收起`、复制链接、在浏览器打开、`编辑` 按钮
   - **分组圆角白/深灰卡片（Grouped Cards）**：
     - `网址与快捷操作`：完整 URL、协议/域名、一键复制、打开外部浏览器、加入/移出隐藏域名
     - `快速预览（内置 WebKit）`：可展开/折叠的嵌入式 `WKWebView` 卡片（带进度条、后退/前进、刷新、放大到独立 Quick Look 悬浮预览窗）
     - `备注`：仅本地保存的补充说明（不污染 `GistBookmarkSync` 兼容结构）
     - `元信息`：添加时间、更新时间、右下角红色 `删除书签`
   - 编辑态（`DetailEdit`）：对标 GoVault 编辑页，支持自动抓取网页 `<title>`、文件夹选择器（含就地新建文件夹）、重复 URL 实时提醒、未保存离开确认。

4. **外观模式**：跟随系统 / 浅色 / 深色（即时切换）。

## 3. 核心功能与交互设计

### 3.1 读取剪贴板（Clipboard Monitor）
- 通过 `NSPasteboard.general.changeCount` 轻量轮询（1 秒间隔，仅对比整型版本号，零内容拷贝开销）。
- 自动识别有效 `http://` / `https://` URL，忽略局域网无效片段或非 URL 文本；支持用户选择「自动忽略已存在的书签 URL」。
- 新 URL 会：
  1. 进入 `剪贴板收件箱` 并更新角标
  2. 在列表顶部显示非打断式提示条（可一键预览 / 收藏 / 忽略）
  3. 同步供菜单栏弹出窗与全局快捷键 `⌘⇧B` 预填

### 3.2 快速预览（内置 WKWebView）
- **双形态预览**：
  1. **内嵌预览**：详情页直接展开 `WKWebView` 卡片（记忆用户开关偏好）。
  2. **Quick Look 悬浮预览窗**（`Space` 或 `⌘P`）：类似 macOS 访达空格预览的无干扰浮动窗口，支持在预览网页时直接点「收藏到文件夹…」，避免来回切浏览器。
- 内置轻量浏览器控制：加载进度条、后退/前进、刷新、复制当前跳转后的 URL、在系统默认浏览器打开。
- 隐私与安全：默认使用独立非持久化选项可切换，禁用弹窗劫持，正确处理 TLS 错误提示。

### 3.3 快速收藏（多路径交互）
1. **全局快捷键 `⌘⇧B` / 菜单栏图标**：随时唤起轻量 GoVault 风格卡片，自动读取剪贴板 URL、后台抓取页面 `<title>`、根据**同域名已有书签所在文件夹**智能推荐目标目录，按 `Enter` 立即保存并显示可撤销 Toast。
2. **列表顶部剪贴板提示条**：看到新链接时，点 `收藏` 直接入库并给出「撤销 / 移动目录」轻提示。
3. **快速预览窗直收**：在 `WKWebView` 里确认内容值得收藏后，直接点击顶栏 `收藏` 保存当前页（自动取 `webView.title` 与 `webView.url`）。
4. **主窗口 `+ 新建书签` (`⌘N`)**：完整表单编辑，支持实时 URL 去重提示。
5. **拖拽整理**：书签行直接拖拽到左侧文件夹即可移动分类。

### 3.4 版本管理（Version Management）
完全兼容 `GistBookmarkSync` 的 WebDAV 版本协议：
- 主文件：`gist-bookmark-sync/bookmarks.json`
- 版本索引：`gist-bookmark-sync/versions/index.json`（保留最近 50 条）
- 版本快照：`gist-bookmark-sync/versions/bookmark-{seq}.json`（`GZIP:{base64}`）
- **增强能力**：
  - 远端版本时间线（seq、时间、书签数、与当前本地的差异摘要）
  - **可视化 Diff 视图**：对比任意版本与当前本地书签，清晰列出 `+ 新增`、`- 删除`、`↻ 移动`
  - **安全恢复**：恢复某版本前自动先保存一份本地回滚快照，再执行切换
  - **本地快照**：即使处于离线模式或使用 Gist 主同步，也可随时创建本地版本快照并对比/恢复
  - **删除远端版本**：同步更新 `versions/index.json`

### 3.5 同步协议兼容性（`GistBookmarkSync`）
- **配置导入**：一键导入 `bookmark-sync-config.json`（兼容 `syncProvider`、`githubToken`、`gistId`、`gistFileName`、`webdavUrl`、`webdavProtocol`、`webdavUsername`、`webdavPassword`、`syncIntervalMinutes`、`advancedBackup*`、`hiddenHosts`）。
- **压缩兼容**：
  - 写入：`GZIP:<base64(gzip(json))>`（与 `src/logic/compression.ts` 完全一致）
  - 读取：自动识别 `GZIP:` 前缀、原始 Gzip 二进制 (`0x1F 0x8B`)、明文 JSON
- **数据结构**：严格保持 `{ browser, version, createDate, bookmarks: SyncNode[] }`，确保浏览器扩展与 Kept 双向读写无损兼容。
- **合并策略**：`mergeNodeLists` 与扩展保持一致（URL 判重、同名文件夹递归合并），并额外提供「远端覆盖本地」和「本地推送覆盖远端」显式操作。
- **变更检测**：使用 `JSON(nodes)` 的 SHA-256 哈希，内容一致时跳过冗余上传（与扩展一致）。
- **定时同步**：支持配置 `syncIntervalMinutes` 自动拉取；修改本地书签后可按需防抖推送或手动 `⌘R`。
- **安全基线**：配置文件与凭据绝不硬编码进仓库，仅存放在 `~/Library/Application Support/Kept/config.json`（文件权限 `0600`）。

## 4. 快捷键矩阵

| 快捷键 | 作用域 | 动作 |
| --- | --- | --- |
| `⌘⇧B` | 全局 | 唤起/关闭快速收藏弹窗（自动读剪贴板） |
| `⌘F` | 主窗口 | 聚焦搜索栏 |
| `⌘N` | 主窗口 | 新建书签 |
| `⌘E` | 详情视图 | 编辑当前书签 |
| `⌘S` | 编辑视图 | 保存书签 |
| `⌘P` / `Space` | 列表/详情 | 打开/切换 Quick Look 内置 WebKit 悬浮预览 |
| `⌘R` | 主窗口 | 立即同步 |
| `⌘L` | 主窗口 | 立即复制选中书签链接 |
| `⌘↩` / `⌘O` | 列表/详情 | 在默认浏览器打开 |
| `⌘,` | 主窗口 | 打开设置 |
| `Esc` | 搜索/编辑/预览 | 逐级清除搜索、取消编辑或关闭预览 |
