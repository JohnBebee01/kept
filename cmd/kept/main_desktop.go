//go:build !ios

package main

import (
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/updater"
	mvui "kept/cmd/kept/ui"
)

//go:embed assets/Icon.png
var appIconPNG []byte

//go:embed assets/TrayTemplate.png
var trayTemplatePNG []byte

type DesktopShell struct {
	scope       *core.Scope
	model       *mvui.AppModel
	mainWin     *desktop.Window
	windowScope *core.Scope
	trayScope   *core.Scope
	tray        *desktop.Tray
}

func main() {
	nsgo.Run(func(app *core.Scope) {
		newDesktopShell(app)
	}, nsgo.WindowSize(1140, 720))
}

func newDesktopShell(app *core.Scope) *DesktopShell {
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	dataDir := app.DataDir()
	if dataDir == "" {
		home, _ := os.UserHomeDir()
		dataDir = filepath.Join(home, "Library", "Application Support", "Kept")
	}
	_ = os.MkdirAll(dataDir, 0o700)
	migrateLegacyData(dataDir)

	model := mvui.NewAppModel(app, dataDir)
	shell := &DesktopShell{
		scope: app,
		model: model,
	}
	model.OnOpenWindow = shell.OpenMainWindow
	model.OnToggleTray = shell.SetTrayVisible
	desktop.OnReopen(app, shell.OpenMainWindow)

	shell.OpenMainWindow()
	if model.Metadata.Get().ShowTrayIcon {
		shell.SetTrayVisible(true)
	}
	return shell
}

func migrateLegacyData(targetDir string) {
	if _, err := os.Stat(filepath.Join(targetDir, "bookmarks.json")); err == nil {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	legacyDir := filepath.Join(home, "Library", "Application Support", "dev.local.markvault")
	if legacyDir == targetDir {
		return
	}
	if _, err := os.Stat(legacyDir); err != nil {
		return
	}
	for _, name := range []string{"config.json", "bookmarks.json", "metadata.json"} {
		copyFileIfMissing(filepath.Join(legacyDir, name), filepath.Join(targetDir, name))
	}
}

func copyFileIfMissing(src, dst string) {
	if _, err := os.Stat(dst); err == nil {
		return
	}
	in, err := os.Open(src)
	if err != nil {
		return
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return
	}
	defer func() { _ = out.Close() }()
	_, _ = io.Copy(out, in)
}

func (s *DesktopShell) OpenMainWindow() {
	if s.mainWin != nil {
		s.mainWin.Focus()
		return
	}
	s.mainWin = desktop.OpenWindow(s.scope, desktop.WindowOptions{
		Title:  "Kept",
		Key:    "main",
		Width:  1140,
		Height: 720,
		Constraints: desktop.WindowConstraints{
			MinWidth:  860,
			MinHeight: 540,
		},
	}, func(cx *core.Scope) core.Node {
		s.windowScope = cx
		cx.Cleanup(func() {
			s.windowScope = nil
			s.mainWin = nil
		})
		return mvui.MainWindowView(cx, s.model)
	})
	desktop.SetMainWindow(s.scope, s.mainWin)
}

func (s *DesktopShell) SetTrayVisible(on bool) {
	if on == (s.trayScope != nil) {
		return
	}
	if !on {
		if s.tray != nil {
			s.tray.Remove()
			s.tray = nil
		}
		if s.trayScope != nil {
			s.trayScope.Dispose()
			s.trayScope = nil
		}
		return
	}
	s.scope.Run(func() { s.trayScope = s.scope.Child() })
	icon, tmpl := appIconPNG, false
	if runtime.GOOS == "darwin" {
		icon, tmpl = trayTemplatePNG, true
	}
	scope := s.trayScope
	scope.Run(func() {
		s.tray = desktop.NewTray(scope, desktop.TrayOptions{
			Icon:     icon,
			Template: tmpl,
			Tooltip:  "Kept",
			OnClick:  s.OpenMainWindow,
			Menu:     s.trayMenu,
		})
	})
}

func (s *DesktopShell) trayMenu() []desktop.MenuItem {
	return []desktop.MenuItem{
		{Label: "打开 Kept", OnSelect: s.OpenMainWindow},
		{Label: "检查更新…", OnSelect: func() { updater.Check(s.scope) }},
		{Separator: true},
		{Label: "从剪贴板快速收藏…", OnSelect: func() {
			s.OpenMainWindow()
			s.model.OpenQuickCaptureFromClipboard()
		}},
		{Separator: true},
		{Label: "拉取并合并", OnSelect: func() { s.model.PullRemote(false, false) }},
		{Label: "推送到远端", OnSelect: func() { s.model.PushRemote(false) }},
		{Separator: true},
		{Label: "退出 Kept", OnSelect: func() { s.scope.Quit() }},
	}
}
