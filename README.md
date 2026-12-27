# Kept

原生跨平台书签与版本管理桌面客户端，基于 **Go 1.27 + [NSGo v0.7.0](https://github.com/nsgo-dev/nsgo)** 构建（零 CGO）。UI 视觉与架构直接参考 [txchen/govault](https://github.com/txchen/govault)，同步与版本协议完全兼容 [demon471/GistBookmarkSync](https://github.com/demon471/GistBookmarkSync)。

## 快速开始

```bash
# 运行核心单元测试（压缩、合并、Diff、Mock WebDAV、配置校验）
go test -v ./internal/markcore/...

# 开发模式运行
go run ./cmd/kept

# 使用 NSGo 打包原生 macOS .app
go tool nsgo build -target macos_arm64 ./cmd/kept

# 打包 iOS .ipa（需先安装 Xcode 以提供 iphoneos SDK）
./scripts/build-ipa.sh
```

## 首次使用

1. 启动 Kept → 左侧栏点击「设置」。
2. 点击「导入配置 JSON…」（若 `~/Downloads/bookmark-sync-config.json` 存在，可直接点击「从下载目录导入」）。
3. 点击「测试连接」→「立即拉取」。

> 同步凭据仅保存在本机应用数据目录 `config.json`（权限 `0600`），绝不写入源码仓库。

## 核心功能

- **GoVault 同款三栏原生 UI**：精确复刻 `gv-sidebar` / `gv-list` / `gv-canvas` / `gv-card` 配色体系、深浅色切换、彩色圆角分类图标、首字母徽章与可拖拽分栏。
- **内置 WebKit 预览（`core.WebView`）**：详情页内嵌预览 + 独立大窗预览（`⌘P`），支持前进/后退/刷新/复制/默认浏览器打开，大窗预览中可一键「收藏此页」。
- **剪贴板监听与快速收藏**：轻量监听 `ClipboardChangeCount`、后台抓网页 `<title>`、按同域名智能推荐目标文件夹，支持全局热键 **`⌘⇧B`**、菜单栏图标、列表提示条和撤销 Toast。
- **版本管理与 Diff**：兼容 WebDAV `gist-bookmark-sync/versions/index.json` 和 `bookmark-N.json`，同时提供本地安全快照、可视化 `+ / - / ↻` 差异对比与恢复前自动备份。
- **GistBookmarkSync 双向兼容**：自动识别 `GZIP:<base64>`、原始 gzip (`0x1F 0x8B`) 与明文 JSON，SHA-256 哈希去重跳过无变更上传。
