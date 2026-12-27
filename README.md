<p align="center">
  <img src="cmd/kept/assets/Icon.png" width="96" height="96" alt="Kept icon">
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

- **原生三栏界面**：参考 GoVault 的浅色 / 深色 / 跟随系统主题、彩色圆角分类徽章、可拖拽分栏、官方 `ui.Menu` / `ui.ContextMenu` 与 `ui.AlertDialog` 二次确认。
- **GistBookmarkSync 双向兼容**：支持 **WebDAV**（`gist-bookmark-sync/bookmarks.json` + `versions/index.json` + `bookmark-N.json`）与 **GitHub Gist**，自动识别 `GZIP:`、原始 gzip 与明文 JSON，支持**随行同步**（主源推送后自动镜像至备用源）。
- **剪贴板 → 内置 WebKit 预览 → 确认收藏**：后台轻量监听 `ClipboardChangeCount`，通过 Toast 或全局热键 `⌘⇧B` 直接打开大窗 `WKWebView` 预览，确认后一键入库。
- **统一书签弹窗**：`新建书签`（`⌘N`）、`快速收藏` 与 `编辑` 共用同一弹窗，内置零闪烁可搜索层级树文件夹选择器、自动抓标题与重复链接提示。
- **Favicon 按域名缓存**：4 并发后台抓取 + 内存 LRU + 磁盘缓存，按域名独立刷新不闪烁。
- **重复与整理 / 失效检测**：支持完全重复分组去重、追踪参数净化、空目录清理、全部 IP 过滤与**按域名/按链接**双模式失效检测。
- **应用内检查更新**：基于 NSGo `updater`，支持在 **设置 → 关于与更新** 或顶部菜单栏直接检查 `JohnBebee01/kept` 最新版本。

---

## 开发与打包

```bash
# 运行核心单元测试
go test -v ./internal/keptcore/...

# 开发运行
go run ./cmd/kept

# 打包 macOS arm64 (.app + .dmg)
go tool nsgo build -target macos_arm64 ./cmd/kept

# 打包 iOS .ipa（本地需安装 Xcode；否则直接推 v* tag 由 GitHub Actions 云端打包）
./scripts/build-ipa.sh
```

### 通过 Git Tag 自动发版

```bash
git tag v1.0.1
git push origin v1.0.1
```

GitHub Actions（`macos-15`）会自动运行测试、编译 `Kept-v1.0.1-macos-arm64.dmg` 与 `Kept-v1.0.1-ios.ipa` 并发布到 [Releases](https://github.com/JohnBebee01/kept/releases)。

---

## 首次使用与隐私

1. 启动 `Kept` → 左侧 **设置** → 点击 **导入配置 JSON…**（兼容 `bookmark-sync-config.json`）。
2. 所有凭据仅保存在本机 `~/Library/Application Support/dev.local.kept/config.json`（权限 `0600`），**不会写入代码仓库**。
