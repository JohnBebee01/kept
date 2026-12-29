package ui

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	titleBarHeight      core.Points = 48
	DefaultSidebarWidth float32     = 232
	DefaultListWidth    float32     = 308
)

var (
	accentLight = core.RGB(0x175ddc)
	accentDark  = core.RGB(0x4c8dff)
)

// KeptTheme mirrors GoVault's exact light/dark design tokens.
func KeptTheme() *core.Theme {
	t := core.DefaultTheme()
	t.Radius = 8
	t.Mono = `"SF Mono", Menlo, monospace`

	light := map[string]core.Color{
		"gv-sidebar":     core.RGB(0xeeeef1),
		"gv-list":        core.RGB(0xffffff),
		"gv-canvas":      core.RGB(0xf5f5f7),
		"gv-card":        core.RGB(0xffffff),
		"gv-panel":       core.RGB(0xfbfbfc),
		"gv-line":        core.RGBA(0x000000, 0.09),
		"gv-line-soft":   core.RGBA(0x000000, 0.06),
		"gv-fg":          core.RGB(0x1d1d1f),
		"gv-fg2":         core.RGB(0x6e6e73),
		"gv-fg3":         core.RGB(0x9b9ba1),
		"gv-sel":         core.RGBA(0x000000, 0.075),
		"gv-accent":      accentLight,
		"gv-accent-soft": core.RGBA(0x175ddc, 0.10),
		"gv-fill":        core.RGBA(0x000000, 0.045),
		"gv-fill-strong": core.RGBA(0x000000, 0.075),
		"gv-star":        core.RGB(0xf2a60c),
		"gv-danger":      core.RGB(0xd93025),
		"gv-success":     core.RGB(0x1e9e5a),
		"gv-warn":        core.RGB(0xb86e00),
		"gv-warn-soft":   core.RGBA(0xf2a60c, 0.14),
		"gv-inbox-soft":  core.RGBA(0x14a38b, 0.11),
		"gv-inbox":       core.RGB(0x0e8f79),
	}
	dark := map[string]core.Color{
		"gv-sidebar":     core.RGB(0x1c1c1f),
		"gv-list":        core.RGB(0x141417),
		"gv-canvas":      core.RGB(0x0b0b0d),
		"gv-card":        core.RGB(0x1c1c1f),
		"gv-panel":       core.RGB(0x18181b),
		"gv-line":        core.RGBA(0xffffff, 0.11),
		"gv-line-soft":   core.RGBA(0xffffff, 0.08),
		"gv-fg":          core.RGB(0xf2f2f4),
		"gv-fg2":         core.RGB(0xa1a1a8),
		"gv-fg3":         core.RGB(0x6f6f77),
		"gv-sel":         core.RGBA(0xffffff, 0.11),
		"gv-accent":      accentDark,
		"gv-accent-soft": core.RGBA(0x4c8dff, 0.18),
		"gv-fill":        core.RGBA(0xffffff, 0.09),
		"gv-fill-strong": core.RGBA(0xffffff, 0.14),
		"gv-star":        core.RGB(0xffc23d),
		"gv-danger":      core.RGB(0xff6b5e),
		"gv-success":     core.RGB(0x3ccf82),
		"gv-warn":        core.RGB(0xffb547),
		"gv-warn-soft":   core.RGBA(0xffb547, 0.14),
		"gv-inbox-soft":  core.RGBA(0x22c4a8, 0.14),
		"gv-inbox":       core.RGB(0x34d1b6),
	}
	for k, c := range light {
		t.Light.SetColor(k, c)
	}
	for k, c := range dark {
		t.Dark.SetColor(k, c)
	}

	t.Light.Background, t.Light.Surface = light["gv-list"], light["gv-card"]
	t.Light.Text, t.Light.TextMuted, t.Light.Border = light["gv-fg"], light["gv-fg2"], light["gv-line"]
	t.Light.Accent, t.Light.AccentHover, t.Light.AccentPressed = accentLight, core.RGB(0x1452c4), core.RGB(0x1046ab)
	t.Light.Selection, t.Light.Focus = core.RGBA(0x175ddc, 0.22), core.RGBA(0x175ddc, 0.5)
	t.Light.Danger, t.Light.Success, t.Light.Warning = light["gv-danger"], light["gv-success"], light["gv-warn"]
	t.Light.SetColor("accentFill", accentLight)
	t.Light.SetColor("field", core.RGB(0xffffff))
	t.Light.SetColor("fieldBorder", core.RGBA(0x000000, 0.14))
	t.Light.SetColor("inset", core.RGB(0xf0f0f3))
	t.Light.SetColor("line", light["gv-line"])

	t.Dark.Background, t.Dark.Surface = dark["gv-list"], dark["gv-card"]
	t.Dark.Text, t.Dark.TextMuted, t.Dark.Border = dark["gv-fg"], dark["gv-fg2"], dark["gv-line"]
	t.Dark.Accent, t.Dark.AccentHover, t.Dark.AccentPressed = accentDark, core.RGB(0x66a0ff), core.RGB(0x3b7cf0)
	t.Dark.Selection, t.Dark.Focus = core.RGBA(0x4c8dff, 0.28), core.RGBA(0x4c8dff, 0.65)
	t.Dark.Danger, t.Dark.Success, t.Dark.Warning = dark["gv-danger"], dark["gv-success"], dark["gv-warn"]
	t.Dark.SetColor("accentFill", accentDark)
	t.Dark.SetColor("field", core.RGB(0x2a2a2e))
	t.Dark.SetColor("fieldBorder", core.RGBA(0xffffff, 0.12))
	t.Dark.SetColor("inset", core.RGB(0x2a2a2e))
	t.Dark.SetColor("line", dark["gv-line"])
	return t
}

func themeColor(cx *core.Scope, name string) core.Color {
	return cx.Palette().Colors[name]
}

func dragRegion() core.DesktopViewProps {
	return core.DesktopViewProps{WindowDrag: core.WindowDragOn}
}

func icon(svg *core.SVG, size core.Points, class string) core.Node {
	return core.Icon{SVG: svg, Class: class, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size)}}
}

func iconColor(svg *core.SVG, size core.Points, c core.Color) core.Node {
	return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: c}}
}

var bookmarkMark = core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M6.5 4.2A2.2 2.2 0 0 1 8.7 2h6.6a2.2 2.2 0 0 1 2.2 2.2v17.1a.5.5 0 0 1-.78.41L12 18.2l-4.72 3.51a.5.5 0 0 1-.78-.41z"/></svg>`))

// AppIconPNG holds the embedded real app icon bytes injected by main_desktop.go.
var AppIconPNG []byte

func brandEmblem(size core.Points) core.Node {
	if len(AppIconPNG) > 0 {
		return core.Image{
			Source:     core.ImageSource{Data: AppIconPNG},
			ResizeMode: core.Contain,
			Still:      true,
			Style:      core.Style{Width: core.Pt(size), Height: core.Pt(size)},
		}
	}
	return core.View{
		Style: core.Style{
			Width: core.Pt(size), Height: core.Pt(size),
			CornerRadius: size * 0.28, BorderCurve: core.BorderCurveContinuous,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Gradients: []core.Gradient{core.LinearGradient(160, core.RGB(0x3f7dff), core.RGB(0x1748b8))},
			Shadows: []core.BoxShadow{
				ui.Shadow(0, size*0.10, size*0.30, -size*0.10, core.RGBA(0x1748b8, 0.50)),
				core.Ring(0.5, core.RGBA(0x000000, 0.08)),
			},
		},
		Children: []core.Node{
			core.Icon{SVG: bookmarkMark, Style: core.Style{Width: core.Pt(size * 0.48), Height: core.Pt(size * 0.48), Color: core.RGB(0xffffff)}},
		},
	}
}

type emblemPalette struct{ top, bottom uint32 }

var emblemPalettes = []emblemPalette{
	{0x4f8bff, 0x1f5fd6},
	{0x7a7cff, 0x4b44d6},
	{0xa77bff, 0x7440dd},
	{0xf26daa, 0xc93a7c},
	{0xff7a6b, 0xd9433a},
	{0xffa24d, 0xe0711b},
	{0x35c98a, 0x16955c},
	{0x2cc4c4, 0x128b9a},
	{0x6b8aa8, 0x3f5873},
}

var brandPalettes = map[string]emblemPalette{
	"github":     {0x3a4048, 0x171b21},
	"cloudflare": {0xffa047, 0xf06d14},
	"apple":      {0x7a7a80, 0x2c2c30},
	"google":     {0x5c9aff, 0x2a6ee8},
	"figma":      {0xb07cff, 0x7a3fe6},
	"linear":     {0x7b86f0, 0x4e59c9},
	"notion":     {0x45454a, 0x222226},
	"go.dev":     {0x2cc4c4, 0x0b8793},
	"youtube":    {0xf2434d, 0xb8121d},
}

func paletteForSeed(seed string, hidden bool) emblemPalette {
	if hidden {
		return emblemPalette{0x8e8e93, 0x636366}
	}
	lower := strings.ToLower(seed)
	for key, p := range brandPalettes {
		if strings.Contains(lower, key) {
			return p
		}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(lower))
	return emblemPalettes[int(h.Sum32())%len(emblemPalettes)]
}

func siteBadge(m *AppModel, letter, rawURL, seed string, size core.Points, hidden bool) core.Node {
	hostSig := m.FaviconHostSignal(rawURL)
	return core.Dynamic(func(*core.Scope) core.Node {
		_ = m.FaviconTick.Get()
		_ = hostSig.Get()
		if m.Metadata.Get().ShowFavicons && m.Favicons != nil {
			if data := m.Favicons.Lookup(rawURL); len(data) > 0 {
				return core.View{
					Style: core.Style{
						Width: core.Pt(size), Height: core.Pt(size),
						CornerRadius: size * 0.25, BorderCurve: core.BorderCurveContinuous,
						FlexShrink: core.NoShrink,
						AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
						Background: core.RGB(0xffffff),
						Shadows:    []core.BoxShadow{core.Ring(0.5, core.RGBA(0x000000, 0.08))},
					},
					Children: []core.Node{
						core.Image{
							Source:     core.ImageSource{Data: data},
							ResizeMode: core.Contain,
							Still:      true,
							Style: core.Style{
								Width: core.Pt(size * 0.68), Height: core.Pt(size * 0.68),
								CornerRadius: size * 0.12,
							},
						},
					},
				}
			}
		}
		return monogramBadge(letter, seed, size, hidden)
	})
}

func monogramBadge(letter, seed string, size core.Points, hidden bool) core.Node {
	p := paletteForSeed(seed, hidden)
	return core.View{
		Style: core.Style{
			Width: core.Pt(size), Height: core.Pt(size),
			CornerRadius: size * 0.25, BorderCurve: core.BorderCurveContinuous,
			FlexShrink: core.NoShrink,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Gradients: []core.Gradient{core.LinearGradient(160, core.RGB(p.top), core.RGB(p.bottom))},
			Shadows:   []core.BoxShadow{core.Ring(0.5, core.RGBA(0x000000, 0.08))},
		},
		Children: []core.Node{
			core.Text{
				Content: letter,
				Style: core.Style{
					FontSize:   size * 0.44,
					FontWeight: 700,
					Color:      core.RGB(0xffffff),
				},
			},
		},
	}
}

func categoryBadge(glyph func() *core.SVG, tint uint32, size core.Points) core.Node {
	iconSize := size * 0.58
	return core.View{
		Style: core.Style{
			Width: core.Pt(size), Height: core.Pt(size),
			CornerRadius: size * 0.24, BorderCurve: core.BorderCurveContinuous,
			FlexShrink: core.NoShrink,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Background: core.RGB(tint),
		},
		Children: []core.Node{
			core.Icon{SVG: glyph(), Style: core.Style{Width: core.Pt(iconSize), Height: core.Pt(iconSize), Color: core.RGB(0xffffff)}},
		},
	}
}

func metaPill(glyph *core.SVG, text string) core.Node {
	children := make([]core.Node, 0, 2)
	if glyph != nil {
		children = append(children, icon(glyph, 11, "text-gv-fg2"))
	}
	children = append(children, core.Text{MaxLines: 1, Class: "text-[11px] font-medium text-gv-fg2", Content: text})
	return core.View{
		Class:    "flex-row items-center gap-1 h-[21px] px-2 rounded-full bg-gv-fill",
		Children: children,
	}
}

func metaPillTinted(glyph *core.SVG, text string, bg, fg core.Color) core.Node {
	children := make([]core.Node, 0, 2)
	if glyph != nil {
		children = append(children, iconColor(glyph, 11, fg))
	}
	children = append(children, core.Text{MaxLines: 1, Style: core.Style{FontSize: 11, FontWeight: 500, Color: fg}, Content: text})
	return core.View{
		Class:    "flex-row items-center gap-1 h-[21px] px-2 rounded-full",
		Style:    core.Style{Background: bg},
		Children: children,
	}
}

func keycap(label string) core.Node {
	return core.View{
		Class: "h-[18px] px-1.5 rounded-[4px] bg-gv-card border border-gv-line items-center justify-center",
		Children: []core.Node{
			core.Text{Class: "text-[10px] font-medium text-gv-fg3", Content: label},
		},
	}
}

func card(rows ...core.Node) core.Node {
	children := make([]core.Node, 0, len(rows)*2)
	first := true
	for _, r := range rows {
		if r == nil {
			continue
		}
		if !first {
			children = append(children, core.View{Class: "h-px ml-4 bg-gv-line-soft"})
		}
		children = append(children, r)
		first = false
	}
	return core.View{
		Class: "bg-gv-card border border-gv-line rounded-[11px] overflow-hidden",
		Style: core.Style{BorderCurve: core.BorderCurveContinuous},
		Children: children,
	}
}

func sectionBlock(title string, body core.Node) core.Node {
	return core.View{
		Class: "gap-1.5",
		Children: []core.Node{
			core.Text{Class: "text-[12px] font-semibold text-gv-fg2 pl-1", Content: title},
			body,
		},
	}
}

// countStepper renders a native iOS UIStepper-style layout: "N 条  [ − | + ]".
func countStepper(cx *core.Scope, value func() int, minVal, maxVal int, onChange func(int)) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := value()
		canDec := v > minVal
		canInc := v < maxVal
		btnCls := "w-[44px] h-[30px] items-center justify-center active:bg-gv-fill-strong"
		decTxt := "text-[18px] leading-[18px] font-regular text-gv-fg"
		incTxt := decTxt
		if !canDec {
			decTxt = "text-[18px] leading-[18px] font-regular text-gv-fg3"
		}
		if !canInc {
			incTxt = "text-[18px] leading-[18px] font-regular text-gv-fg3"
		}
		return core.View{
			Class: "flex-row items-center gap-3",
			Children: []core.Node{
				core.Text{Class: "text-[14.5px] text-gv-fg2 tabular-nums", Content: fmt.Sprintf("%d 条", v)},
				core.View{
					Class: "flex-row items-center bg-gv-fill rounded-[8px] overflow-hidden",
					Style: core.Style{BorderCurve: core.BorderCurveContinuous, Height: core.Pt(30)},
					Children: []core.Node{
						core.View{
							Role:  core.RoleButton,
							Class: btnCls,
							OnPress: func(core.PressEvent) {
								if canDec {
									onChange(v - 1)
								}
							},
							Children: []core.Node{core.Text{Class: decTxt, Content: "−"}},
						},
						core.View{Class: "w-px h-[18px] bg-gv-line"},
						core.View{
							Role:  core.RoleButton,
							Class: btnCls,
							OnPress: func(core.PressEvent) {
								if canInc {
									onChange(v + 1)
								}
							},
							Children: []core.Node{core.Text{Class: incTxt, Content: "+"}},
						},
					},
				},
			},
		}
	})
}

func settingsRow(title, detail string, control core.Node) core.Node {
	left := []core.Node{core.Text{Class: "text-[13px] font-medium text-gv-fg", Content: title}}
	if detail != "" {
		left = append(left, core.Text{Class: "text-[11.5px] text-gv-fg2", Content: detail})
	}
	return core.View{
		Class: "flex-row items-center gap-4 px-4 py-3",
		Children: []core.Node{
			core.View{Class: "flex-1 gap-0.5", Children: left},
			control,
		},
	}
}

func ClampPaneWidths(sidebarW, listW, totalW float32) (float32, float32) {
	if sidebarW < 190 {
		sidebarW = 190
	}
	if sidebarW > 320 {
		sidebarW = 320
	}
	if listW < 240 {
		listW = 240
	}
	if listW > 460 {
		listW = 460
	}
	if totalW > 0 {
		maxList := totalW - sidebarW - 360
		if maxList < 240 {
			maxList = 240
		}
		if listW > maxList {
			listW = maxList
		}
	}
	return sidebarW, listW
}
