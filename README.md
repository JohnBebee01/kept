<p align="center">
  <img src="cmd/kept/assets/Icon-mac.png" width="96" height="96" alt="Kept icon">
</p>

<h1 align="center">Kept</h1>

<p align="center">
  A small, fast, native bookmark & version manager compatible with <a href="https://github.com/demon471/GistBookmarkSync">GistBookmarkSync</a>.
</p>

<p align="center">
  <a href="https://github.com/JohnBebee01/kept/releases/latest"><img src="https://img.shields.io/github/v/release/JohnBebee01/kept?label=release" alt="Latest release"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/JohnBebee01/kept" alt="Go version"></a>
  <img src="https://img.shields.io/badge/CGO-zero-2ea44f" alt="Zero CGO">
  <img src="https://img.shields.io/badge/platforms-macOS%20%7C%20iOS-0a84ff" alt="macOS and iOS">
  <a href="https://github.com/JohnBebee01/kept/actions"><img src="https://img.shields.io/github/actions/workflow/status/JohnBebee01/kept/build.yml?label=build" alt="Build status"></a>
</p>

<p align="center">
  Built with <a href="https://nsgo.dev">NSGo v0.7.0</a> · UI inspired by <a href="https://github.com/txchen/govault">GoVault</a>
</p>

---

## 下载与链接

- **最新版本下载**：[GitHub Releases](https://github.com/JohnBebee01/kept/releases/latest)（含 `macOS arm64 .dmg` 与 `iOS .ipa`）
- **自动构建流水线**：[GitHub Actions](https://github.com/JohnBebee01/kept/actions)
- **问题反馈**：[GitHub Issues](https://github.com/JohnBebee01/kept/issues)
- **设计文档**：[DESIGN.md](DESIGN.md)
- **相关项目**：[GoVault](https://github.com/txchen/govault) · [GistBookmarkSync](https://github.com/demon471/GistBookmarkSync) · [NSGo](https://github.com/nsgo-dev/nsgo)

---

## 核心特性

### 桌面端（macOS）
- **原生三栏界面**：参考 GoVault 的浅色 / 深色 / 跟随系统主题、彩色圆角分类徽章、可拖拽分栏、官方 `ui.Menu` / `ui.ContextMenu` 与 `ui.AlertDialog` 二次确认。
- **左右分栏 WebKit 预览收藏**：后台轻量监听 `ClipboardChangeCount`，通过 Toast 或全局热键 `⌘⇧B` 打开大窗 `WKWebView` 预览；未收藏链接自动展开右侧收藏面板（标题 + 常驻可搜索文件夹树）。
- **统一书签弹窗**：`新建书签`（`⌘N`）、`快速收藏` 与 `编辑` 共用同一弹窗，支持自动抓标题与重复链接提示。
- **应用内检查更新**：基于 NSGo `updater`，支持在 **设置 → 关于与更新** 或顶部菜单栏直接检查 `JohnBebee01/kept` 最新版本。

### 移动端（iOS）
- **原生 iOS Inset-Grouped 体验**：采用 `ui.TabShell`（Liquid Glass 浮岛底部 Tab 栏）、`base.Nav` 原生侧滑返回、无边框菜单选择、层叠 Spring 滑入 Sheet（编辑 / 移动 / 差异对比 / 全屏预览）与统一空状态。
- **Telegram 风格全屏网页预览**：支持主题跟随、手势前进/后退、底部浮岛工具栏与一键收藏。
- **多层级文件夹树**：防误触双热区设计（点名称进入/选中，点右侧圆钮展开/收起），计数右对齐。
- **版本历史左滑操作**：左滑展开紧凑图标按钮（对比 / 恢复 / 删除），破坏性确认统一走系统 ActionSheet。
- **启动自动读取剪贴板**：打开 App 自动读取剪贴板并弹窗提示「预览并收藏」，也可在「剪贴板收件箱 / 设置」手动触发。

### 跨端共享能力
- **GistBookmarkSync 双向兼容**：支持 **WebDAV**（`gist-bookmark-sync/bookmarks.json` + `versions/index.json` + `bookmark-N.json`）与 **GitHub Gist**，自动识别 `GZIP:`、原始 gzip 与明文 JSON，支持**随行同步**（主源推送后自动镜像至备用源）。
- **简洁统一的筛选模型**：已移除仅浏览器插件所需的隐藏域名过滤，双端统一使用 **`全部 / 仅域名 / 仅 IP`** 筛选。
- **Favicon 按域名缓存**：4 并发后台抓取 + 内存 LRU + 磁盘缓存，按域名独立刷新不闪烁。
- **重复与整理 / 失效检测**：支持完全重复分组去重、追踪参数净化、空目录清理、全部 IP 过滤与**按域名/按链接**双模式失效检测。
- **版本号随 Tag 自动同步**：应用内版本直接读取 `core.App().Version`，随打包 `-version` / Git Tag 自动更新。

---

## 开发与打包

```bash
# 运行核心单元测试
go test -v ./internal/keptcore/...

# 开发运行
go run ./cmd/kept

# 打包 macOS arm64 (.app + .dmg)
go tool nsgo build -target macos_arm64 ./cmd/kept

# 打包 iOS .ipa（需本机安装 Xcode；否则直接推 v* tag 由 GitHub Actions 云端打包）
go tool nsgo build -target ios -version 1.0.4 ./cmd/kept
```

### 通过 Git Tag 自动发版

```bash
git tag v1.0.4
git push origin v1.0.4
```

GitHub Actions（`macos-15`）会自动运行测试、编译 `Kept-v1.0.4-macos-arm64.dmg` 与 `Kept-v1.0.4-ios.ipa` 并发布到 [Releases](https://github.com/JohnBebee01/kept/releases)。

---

## 首次使用与隐私

1. 启动 `Kept` → 左侧 **设置** → 点击 **导入配置 JSON…**（兼容 `bookmark-sync-config.json`）。
2. 所有凭据仅保存在本机 `~/Library/Application Support/dev.local.kept/config.json`（权限 `0600`），**不会写入代码仓库**。
