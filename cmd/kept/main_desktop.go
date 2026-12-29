//go:build !ios

package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/updater"
	mvui "kept/cmd/kept/ui"
)

//go:embed assets/Icon-mac.png
var appIconPNG []byte

//go:embed assets/TrayTemplate.png
var trayTemplatePNG []byte

type DesktopShell struct {
	scope         *core.Scope
	model         *mvui.AppModel
	mainWin       *desktop.Window
	windowScope   *core.Scope
	trayScope     *core.Scope
	tray          *desktop.Tray
	trayAlertPNG  []byte
	trayBlinkStop chan struct{}
	lastAlertURL  string
}

func main() {
	mvui.AppIconPNG = appIconPNG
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
	model.OnApplyDockMode = shell.ApplyDockMode
	model.OnTrayStateChanged = shell.UpdateTrayIndicator
	desktop.OnReopen(app, shell.OpenMainWindow)

	shell.ApplyDockMode(model.EffectiveDockMode())
	shell.OpenMainWindow()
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
		Title:          "Kept",
		Key:            "main",
		Width:          1140,
		Height:         720,
		TitleBar:       desktop.TitleBarHidden,
		TitleBarHeight: 48,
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

func (s *DesktopShell) ApplyDockMode(mode string) {
	if mode == "tray" {
		s.SetTrayVisible(true)
		desktop.SetDockVisible(s.scope, false)
		s.UpdateTrayIndicator()
		return
	}
	desktop.SetDockVisible(s.scope, true)
	s.SetTrayVisible(false)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// makeTrayAlertPNG keeps the icon 100% monochrome template (matching macOS HIG)
// and adds a small, anti-aliased dot badge in the top-right corner.
func makeTrayAlertPNG(basePNG []byte) []byte {
	src, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return basePNG
	}
	b := src.Bounds()
	dst := image.NewNRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)

	cx := float64(b.Max.X) - 7.5
	cy := float64(b.Min.Y) + 7.5
	dotR := 3.6
	gapR := 6.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			// Anti-aliased cutout ring around the dot.
			if d < gapR+1 {
				keep := clamp01(d - gapR)
				orig := color.NRGBAModel.Convert(dst.At(x, y)).(color.NRGBA)
				orig.A = uint8(math.Round(float64(orig.A) * keep))
				dst.SetNRGBA(x, y, orig)
			}
			// Anti-aliased monochrome dot (rendered in menu bar foreground color via template: true).
			if d < dotR+1 {
				dotAlpha := clamp01(dotR + 0.5 - d)
				if dotAlpha > 0 {
					dst.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(math.Round(255 * dotAlpha))})
				}
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return basePNG
	}
	return out.Bytes()
}

func trayURLHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return raw
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func (s *DesktopShell) stopTrayBlink() {
	if s.trayBlinkStop != nil {
		close(s.trayBlinkStop)
		s.trayBlinkStop = nil
	}
}

func (s *DesktopShell) UpdateTrayIndicator() {
	if s.tray == nil {
		return
	}
	entry := s.model.BannerEntry.Get()
	if entry == nil {
		s.stopTrayBlink()
		s.lastAlertURL = ""
		s.tray.SetTitle("")
		s.tray.SetTooltip("Kept")
		if runtime.GOOS == "darwin" {
			s.tray.SetIcon(trayTemplatePNG, true)
		} else {
			s.tray.SetIcon(appIconPNG, false)
		}
		return
	}
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		title = trayURLHost(entry.URL)
	}
	if len([]rune(title)) > 28 {
		title = string([]rune(title)[:28]) + "…"
	}
	s.tray.SetTitle("")
	s.tray.SetTooltip("Kept · 发现新链接：" + title)

	if runtime.GOOS != "darwin" {
		return
	}
	if s.trayAlertPNG == nil {
		s.trayAlertPNG = makeTrayAlertPNG(trayTemplatePNG)
	}
	// Only run the bounded 3-blink pulse once per distinct detected URL,
	// then settle onto the static blue badged icon until handled.
	if s.lastAlertURL == entry.URL {
		return
	}
	s.lastAlertURL = entry.URL
	s.stopTrayBlink()
	stop := make(chan struct{})
	s.trayBlinkStop = stop
	s.tray.SetIcon(s.trayAlertPNG, true)
	go func() {
		ticker := time.NewTicker(420 * time.Millisecond)
		defer ticker.Stop()
		ticks := 0
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				ticks++
				showAlert := ticks%2 == 0
				s.scope.Post(func() {
					if s.tray == nil || s.lastAlertURL != entry.URL {
						return
					}
					if ticks >= 5 {
						s.tray.SetIcon(s.trayAlertPNG, true)
						return
					}
					if showAlert {
						s.tray.SetIcon(s.trayAlertPNG, true)
					} else {
						s.tray.SetIcon(trayTemplatePNG, true)
					}
				})
				if ticks >= 5 {
					return
				}
			}
		}
	}()
}

func (s *DesktopShell) SetTrayVisible(on bool) {
	if on == (s.trayScope != nil) {
		return
	}
	if !on {
		s.stopTrayBlink()
		s.lastAlertURL = ""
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
			Menu:     s.trayMenu,
		})
	})
}

func (s *DesktopShell) trayMenu() []desktop.MenuItem {
	var items []desktop.MenuItem
	if entry := s.model.BannerEntry.Get(); entry != nil {
		label := strings.TrimSpace(entry.Title)
		if label == "" {
			label = trayURLHost(entry.URL)
		}
		if len([]rune(label)) > 24 {
			label = string([]rune(label)[:24]) + "…"
		}
		host := trayURLHost(entry.URL)
		e := *entry
		items = append(items,
			desktop.MenuItem{
				Label:    "收藏：" + label,
				Icon:     desktop.MenuIcon{SVG: lucide.Bookmark(), Template: true},
				OnSelect: func() { s.model.QuickSaveClipboardEntry(e) },
			},
			desktop.MenuItem{
				Label:    "预览并编辑（" + host + "）",
				Icon:     desktop.MenuIcon{SVG: lucide.Eye(), Template: true},
				OnSelect: func() {
					s.model.ClearClipboardBanner()
					s.OpenMainWindow()
					s.model.OpenQuickPreview(e.URL, e.Title)
				},
			},
			desktop.MenuItem{
				Label:    "忽略此链接",
				Icon:     desktop.MenuIcon{SVG: lucide.X(), Template: true},
				OnSelect: func() { s.model.DismissInboxEntry(e.URL) },
			},
			desktop.MenuItem{Separator: true},
		)
	}
	items = append(items,
		desktop.MenuItem{
			Label:    "打开 Kept",
			Icon:     desktop.MenuIcon{SVG: lucide.ExternalLink(), Template: true},
			OnSelect: s.OpenMainWindow,
		},
		desktop.MenuItem{
			Label:    "从剪贴板快速收藏",
			Icon:     desktop.MenuIcon{SVG: lucide.Plus(), Template: true},
			Shortcut: "mod+shift+b",
			OnSelect: func() {
				s.model.ClearClipboardBanner()
				s.OpenMainWindow()
				s.model.OpenQuickCaptureFromClipboard()
			},
		},
		desktop.MenuItem{
			Label:    "立即同步（" + s.model.SyncFooterText() + "）",
			Icon:     desktop.MenuIcon{SVG: lucide.RefreshCw(), Template: true},
			Shortcut: "mod+r",
			OnSelect: func() {
				if s.model.Config.Get().IsConfigured() {
					s.model.SyncPullThenPush(false)
				}
			},
		},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:    "检查更新…",
			Icon:     desktop.MenuIcon{SVG: lucide.Download(), Template: true},
			OnSelect: func() { updater.Check(s.scope) },
		},
		desktop.MenuItem{
			Label:    "退出 Kept",
			Icon:     desktop.MenuIcon{SVG: lucide.Power(), Template: true},
			Shortcut: "mod+q",
			OnSelect: func() { s.scope.Quit() },
		},
	)
	return items
}
