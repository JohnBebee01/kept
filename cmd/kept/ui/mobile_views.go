package ui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

// ── iOS Inset-Grouped Design Primitives ──────────────────────────────────────

type iosSwipeAction struct {
	Name    string
	Icon    func() *core.SVG
	Color   uint32
	Danger  bool
	OnPress func()
}

// iosSwipeRow renders compact trailing swipe buttons with guaranteed pure white 21pt icons
// (ui.SwipeActions uses core.ColorBackground which turns dark in dark mode).
func iosSwipeRow(cx *core.Scope, group *base.SwipeActionsGroup, fullSwipe bool, actions []iosSwipeAction, child core.Node) core.Node {
	trailing := make([]base.SwipeAction, len(actions))
	for i, a := range actions {
		role := base.SwipeActionDefault
		if a.Danger {
			role = base.SwipeActionDestructive
		}
		var svg *core.SVG
		if a.Icon != nil {
			svg = a.Icon()
		}
		bg := core.RGB(a.Color)
		trailing[i] = base.SwipeAction{
			Name:    a.Name,
			Icon:    svg,
			Role:    role,
			OnPress: a.OnPress,
			Style: core.Style{
				Background: bg,
			},
			Content: core.View{
				Style: core.Style{
					Width:          core.Pt(50),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					iconColor(svg, 21, core.RGB(0xffffff)),
				},
			},
		}
	}
	return base.SwipeActions{
		Group:             group,
		ActionWidth:       50,
		FullSwipeTrailing: fullSwipe,
		NoContextMenu:     true,
		Trailing:          trailing,
		ContentStyle:      core.Style{Background: themeColor(cx, "gv-card")},
		Child:             child,
	}
}

func appVersionLabel() string {
	if v := strings.TrimSpace(core.App().Version); v != "" {
		return v
	}
	return "dev"
}

func iosButton(cx *core.Scope, label string, glyph func() *core.SVG, primary bool, onPress func()) core.Node {
	bg := "bg-gv-fill"
	fg := themeColor(cx, "gv-fg")
	if primary {
		bg = "bg-gv-accent"
		fg = core.RGB(0xffffff)
	}
	var inner []core.Node
	if glyph != nil {
		inner = append(inner, iconColor(glyph(), 18, fg))
	}
	inner = append(inner, core.Text{
		Style:   core.Style{FontSize: 16, FontWeight: 600, Color: fg},
		Content: label,
	})
	return core.View{
		Role:     core.RoleButton,
		Class:    "flex-1 h-[46px] rounded-[14px] flex-row items-center justify-center gap-2 active:opacity-80 duration-150 " + bg,
		Style:    core.Style{BorderCurve: core.BorderCurveContinuous},
		OnPress:  func(core.PressEvent) { onPress() },
		Children: inner,
	}
}

func iosAnimatedSheet(cx *core.Scope, testID string, child core.Node) core.Node {
	offset := core.NewAnimatedValue(cx, 700)
	fade := core.NewAnimatedValue(cx, 0)
	cx.StartAnimation(core.Parallel(
		core.Spring(offset, 0, core.SpringConfig{Stiffness: 320, Damping: 30, Mass: 1}),
		core.Timing(fade, 1, core.TimingConfig{Duration: 200 * time.Millisecond}),
	), nil)
	return core.View{
		TestID: testID,
		Style: core.Style{
			Position: core.Absolute,
			Top:      core.Pt(0),
			Right:    core.Pt(0),
			Bottom:   core.Pt(0),
			Left:     core.Pt(0),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Position:   core.Absolute,
					Top:        core.Pt(0),
					Right:      core.Pt(0),
					Bottom:     core.Pt(0),
					Left:       core.Pt(0),
					Background: core.RGBA(0x000000, 0.36),
					Animated:   &core.AnimatedStyle{Opacity: fade},
				},
			},
			core.View{
				StyleFunc: func() core.Style {
					return core.Style{
						Position:     core.Absolute,
						Top:          core.Pt(core.Insets(cx).Top + 10),
						Right:        core.Pt(0),
						Bottom:       core.Pt(0),
						Left:         core.Pt(0),
						Background:   themeColor(cx, "gv-canvas"),
						CornerRadius: 20,
						BorderCurve:  core.BorderCurveContinuous,
						Animated:     &core.AnimatedStyle{TranslateY: offset},
					}
				},
				Class:    "overflow-hidden",
				Children: []core.Node{child},
			},
		},
	}
}

func mobileDiffOverlay(cx *core.Scope, m *AppModel) core.Node {
	return core.Show{
		When: func() bool { return m.DiffData.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			diff := m.DiffData.Get()
			if diff == nil {
				return nil
			}
			var rows []core.Node
			for _, item := range diff.Added {
				rows = append(rows, core.View{
					Class:    "px-3 py-1.5",
					Children: []core.Node{diffRow("+", item.Title, item.URL, core.RGBA(0x1e9e5a, 0.12), core.RGB(0x1e9e5a))},
				})
			}
			for _, item := range diff.Removed {
				rows = append(rows, core.View{
					Class:    "px-3 py-1.5",
					Children: []core.Node{diffRow("−", item.Title, item.URL, core.RGBA(0xd93025, 0.12), core.RGB(0xd93025))},
				})
			}
			for _, item := range diff.Moved {
				rows = append(rows, core.View{
					Class:    "px-3 py-1.5",
					Children: []core.Node{diffRow("↻", item.Title, item.FromFolder+" → "+item.ToFolder, core.RGBA(0xf08a0a, 0.12), core.RGB(0xb86e00))},
				})
			}
			return iosAnimatedSheet(cx, "mobile-diff-overlay", core.View{
				Class: "flex-1",
				Children: []core.Node{
					core.View{
						Class:    "pt-2 pb-1 items-center",
						Children: []core.Node{core.View{Class: "w-[36px] h-[5px] rounded-full bg-gv-line-strong"}},
					},
					iosSheetHeaderCompact(cx,
						"完成", func() { m.DiffData.Set(nil) },
						func() string { return "差异对比" },
						"", func() {},
					),
					core.Scroll{
						HideIndicator: true,
						Class:         "flex-1 bg-gv-canvas",
						StyleFunc: func() core.Style {
							return core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 8, Bottom: core.Insets(cx).Bottom + 32}}
						},
						Children: []core.Node{
							core.View{
								Class: "gap-4",
								Children: []core.Node{
									iosSection("对比概览", "",
										iosInfoRow("目标版本", m.DiffLabel.Get),
										iosInfoRow("变更汇总", diff.Summary),
									),
									func() core.Node {
										if len(rows) == 0 {
											return iosEmptyState(lucide.CircleCheck, "与当前完全一致", "该版本与本地书签没有任何差异。", "", nil)
										}
										return iosSection(fmt.Sprintf("变更明细（%d）", len(rows)), "", rows...)
									}(),
								},
							},
						},
					},
				},
			})
		},
	}
}

func iosEmptyState(glyph func() *core.SVG, title, desc, actionLabel string, onAction func()) core.Node {
	items := []core.Node{
		core.View{
			Class:    "w-[60px] h-[60px] rounded-full bg-gv-fill items-center justify-center mb-1",
			Children: []core.Node{icon(glyph(), 26, "text-gv-fg3")},
		},
		core.Text{Class: "text-[18px] font-semibold text-gv-fg text-center", Content: title},
	}
	if desc != "" {
		items = append(items, core.Text{Class: "text-[14px] text-gv-fg2 text-center leading-[20px]", Content: desc})
	}
	if actionLabel != "" && onAction != nil {
		items = append(items, core.View{
			Role:     core.RoleButton,
			Class:    "mt-2 h-[40px] px-5 rounded-full bg-gv-accent items-center justify-center active:opacity-80",
			OnPress:  func(core.PressEvent) { onAction() },
			Children: []core.Node{core.Text{Class: "text-[15px] font-semibold text-white", Content: actionLabel}},
		})
	}
	return core.View{
		Class:    "w-full items-center justify-center px-8 py-14 gap-2",
		Children: items,
	}
}

func iosScrollPage(cx *core.Scope, scrollRef *core.Ref, children ...core.Node) core.Node {
	return core.Scroll{
		Ref:           scrollRef,
		HideIndicator: true,
		Class:         "flex-1 bg-gv-canvas",
		StyleFunc: func() core.Style {
			return core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 10, Bottom: ui.TabBarInset(cx) + 28}}
		},
		Children: []core.Node{
			core.View{Class: "gap-6", Children: children},
		},
	}
}

func iosSection(header, footer string, rows ...core.Node) core.Node {
	var body []core.Node
	first := true
	for _, r := range rows {
		if r == nil {
			continue
		}
		if !first {
			body = append(body, core.View{Class: "h-px ml-4 bg-gv-line-soft"})
		}
		body = append(body, r)
		first = false
	}
	var out []core.Node
	if header != "" {
		out = append(out, core.Text{Class: "text-[13px] font-medium text-gv-fg2 pl-4 pb-0.5", Content: header})
	}
	out = append(out, core.View{
		Class:    "bg-gv-card rounded-[16px] overflow-hidden",
		Style:    core.Style{BorderCurve: core.BorderCurveContinuous},
		Children: body,
	})
	if footer != "" {
		out = append(out, core.Text{Class: "text-[12px] text-gv-fg3 px-4 pt-0.5 leading-[17px]", Content: footer})
	}
	return core.View{Class: "gap-1.5", Children: out}
}

func iosNavRow(glyph func() *core.SVG, tint uint32, title string, valueFunc func() string, onPress func()) core.Node {
	right := []core.Node{}
	if valueFunc != nil {
		right = append(right, core.Text{
			MaxLines:    1,
			Class:       "text-[15px] text-gv-fg2",
			ContentFunc: valueFunc,
		})
	}
	right = append(right, icon(lucide.ChevronRight(), 16, "text-gv-fg3"))

	left := []core.Node{}
	if glyph != nil {
		left = append(left, categoryBadge(glyph, tint, 28))
	}
	left = append(left, core.Text{MaxLines: 1, Class: "flex-1 text-[16px] text-gv-fg", Content: title})

	return core.View{
		Role:    core.RoleButton,
		Class:   "flex-row items-center gap-3 px-4 min-h-[48px] py-2.5 active:bg-gv-fill",
		OnPress: func(core.PressEvent) { onPress() },
		Children: append(left, core.View{
			Class:    "flex-row items-center gap-1.5",
			Children: right,
		}),
	}
}

func iosInfoRow(title string, valueFunc func() string) core.Node {
	return core.View{
		Class: "flex-row items-center justify-between gap-3 px-4 min-h-[48px] py-2.5",
		Children: []core.Node{
			core.Text{Class: "text-[16px] text-gv-fg", Content: title},
			core.Text{Class: "text-[15px] text-gv-fg2", ContentFunc: valueFunc},
		},
	}
}

func iosSwitchRow(title string, checked func() bool, onChange func(bool)) core.Node {
	return core.View{
		Class: "flex-row items-center justify-between gap-3 px-4 min-h-[48px] py-2",
		Children: []core.Node{
			core.Text{MaxLines: 1, Class: "flex-1 text-[16px] text-gv-fg", Content: title},
			ui.Switch{Checked: checked, OnChange: onChange},
		},
	}
}

func iosSelectRow[T comparable](cx *core.Scope, title string, options []ui.Option[T], value func() T, onChange func(T)) core.Node {
	currentLabel := func() string {
		v := value()
		for _, o := range options {
			if o.Value == v {
				return o.Label
			}
		}
		return ""
	}
	return core.View{
		Role:  core.RoleButton,
		Class: "w-full flex-row items-center justify-between gap-3 px-4 min-h-[48px] py-2.5 active:bg-gv-fill",
		OnPress: func(core.PressEvent) {
			cur := value()
			actions := make([]core.AlertAction, 0, len(options)+1)
			for _, o := range options {
				lbl := o.Label
				if o.Value == cur {
					lbl = "✓ " + lbl
				}
				actions = append(actions, core.AlertAction{Label: lbl})
			}
			actions = append(actions, core.AlertAction{Label: "取消", Role: core.AlertCancel})
			cx.ShowAlert(core.AlertConfig{
				Title:   title,
				Sheet:   true,
				Actions: actions,
			}, func(idx int) {
				if idx >= 0 && idx < len(options) {
					onChange(options[idx].Value)
				}
			})
		},
		Children: []core.Node{
			core.Text{MaxLines: 1, Class: "flex-1 text-[16px] text-gv-fg", Content: title},
			core.View{
				Class: "flex-row items-center gap-1.5",
				Children: []core.Node{
					core.Text{MaxLines: 1, Class: "text-[15px] text-gv-fg2", ContentFunc: currentLabel},
					icon(lucide.ChevronsUpDown(), 14, "text-gv-fg3"),
				},
			},
		},
	}
}

func iosSyncStatusBadge(cx *core.Scope, status string) core.Node {
	switch status {
	case "busy":
		return ui.Spinner{Size: 15}
	case "ok":
		return core.View{
			Class:    "w-[20px] h-[20px] rounded-full items-center justify-center",
			Style:    core.Style{Background: themeColor(cx, "gv-success")},
			Children: []core.Node{iconColor(lucide.Check(), 12, core.RGB(0xffffff))},
		}
	case "error":
		return core.View{
			Class:    "w-[20px] h-[20px] rounded-full items-center justify-center",
			Style:    core.Style{Background: themeColor(cx, "gv-danger")},
			Children: []core.Node{iconColor(lucide.X(), 12, core.RGB(0xffffff))},
		}
	default:
		return nil
	}
}

func iosSyncActionRow(cx *core.Scope, title, okText string, status func() string, onPress func()) core.Node {
	return core.View{
		Role:    core.RoleButton,
		Class:   "flex-row items-center justify-between gap-3 px-4 min-h-[48px] py-2.5 active:bg-gv-fill",
		OnPress: func(core.PressEvent) { onPress() },
		Children: []core.Node{
			core.Text{Class: "text-[16px] font-normal text-gv-accent", Content: title},
			core.Dynamic(func(cx *core.Scope) core.Node {
				switch status() {
				case "busy":
					return core.View{
						Class: "flex-row items-center gap-1.5 h-[24px] px-2.5 rounded-full bg-gv-fill",
						Children: []core.Node{
							ui.Spinner{Size: 12},
							core.Text{Class: "text-[12px] font-medium text-gv-fg2", Content: "处理中"},
						},
					}
				case "ok":
					return core.View{
						Class: "flex-row items-center gap-1 h-[24px] px-2.5 rounded-full",
						Style: core.Style{Background: core.RGBA(0x1e9e5a, 0.13)},
						Children: []core.Node{
							iconColor(lucide.Check(), 12, themeColor(cx, "gv-success")),
							core.Text{Style: core.Style{FontSize: 12, FontWeight: 500, Color: themeColor(cx, "gv-success")}, Content: okText},
						},
					}
				case "error":
					return core.View{
						Class: "flex-row items-center gap-1 h-[24px] px-2.5 rounded-full",
						Style: core.Style{Background: core.RGBA(0xd93025, 0.13)},
						Children: []core.Node{
							iconColor(lucide.CircleX(), 12, themeColor(cx, "gv-danger")),
							core.Text{Style: core.Style{FontSize: 12, FontWeight: 500, Color: themeColor(cx, "gv-danger")}, Content: "失败"},
						},
					}
				default:
					return nil
				}
			}),
		},
	}
}

func iosActionRow(title string, colorClass string, onPress func()) core.Node {
	return core.View{
		Role:    core.RoleButton,
		Class:   "flex-row items-center justify-between px-4 min-h-[48px] py-2.5 active:bg-gv-fill",
		OnPress: func(core.PressEvent) { onPress() },
		Children: []core.Node{
			core.Text{Class: "text-[16px] font-normal " + colorClass, Content: title},
		},
	}
}

func iosFieldRow(cx *core.Scope, label, placeholder string, masked bool, kb core.KeyboardType, value func() string, onChange func(string)) core.Node {
	return core.View{
		Class: "flex-row items-center gap-3 px-4 min-h-[48px] py-1.5",
		Children: []core.Node{
			core.Text{
				Style:   core.Style{Width: core.Pt(68), FlexShrink: core.NoShrink},
				Class:   "text-[16px] text-gv-fg",
				Content: label,
			},
			core.View{
				Class: "flex-1",
				Children: []core.Node{
					base.Input{
						Placeholder:   placeholder,
						Masked:        masked,
						KeyboardType:  kb,
						NoAutoCorrect: true,
						Value:         value,
						OnChange:      onChange,
						Style: core.Style{
							Height:           core.Pt(36),
							FontSize:         15,
							TextAlign:        core.TextAlignEnd,
							Color:            themeColor(cx, "gv-fg"),
							PlaceholderColor: themeColor(cx, "gv-fg3"),
							CaretColor:       themeColor(cx, "gv-accent"),
							Background:       core.RGBA(0, 0),
							BorderWidth:      0,
						},
					},
				},
			},
		},
	}
}

// ── iOS Stacked Modal Sheets (Bookmark Editor & Move Folder) ────────────────

func iosFolderTreeSection(cx *core.Scope, m *AppModel, selected *core.Signal[string]) core.Node {
	query := core.NewSignal(cx, "")
	expanded := core.NewSignalFunc(cx, map[string]bool{"书签栏": true}, func(_, _ map[string]bool) bool { return false })
	toggle := func(path string) {
		cur := expanded.Get()
		next := make(map[string]bool, len(cur)+1)
		for k, v := range cur {
			next[k] = v
		}
		if next[path] {
			delete(next, path)
		} else {
			next[path] = true
		}
		expanded.Set(next)
	}
	hasSub := func(n keptcore.SyncNode) bool {
		for _, ch := range n.Children {
			if ch.IsFolder() {
				return true
			}
		}
		return false
	}

	var build func(cx *core.Scope, nodes []keptcore.SyncNode, prefix string, depth int, exp map[string]bool, q string, out *[]core.Node)
	build = func(cx *core.Scope, nodes []keptcore.SyncNode, prefix string, depth int, exp map[string]bool, q string, out *[]core.Node) {
		for _, node := range nodes {
			if !node.IsFolder() {
				continue
			}
			fullPath := node.Title
			if prefix != "" {
				fullPath = prefix + " / " + node.Title
			}
			matched := q == "" || containsFold(node.Title, q) || containsFold(fullPath, q)
			childMatches := false
			if q != "" && !matched {
				var probe []core.Node
				build(cx, node.Children, fullPath, depth+1, exp, q, &probe)
				childMatches = len(probe) > 0
			}
			if !matched && !childMatches {
				continue
			}
			expandable := hasSub(node)
			isOpen := q != "" || exp[fullPath]
			pathCopy := fullPath
			titleCopy := node.Title
			count := keptcore.CountBookmarks(node.Children)

			indent := core.Points(16 + depth*18)
			var trailingSlot core.Node
			if expandable && q == "" {
				glyph := lucide.ChevronRight()
				if isOpen {
					glyph = lucide.ChevronDown()
				}
				trailingSlot = core.View{
					Role:     core.RoleButton,
					Style:    core.Style{Width: core.Pt(46), MinHeight: core.Pt(50), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink},
					Class:    "active:bg-gv-fill",
					OnPress:  func(core.PressEvent) { toggle(pathCopy) },
					Children: []core.Node{
						core.View{
							Class:    "w-[28px] h-[28px] rounded-full bg-gv-fill items-center justify-center",
							Children: []core.Node{icon(glyph, 15, "text-gv-fg2")},
						},
					},
				}
			} else {
				trailingSlot = core.View{
					Style: core.Style{Width: core.Pt(46), MinHeight: core.Pt(50), FlexShrink: core.NoShrink},
				}
			}

			*out = append(*out, core.View{
				Class: "flex-row items-center",
				Children: []core.Node{
					core.View{
						Role:  core.RoleButton,
						Class: "flex-1 flex-row items-center gap-2.5 min-h-[50px] py-2 active:bg-gv-fill",
						Style: core.Style{Padding: core.Edges{Left: indent, Right: 4}},
						OnPress: func(core.PressEvent) {
							selected.Set(pathCopy)
						},
						Children: []core.Node{
							iconColor(lucide.Folder(), 18, themeColor(cx, "gv-accent")),
							core.Text{MaxLines: 1, Class: "flex-1 text-[15.5px] text-gv-fg", Content: titleCopy},
							core.Show{
								When: func() bool { return selected.Get() == pathCopy },
								Then: func(cx *core.Scope) core.Node {
									return iconColor(lucide.Check(), 16, themeColor(cx, "gv-accent"))
								},
							},
							core.Text{Class: "text-[13px] text-gv-fg3 tabular-nums text-right", Content: fmt.Sprintf("%d", count)},
						},
					},
					trailingSlot,
				},
			})

			if expandable && isOpen {
				build(cx, node.Children, fullPath, depth+1, exp, q, out)
			}
		}
	}

	searchRow := core.View{
		Class: "flex-row items-center gap-2 h-[38px] px-3 mx-3 my-2.5 rounded-[10px] bg-gv-fill",
		Children: []core.Node{
			icon(lucide.Search(), 15, "text-gv-fg3"),
			core.View{
				Class: "flex-1",
				Children: []core.Node{
					base.Input{
						Placeholder:   "搜索文件夹",
						NoAutoCorrect: true,
						Value:         query.Get,
						OnChange:      query.Set,
						Style: core.Style{
							Height:           core.Pt(32),
							FontSize:         15,
							Color:            themeColor(cx, "gv-fg"),
							PlaceholderColor: themeColor(cx, "gv-fg3"),
							CaretColor:       themeColor(cx, "gv-accent"),
							Background:       core.RGBA(0, 0),
							BorderWidth:      0,
						},
					},
				},
			},
		},
	}

	return core.View{
		Class: "gap-2",
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				nodes := m.Nodes.Get()
				exp := expanded.Get()
				q := strings.TrimSpace(query.Get())
				rows := []core.Node{searchRow}
				if q == "" {
					rows = append(rows, core.View{
						Role:    core.RoleButton,
						Class:   "flex-row items-center gap-2 px-4 min-h-[46px] py-2 active:bg-gv-fill",
						OnPress: func(core.PressEvent) { selected.Set("") },
						Children: []core.Node{
							core.View{Style: core.Style{Width: core.Pt(20), FlexShrink: core.NoShrink}},
							iconColor(lucide.Folder(), 18, themeColor(cx, "gv-accent")),
							core.Text{Class: "flex-1 text-[15.5px] text-gv-fg pl-0.5", Content: "根目录"},
							core.Show{
								When: func() bool { return selected.Get() == "" },
								Then: func(cx *core.Scope) core.Node {
									return iconColor(lucide.Check(), 16, themeColor(cx, "gv-accent"))
								},
							},
						},
					})
				}
				build(cx, nodes, "", 0, exp, q, &rows)
				return iosSection("目标文件夹", "", rows...)
			}),
		},
	}
}

func mobileBookmarkEditorOverlay(cx *core.Scope, m *AppModel) core.Node {
	return core.Show{
		When: m.QuickOpen.Get,
		Then: func(cx *core.Scope) core.Node {
			save := func() {
				if _, ok := keptcore.NormalizeHTTPURL(m.QuickURL.Get()); !ok {
					m.ToastError("链接无效", "请输入有效的 http:// 或 https:// 地址")
					return
				}
				m.SaveDraft()
			}
			titleFunc := func() string {
				if m.EditingID.Get() != "" {
					return "编辑书签"
				}
				return "新建书签"
			}
			return iosAnimatedSheet(cx, "mobile-editor-overlay", core.View{
				Class: "flex-1",
				Children: []core.Node{
					core.View{
						Class: "pt-2 pb-1 items-center",
						Children: []core.Node{
							core.View{Class: "w-[36px] h-[5px] rounded-full bg-gv-line-strong"},
						},
					},
					iosSheetHeaderCompact(cx,
						"取消", func() { m.QuickOpen.Set(false); m.EditingID.Set("") },
						titleFunc,
						"保存", save,
					),
					core.Scroll{
						HideIndicator: true,
						Class:         "flex-1 bg-gv-canvas",
						StyleFunc: func() core.Style {
							return core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 8, Bottom: core.Insets(cx).Bottom + 32}}
						},
						Children: []core.Node{
							core.View{
								Class: "gap-6",
								Children: []core.Node{
									iosSection("书签信息", "",
										iosFieldRow(cx, "链接", "https://example.com", false, core.KeyboardURL, m.QuickURL.Get, func(v string) {
											m.QuickURL.Set(v)
											if m.EditingID.Get() == "" {
												if norm, ok := keptcore.NormalizeHTTPURL(v); ok {
													m.QuickFolder.Set(keptcore.SuggestFolder(norm, m.Nodes.Get()))
												}
											}
										}),
										iosFieldRow(cx, "标题", "留空自动使用域名", false, core.KeyboardDefault, m.QuickTitle.Get, m.QuickTitle.Set),
										iosFieldRow(cx, "备注", "仅本地，可选", false, core.KeyboardDefault, m.QuickNote.Get, m.QuickNote.Set),
									),
									iosFolderTreeSection(cx, m, m.QuickFolder),
								},
							},
						},
					},
				},
			})
		},
	}
}

func iosSheetHeaderCompact(cx *core.Scope, leftLabel string, onLeft func(), titleFunc func() string, rightLabel string, onRight func()) core.Node {
	var leftBtn core.Node = core.View{Style: core.Style{Width: core.Pt(38), Height: core.Pt(38)}}
	if leftLabel != "" {
		leftBtn = core.View{
			Role:     core.RoleButton,
			Class:    "w-[38px] h-[38px] rounded-full bg-gv-fill items-center justify-center active:opacity-70",
			OnPress:  func(core.PressEvent) { onLeft() },
			Children: []core.Node{icon(lucide.X(), 18, "text-gv-fg")},
		}
	}
	var rightBtn core.Node = core.View{Style: core.Style{Width: core.Pt(38), Height: core.Pt(38)}}
	if rightLabel != "" {
		rightBtn = core.View{
			Role:     core.RoleButton,
			Class:    "w-[38px] h-[38px] rounded-full bg-gv-accent items-center justify-center active:opacity-80",
			OnPress:  func(core.PressEvent) { onRight() },
			Children: []core.Node{iconColor(lucide.Check(), 18, core.RGB(0xffffff))},
		}
	}
	return core.View{
		Class:    "flex-row items-center justify-between px-4 pt-1 pb-3 bg-gv-canvas",
		Children: []core.Node{leftBtn, core.Text{Class: "text-[17px] font-semibold text-gv-fg", ContentFunc: titleFunc}, rightBtn},
	}
}

func mobileFolderOverlay(cx *core.Scope, m *AppModel) core.Node {
	return core.Show{
		When: func() bool { return m.FolderModal.Get().Open },
		Then: func(cx *core.Scope) core.Node {
			titleFunc := func() string {
				st := m.FolderModal.Get()
				if st.RenamePath != "" {
					return "重命名文件夹"
				}
				if st.ParentPath != "" {
					return "新建子文件夹"
				}
				return "新建文件夹"
			}
			footer := ""
			if p := m.FolderModal.Get().ParentPath; p != "" {
				footer = "将在「" + p + "」下创建子文件夹。"
			}
			return iosAnimatedSheet(cx, "mobile-folder-overlay", core.View{
				Class: "flex-1",
				Children: []core.Node{
					core.View{
						Class:    "pt-2 pb-1 items-center",
						Children: []core.Node{core.View{Class: "w-[36px] h-[5px] rounded-full bg-gv-line-strong"}},
					},
					iosSheetHeaderCompact(cx,
						"取消", func() { m.FolderModal.Set(FolderModalState{}) },
						titleFunc,
						"确定", m.SubmitFolderModal,
					),
					core.View{
						Class: "flex-1 bg-gv-canvas px-4 pt-3",
						Children: []core.Node{
							iosSection("文件夹名称", footer,
								core.View{
									Class: "px-4 min-h-[48px] justify-center",
									Children: []core.Node{
										base.Input{
											Placeholder:    "输入文件夹名称",
											AutoFocus:      true,
											SubmitBehavior: core.SubmitBehaviorSubmit,
											Value:          func() string { return m.FolderModal.Get().Draft },
											OnChange: func(v string) {
												st := m.FolderModal.Get()
												st.Draft = v
												m.FolderModal.Set(st)
											},
											OnSubmit: func(string) { m.SubmitFolderModal() },
											Style: core.Style{
												Height:           core.Pt(38),
												FontSize:         16,
												Color:            themeColor(cx, "gv-fg"),
												PlaceholderColor: themeColor(cx, "gv-fg3"),
												CaretColor:       themeColor(cx, "gv-accent"),
												Background:       core.RGBA(0, 0),
												BorderWidth:      0,
											},
										},
									},
								},
							),
						},
					},
				},
			})
		},
	}
}

func mobileMoveOverlay(cx *core.Scope, m *AppModel) core.Node {
	return core.Show{
		When: func() bool { return m.MoveTarget.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			confirm := func() {
				target := m.MoveTarget.Get()
				if target == nil {
					return
				}
				m.MoveBookmark(target.ID, m.MoveFolder.Get())
				m.MoveTarget.Set(nil)
			}
			return iosAnimatedSheet(cx, "mobile-move-overlay", core.View{
				Class: "flex-1",
				Children: []core.Node{
					core.View{
						Class: "pt-2 pb-1 items-center",
						Children: []core.Node{
							core.View{Class: "w-[36px] h-[5px] rounded-full bg-gv-line-strong"},
						},
					},
					iosSheetHeaderCompact(cx,
						"取消", func() { m.MoveTarget.Set(nil) },
						func() string { return "移动到文件夹" },
						"移动", confirm,
					),
					core.Scroll{
						HideIndicator: true,
						Class:         "flex-1 bg-gv-canvas",
						StyleFunc: func() core.Style {
							return core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 8, Bottom: core.Insets(cx).Bottom + 32}}
						},
						Children: []core.Node{
							iosFolderTreeSection(cx, m, m.MoveFolder),
						},
					},
				},
			})
		},
	}
}

// ── Telegram-Style Full-Screen Mobile Browser Overlay ────────────────────────

func mobilePreviewOverlay(cx *core.Scope, m *AppModel) core.Node {
	return core.Show{
		When: func() bool { return m.PreviewModal.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			target := m.PreviewModal.Get()
			if target == nil {
				return nil
			}
			activeURL := func() string {
				if u := m.ModalNavURL.Get(); u != "" {
					return u
				}
				return target.URL
			}
			hostLabel := func() string {
				u := activeURL()
				if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
					return parsed.Host
				}
				return u
			}
			findExisting := func() *keptcore.BookmarkItem {
				norm, ok := keptcore.NormalizeHTTPURL(activeURL())
				if !ok {
					return nil
				}
				key := keptcore.CanonicalURLKey(norm)
				for _, b := range m.AllBookmarks.Get() {
					if keptcore.CanonicalURLKey(b.URL) == key {
						cp := b
						return &cp
					}
				}
				return nil
			}
			isSaved := func() bool {
				return findExisting() != nil
			}

			offset := core.NewAnimatedValue(cx, 720)
			barOffset := core.NewAnimatedValue(cx, 0)
			barHidden := false
			setBarHidden := func(hide bool) {
				if barHidden == hide {
					return
				}
				barHidden = hide
				to := 0.0
				if hide {
					to = 110.0
				}
				cx.StartAnimation(core.Spring(barOffset, to, core.SpringConfig{Stiffness: 340, Damping: 32, Mass: 1}), nil)
			}
			const scrollWatcherJS = `(() => {
  if (window.__keptScrollHooked) return;
  window.__keptScrollHooked = true;
  let lastTouchY = null;
  let lastScrollY = 0;
  let lastSent = 'show';
  const post = (s) => {
    if (lastSent !== s && window.nsgo && window.nsgo.postMessage) {
      lastSent = s;
      window.nsgo.postMessage('kept-bar:' + s);
    }
  };
  document.addEventListener('touchstart', (e) => {
    if (e.touches && e.touches.length === 1) {
      lastTouchY = e.touches[0].clientY;
    }
  }, { capture: true, passive: true });
  document.addEventListener('touchmove', (e) => {
    if (!e.touches || e.touches.length !== 1 || lastTouchY === null) return;
    const cy = e.touches[0].clientY;
    const dy = lastTouchY - cy;
    if (dy > 6) {
      post('hide');
      lastTouchY = cy;
    } else if (dy < -8) {
      post('show');
      lastTouchY = cy;
    }
  }, { capture: true, passive: true });
  document.addEventListener('touchend', () => { lastTouchY = null; }, { capture: true, passive: true });
  document.addEventListener('scroll', (e) => {
    const el = e.target === document ? (document.scrollingElement || document.documentElement) : e.target;
    if (!el || typeof el.scrollTop !== 'number') return;
    const maxY = Math.max(0, (el.scrollHeight || 0) - (el.clientHeight || window.innerHeight));
    const y = Math.min(maxY, Math.max(0, el.scrollTop));
    if (y <= 16) { post('show'); lastScrollY = y; return; }
    if (maxY > 0 && y >= maxY - 24) { post('hide'); lastScrollY = y; return; }
    const dy = y - lastScrollY;
    if (dy > 6) { post('hide'); lastScrollY = y; }
    else if (dy < -10) { post('show'); lastScrollY = y; }
  }, { capture: true, passive: true });
})();`
			cx.StartAnimation(core.Spring(offset, 0, core.SpringConfig{Stiffness: 320, Damping: 30, Mass: 1}), nil)

			return core.View{
				TestID: "mobile-preview-overlay",
				StyleFunc: func() core.Style {
					return core.Style{
						Position:   core.Absolute,
						Top:        core.Pt(0),
						Right:      core.Pt(0),
						Bottom:     core.Pt(0),
						Left:       core.Pt(0),
						Background: themeColor(cx, "gv-canvas"),
						Animated:   &core.AnimatedStyle{TranslateY: offset},
					}
				},
				Children: []core.Node{
					// Top floating header bar (Telegram-style: × | domain pill | ⋯)
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Padding: core.Edges{
									Top:    core.Insets(cx).Top + 6,
									Left:   14,
									Right:  14,
									Bottom: 10,
								},
								Direction:  core.Row,
								AlignItems: core.AlignCenter,
								Gap:        10,
								Background: themeColor(cx, "gv-card"),
							}
						},
						Children: []core.Node{
							core.View{
								Role:    core.RoleButton,
								Class:   "w-[38px] h-[38px] rounded-full bg-gv-fill items-center justify-center active:opacity-70",
								OnPress: func(core.PressEvent) { m.PreviewModal.Set(nil) },
								Children: []core.Node{
									icon(lucide.X(), 18, "text-gv-fg"),
								},
							},
							core.View{
								Class: "flex-1 h-[38px] px-4 rounded-full bg-gv-fill items-center justify-center",
								Children: []core.Node{
									core.Text{
										MaxLines:    1,
										Class:       "text-[15px] font-medium text-gv-fg",
										ContentFunc: hostLabel,
									},
								},
							},
							ui.Menu{
								Label:     "更多操作",
								Placement: core.PlaceBottom,
								Align:     core.AlignEnd,
								Face: core.View{
									Class: "w-[38px] h-[38px] rounded-full bg-gv-fill items-center justify-center active:opacity-70",
									Children: []core.Node{
										icon(lucide.Ellipsis(), 18, "text-gv-fg"),
									},
								},
								Children: []core.Node{
									ui.MenuItem{Text: "刷新页面", Icon: lucide.RotateCw, OnSelect: m.ModalWebRef.Reload},
									ui.MenuItem{Text: "复制链接", Icon: lucide.Copy, OnSelect: func() {
										u := activeURL()
										cx.SetClipboard(u)
										m.ToastInfo("已复制链接", u)
									}},
									ui.MenuItem{Text: "在浏览器中打开", Icon: lucide.ExternalLink, OnSelect: func() {
										cx.OpenURL(activeURL(), nil)
									}},
								},
							},
						},
					},
					core.View{Class: "h-px bg-gv-line-soft"},
					// Full-bleed WebKit surface
					core.WebView{
						Ref:                             &m.ModalWebRef,
						Source:                          core.WebSrc(target.URL),
						InjectedJavaScriptBeforeContent: scrollWatcherJS,
						BackForwardGestures:             true,
						MessageOrigins:                  []string{"*"},
						OnMessage: func(data string) {
							switch data {
							case "kept-bar:hide":
								setBarHidden(true)
							case "kept-bar:show":
								setBarHidden(false)
							}
						},
						Style: core.Style{FlexGrow: 1, Width: core.Pct(100)},
						OnLoadStart: func(nav core.WebNavigation) {
							m.ModalLoad.Set(true)
							setBarHidden(false)
							if nav.URL != "" {
								m.ModalNavURL.Set(nav.URL)
								m.QuickURL.Set(nav.URL)
							}
							m.ModalBack.Set(nav.CanGoBack)
							m.ModalFwd.Set(nav.CanGoForward)
						},
						OnLoad: func(nav core.WebNavigation) {
							m.ModalLoad.Set(false)
							if nav.URL != "" {
								m.ModalNavURL.Set(nav.URL)
								m.QuickURL.Set(nav.URL)
								m.QuickFolder.Set(keptcore.SuggestFolder(nav.URL, m.Nodes.Get()))
							}
							if nav.Title != "" {
								m.ModalTitle.Set(nav.Title)
								m.QuickTitle.Set(nav.Title)
							}
							m.ModalBack.Set(nav.CanGoBack)
							m.ModalFwd.Set(nav.CanGoForward)
						},
						OnNavigationStateChange: func(nav core.WebNavigation) {
							m.ModalBack.Set(nav.CanGoBack)
							m.ModalFwd.Set(nav.CanGoForward)
							if nav.URL != "" {
								m.ModalNavURL.Set(nav.URL)
								m.QuickURL.Set(nav.URL)
							}
							if nav.Title != "" {
								m.ModalTitle.Set(nav.Title)
								m.QuickTitle.Set(nav.Title)
							}
						},
					},
					// Bottom floating pill toolbar (Telegram-style: < | > | Share | Bookmark | Safari)
					core.View{
						PointerEvents: core.PointerEventsBoxNone,
						StyleFunc: func() core.Style {
							return core.Style{
								Position:   core.Absolute,
								Left:       core.Pt(20),
								Right:      core.Pt(20),
								Bottom:     core.Pt(core.Insets(cx).Bottom + 10),
								AlignItems: core.AlignCenter,
								Animated:   &core.AnimatedStyle{TranslateY: barOffset},
							}
						},
						Children: []core.Node{
							core.View{
								Class: "w-full h-[58px] rounded-full bg-gv-card border border-gv-line flex-row items-center justify-around px-2",
								Children: []core.Node{
									ui.Button{Icon: lucide.ChevronLeft, Label: "后退", Variant: ui.ButtonGhost, Side: 46, IconSize: 26,
										Disabled: func() bool { return !m.ModalBack.Get() },
										Tint:     func() core.Color { return themeColor(cx, "gv-fg") },
										OnPress:  m.ModalWebRef.GoBack},
									ui.Button{Icon: lucide.ChevronRight, Label: "前进", Variant: ui.ButtonGhost, Side: 46, IconSize: 26,
										Disabled: func() bool { return !m.ModalFwd.Get() },
										Tint:     func() core.Color { return themeColor(cx, "gv-fg") },
										OnPress:  m.ModalWebRef.GoForward},
									ui.Button{Icon: lucide.Share, Label: "分享", Variant: ui.ButtonGhost, Side: 46, IconSize: 24,
										Tint: func() core.Color { return themeColor(cx, "gv-fg") },
										OnPress: func() {
											cx.Share(core.ShareOptions{Text: activeURL()}, nil)
										}},
									ui.Button{Icon: lucide.Bookmark, Label: "收藏", Variant: ui.ButtonGhost, Side: 46, IconSize: 24,
										Tint: func() core.Color {
											if isSaved() {
												return themeColor(cx, "gv-accent")
											}
											return themeColor(cx, "gv-fg")
										},
										OnPress: func() {
											if existing := findExisting(); existing != nil {
												m.PreviewModal.Set(nil)
												m.StartEdit(*existing)
												return
											}
											u := activeURL()
											title := m.QuickTitle.Get()
											if strings.TrimSpace(title) == "" {
												title = m.ModalTitle.Get()
											}
											m.EditingID.Set("")
											m.QuickURL.Set(u)
											m.QuickTitle.Set(title)
											m.QuickFolder.Set(keptcore.SuggestFolder(u, m.Nodes.Get()))
											m.QuickNote.Set("")
											m.PreviewModal.Set(nil)
											m.QuickOpen.Set(true)
										}},
									ui.Button{Icon: lucide.Compass, Label: "Safari 打开", Variant: ui.ButtonGhost, Side: 46, IconSize: 25,
										Tint:    func() core.Color { return themeColor(cx, "gv-fg") },
										OnPress: func() { cx.OpenURL(activeURL(), nil) }},
								},
							},
						},
					},
				},
			}
		},
	}
}

// ── Mobile Settings Root & Subpages ──────────────────────────────────────────

func mobileSettingsPage(cx *core.Scope, m *AppModel, nav *base.Nav[mobileRoute]) base.NavPage {
	var scrollRef core.Ref
	return ui.NavPage(cx, base.NavPage{
		Title: "设置",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				iosSection("通用", "开启后将自动抓取并缓存站点图标；内网或失败站点自动回退为首字母徽章。",
					iosSelectRow(cx, "界面主题", []ui.Option[string]{
						{Value: "system", Label: "跟随系统"},
						{Value: "light", Label: "浅色"},
						{Value: "dark", Label: "深色"},
					}, func() string { return m.Metadata.Get().Appearance }, func(v string) {
						m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
							p.Appearance = v
							return p
						})
						m.ApplyAppearance(cx)
					}),
					iosSwitchRow("显示网站图标", func() bool { return m.Metadata.Get().ShowFavicons }, m.SetShowFavicons),
					iosActionRow("清除图标缓存", "text-gv-accent", func() {
						if m.Favicons != nil {
							m.Favicons.ClearCache()
							m.FaviconTick.Set(m.FaviconTick.Get() + 1)
						}
						m.ToastInfo("已清除网站图标缓存", "")
					}),
				),
				iosSection("同步与数据", "",
					iosNavRow(lucide.RefreshCw, 0x2f6fe4, "同步服务", func() string {
						if m.Config.Get().SyncProvider == keptcore.ProviderGist {
							return "GitHub Gist"
						}
						return "WebDAV"
					}, func() {
						nav.Push(mobileRoute{Kind: "settings-sync", Title: "同步服务"})
					}),
					iosNavRow(lucide.FileText, 0x14a38b, "配置文件", nil, func() {
						nav.Push(mobileRoute{Kind: "settings-config", Title: "配置文件"})
					}),
					iosNavRow(lucide.Clipboard, 0xf08a0a, "剪贴板监听", func() string { return "启动自动检测" }, func() {
						nav.Push(mobileRoute{Kind: "settings-clipboard", Title: "剪贴板监听"})
					}),
				),
				iosSection("关于", "",
					iosInfoRow("版本", appVersionLabel),
					iosNavRow(nil, 0, "GitHub Releases", nil, func() {
						cx.OpenURL("https://github.com/JohnBebee01/kept/releases", nil)
					}),
				),
			),
		},
	}, ui.NavHeader{Title: "设置", Scroll: &scrollRef})
}

func mobileSettingsSyncPage(cx *core.Scope, m *AppModel) base.NavPage {
	var scrollRef core.Ref
	// Isolate provider state so typing into credential fields (which mutates m.Config)
	// never triggers core.Dynamic to unmount/destroy the active UITextField.
	provider := core.NewSignal(cx, m.Config.Get().SyncProvider)
	return ui.NavPage(cx, base.NavPage{
		Title: "同步服务",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				iosSection("服务商", "兼容 GistBookmarkSync 协议（gist-bookmark-sync/bookmarks.json）。",
					iosSelectRow(cx, "同步方式", []ui.Option[keptcore.SyncProvider]{
						{Value: keptcore.ProviderWebDAV, Label: "WebDAV"},
						{Value: keptcore.ProviderGist, Label: "GitHub Gist"},
					}, provider.Get, func(p keptcore.SyncProvider) {
						cx.AnimateLayout(core.LayoutEaseInEaseOutPreset)
						provider.Set(p)
						m.SwitchProvider(p)
					}),
				),
				core.Dynamic(func(cx *core.Scope) core.Node {
					if provider.Get() == keptcore.ProviderGist {
						return iosSection("GitHub Gist 凭据", "",
							iosFieldRow(cx, "Token", "需包含 gist 权限", true, core.KeyboardDefault, func() string { return m.Config.Get().GitHubToken }, func(v string) {
								cfg := m.Config.Get(); cfg.GitHubToken = v; m.Config.Set(cfg)
							}),
							iosFieldRow(cx, "Gist ID", "输入 Gist ID", false, core.KeyboardDefault, func() string { return m.Config.Get().GistID }, func(v string) {
								cfg := m.Config.Get(); cfg.GistID = v; m.Config.Set(cfg)
							}),
							iosFieldRow(cx, "文件名", "如 bookmarks", false, core.KeyboardDefault, func() string { return m.Config.Get().GistFileName }, func(v string) {
								cfg := m.Config.Get(); cfg.GistFileName = v; m.Config.Set(cfg)
							}),
						)
					}
					return iosSection("WebDAV 凭据", "路径：gist-bookmark-sync/bookmarks.json",
						iosSelectRow(cx, "协议", []ui.Option[string]{
							{Value: "https", Label: "https://"},
							{Value: "http", Label: "http://"},
						}, func() string { return m.Config.Get().WebDAVProtocol }, func(v string) {
							cfg := m.Config.Get(); cfg.WebDAVProtocol = v; m.Config.Set(cfg)
						}),
						iosFieldRow(cx, "域名", "pan.example.com", false, core.KeyboardURL, func() string { return m.Config.Get().WebDAVURL }, func(v string) {
							cfg := m.Config.Get(); cfg.WebDAVURL = v; m.Config.Set(cfg)
						}),
						iosFieldRow(cx, "用户名", "WebDAV 账号", false, core.KeyboardEmail, func() string { return m.Config.Get().WebDAVUsername }, func(v string) {
							cfg := m.Config.Get(); cfg.WebDAVUsername = v; m.Config.Set(cfg)
						}),
						iosFieldRow(cx, "密码", "应用密码", true, core.KeyboardDefault, func() string { return m.Config.Get().WebDAVPassword }, func(v string) {
							cfg := m.Config.Get(); cfg.WebDAVPassword = v; m.Config.Set(cfg)
						}),
					)
				}),
				iosSection("策略", "随行同步开启后，主源推送成功且备用源已配置时自动镜像备份。",
					iosSelectRow(cx, "定时拉取", []ui.Option[int]{
						{Value: 0, Label: "仅手动"},
						{Value: 5, Label: "每 5 分钟"},
						{Value: 15, Label: "每 15 分钟"},
						{Value: 30, Label: "每 30 分钟"},
						{Value: 60, Label: "每 1 小时"},
					}, func() int { return m.Config.Get().SyncIntervalMinutes }, func(mins int) {
						cfg := m.Config.Get(); cfg.SyncIntervalMinutes = mins; m.Config.Set(cfg); m.PersistConfig()
					}),
					iosSwitchRow("修改后自动推送", func() bool { return m.Metadata.Get().AutoSyncOnChange }, func(on bool) {
						m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
							p.AutoSyncOnChange = on
							return p
						})
					}),
					iosSwitchRow("随行同步（镜像备份）", func() bool { return m.Config.Get().AdvancedConcurrentSync }, func(on bool) {
						cfg := m.Config.Get(); cfg.AdvancedConcurrentSync = on; m.Config.Set(cfg); m.PersistConfig()
					}),
				),
				core.Dynamic(func(*core.Scope) core.Node {
					meta := m.Metadata.Get()
					footer := "任意修改都会先拉取合并远端，再推送以防覆盖。"
					if meta.LastSyncDate != nil {
						footer = fmt.Sprintf("上次同步：%s", meta.LastSyncDate.Local().Format("15:04:05"))
						if meta.LastSyncSummary != "" {
							footer += " · " + meta.LastSyncSummary
						}
					}
					return iosSection("同步操作", footer,
						iosSyncActionRow(cx, "测试连接", "已连接", m.TestOpStatus.Get, func() {
							m.PersistConfig()
							m.TestConnection()
						}),
						iosSyncActionRow(cx, "从远端拉取", "已拉取", m.PullOpStatus.Get, func() {
							m.PersistConfig()
							m.PullRemote(false, false)
						}),
						iosSyncActionRow(cx, "推送到远端", "已推送", m.PushOpStatus.Get, func() {
							m.PersistConfig()
							m.PushRemote(false)
						}),
					)
				}),
				iosSection("历史与快照保留", "超过上限后自动删除最旧记录；WebDAV 模式会同步删除远端多余版本文件。",
					core.View{
						Class: "flex-row items-center justify-between px-4 min-h-[48px] bg-gv-card",
						Children: []core.Node{
							core.Text{Class: "text-[16px] text-gv-fg", Content: "本地安全快照上限"},
							countStepper(cx, func() int { return m.Metadata.Get().LocalSnapshotLimit() }, 1, 50, m.SetMaxLocalSnapshots),
						},
					},
					core.View{
						Class: "flex-row items-center justify-between px-4 min-h-[48px] bg-gv-card",
						Children: []core.Node{
							core.Text{Class: "text-[16px] text-gv-fg", Content: "远端版本历史上限"},
							countStepper(cx, func() int { return m.Metadata.Get().RemoteVersionLimit() }, 1, 50, m.SetMaxRemoteVersions),
						},
					},
				),
			),
		},
	}, ui.NavHeader{
		Title:  "同步服务",
		Scroll: &scrollRef,
		Trailing: []core.Node{
			ui.Button{Icon: lucide.Check, Label: "保存配置", Variant: ui.ButtonGhost, Side: 32, IconSize: 18,
				OnPress: func() {
					m.PersistConfig()
					m.ToastSuccess("配置已保存", "")
				}},
		},
		Symbols: func() []core.HeaderSymbol {
			return []core.HeaderSymbol{{Name: "checkmark", Label: "保存配置"}}
		},
	})
}

func mobileSettingsConfigPage(cx *core.Scope, m *AppModel) base.NavPage {
	var scrollRef core.Ref
	dlPath := m.DownloadsConfigPath()
	_, dlExists := os.Stat(dlPath)
	rows := []core.Node{
		iosActionRow("导入配置 JSON…", "text-gv-accent font-medium", func() {
			cx.PickFiles(core.PickFilesOptions{Title: "选择 bookmark-sync-config.json", Types: []string{".json"}}, func(files []core.File, err error) {
				if err != nil || len(files) == 0 {
					return
				}
				m.ImportConfigFromPath(files[0].Path)
			})
		}),
	}
	if dlExists == nil {
		rows = append(rows, iosActionRow("从下载目录导入", "text-gv-fg", func() {
			m.ImportConfigFromPath(dlPath)
		}))
	}
	rows = append(rows, iosActionRow("导出同步配置…", "text-gv-fg", func() {
		cx.ChooseSaveDestination(core.SaveOptions{Name: "bookmark-sync-config.json"}, func(path string, err error) {
			if err != nil || path == "" {
				return
			}
			data, _ := json.MarshalIndent(m.Config.Get(), "", "  ")
			if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
				m.ToastError("导出失败", err.Error())
				return
			}
			m.ToastSuccess("配置已导出", path)
		})
	}))
	return ui.NavPage(cx, base.NavPage{
		Title: "配置文件",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				iosSection("bookmark-sync-config.json", "凭据仅保存在本机应用数据目录（权限 0600），不会上传到无关服务。", rows...),
			),
		},
	}, ui.NavHeader{Title: "配置文件", Scroll: &scrollRef})
}

func mobileSettingsClipboardPage(cx *core.Scope, m *AppModel) base.NavPage {
	var scrollRef core.Ref
	return ui.NavPage(cx, base.NavPage{
		Title: "剪贴板监听",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				iosSection("自动检测", "打开 App 时自动读取剪贴板链接并弹窗提示预览收藏；也可在此手动立即读取。",
					iosActionRow("立即读取剪贴板", "text-gv-accent font-medium", m.ReadClipboardNow),
				),
				iosSection("偏好设置", "",
					iosSwitchRow("自动忽略已收藏链接", func() bool { return m.Metadata.Get().IgnoreExistingClipboardURLs }, func(on bool) {
						m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
							p.IgnoreExistingClipboardURLs = on
							return p
						})
					}),
					iosSwitchRow("自动抓取网页标题", func() bool { return m.Metadata.Get().AutoFetchTitle }, func(on bool) {
						m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
							p.AutoFetchTitle = on
							return p
						})
					}),
				),
			),
		},
	}, ui.NavHeader{Title: "剪贴板监听", Scroll: &scrollRef})
}

// ── Mobile Versions Page ─────────────────────────────────────────────────────

func mobileVersionsPage(cx *core.Scope, m *AppModel) base.NavPage {
	var scrollRef core.Ref
	var swipeGroup base.SwipeActionsGroup
	remoteEditing := core.NewSignal(cx, false)
	remoteSelected := core.NewSignalFunc(cx, map[string]bool{}, neverEqual[map[string]bool])
	snapEditing := core.NewSignal(cx, false)
	snapSelected := core.NewSignalFunc(cx, map[string]bool{}, neverEqual[map[string]bool])

	cloneMap := func(src map[string]bool) map[string]bool {
		dst := make(map[string]bool, len(src))
		for k, v := range src {
			if v {
				dst[k] = true
			}
		}
		return dst
	}
	countMap := func(src map[string]bool) int {
		n := 0
		for _, v := range src {
			if v {
				n++
			}
		}
		return n
	}
	selectCircle := func(selected bool) core.Node {
		if selected {
			return core.View{
				Class: "w-[22px] h-[22px] rounded-full bg-gv-accent items-center justify-center shrink-0",
				Children: []core.Node{
					icon(lucide.Check(), 13, "text-white"),
				},
			}
		}
		return core.View{
			Class: "w-[22px] h-[22px] rounded-full border-[1.5px] border-gv-line-strong shrink-0",
		}
	}

	versionRow := func(title, sub string, editing, selected bool, onToggle, onInspect, onRestore, onDelete func()) core.Node {
		if editing {
			return core.View{
				Role:    core.RoleButton,
				Class:   "flex-row items-center gap-3 px-4 min-h-[60px] py-2.5 bg-gv-card active:bg-gv-fill",
				OnPress: func(core.PressEvent) { onToggle() },
				Children: []core.Node{
					selectCircle(selected),
					core.View{
						Class: "flex-1 gap-0.5 overflow-hidden",
						Children: []core.Node{
							core.Text{MaxLines: 1, Class: "text-[16px] font-medium text-gv-fg", Content: title},
							core.Text{MaxLines: 1, Class: "text-[13px] text-gv-fg2 tabular-nums", Content: sub},
						},
					},
				},
			}
		}
		return iosSwipeRow(cx, &swipeGroup, false, []iosSwipeAction{
			{Name: "对比", Icon: lucide.GitCompareArrows, Color: 0x636366, OnPress: onInspect},
			{Name: "恢复", Icon: lucide.ArchiveRestore, Color: 0x0a84ff, OnPress: onRestore},
			{Name: "删除", Icon: lucide.Trash, Color: 0xff3b30, Danger: true, OnPress: onDelete},
		}, core.View{
			Role:    core.RoleButton,
			Class:   "flex-row items-center gap-3 px-4 min-h-[60px] py-2.5 bg-gv-card active:bg-gv-fill",
			OnPress: func(core.PressEvent) { onInspect() },
			Children: []core.Node{
				core.View{
					Class: "flex-1 gap-0.5 overflow-hidden",
					Children: []core.Node{
						core.Text{MaxLines: 1, Class: "text-[16px] font-medium text-gv-fg", Content: title},
						core.Text{MaxLines: 1, Class: "text-[13px] text-gv-fg2 tabular-nums", Content: sub},
					},
				},
				icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
			},
		})
	}

	sectionHeader := func(title string, count int, editing bool, selCount int, badge core.Node, onEnter, onSelectAll, onCancel func(), allSelected bool) core.Node {
		if editing {
			allLabel := "全选"
			if allSelected {
				allLabel = "取消全选"
			}
			return core.View{
				Class: "flex-row items-center justify-between px-4 pb-0.5",
				Children: []core.Node{
					core.Text{Class: "text-[13px] font-medium text-gv-fg2 tabular-nums", Content: fmt.Sprintf("已选 %d / %d", selCount, count)},
					core.View{
						Class: "flex-row items-center gap-3",
						Children: []core.Node{
							core.View{
								Role:    core.RoleButton,
								OnPress: func(core.PressEvent) { onSelectAll() },
								Class:   "active:opacity-50 py-0.5",
								Children: []core.Node{
									core.Text{Class: "text-[13px] font-medium text-gv-accent", Content: allLabel},
								},
							},
							core.View{
								Role:    core.RoleButton,
								OnPress: func(core.PressEvent) { onCancel() },
								Class:   "active:opacity-50 py-0.5",
								Children: []core.Node{
									core.Text{Class: "text-[13px] font-medium text-gv-fg2", Content: "取消"},
								},
							},
						},
					},
				},
			}
		}
		right := []core.Node{}
		if badge != nil {
			right = append(right, badge)
		}
		if count > 0 {
			right = append(right, core.View{
				Role:    core.RoleButton,
				OnPress: func(core.PressEvent) { onEnter() },
				Class:   "active:opacity-50 py-0.5 pl-1",
				Children: []core.Node{
					core.Text{Class: "text-[13px] font-medium text-gv-accent", Content: "选择"},
				},
			})
		}
		return core.View{
			Class: "flex-row items-center justify-between px-4 pb-0.5",
			Children: []core.Node{
				core.Text{Class: "text-[13px] font-medium text-gv-fg2", Content: fmt.Sprintf("%s（%d）", title, count)},
				core.View{Class: "flex-row items-center gap-2.5", Children: right},
			},
		}
	}

	sectionCard := func(rows []core.Node) core.Node {
		var body []core.Node
		first := true
		for _, r := range rows {
			if r == nil {
				continue
			}
			if !first {
				body = append(body, core.View{Class: "h-px ml-4 bg-gv-line-soft"})
			}
			body = append(body, r)
			first = false
		}
		return core.View{
			Class:    "bg-gv-card rounded-[16px] overflow-hidden",
			Style:    core.Style{BorderCurve: core.BorderCurveContinuous},
			Children: body,
		}
	}

	return ui.NavPage(cx, base.NavPage{
		Title: "版本历史",
		Children: []core.Node{
			core.View{
				Class: "flex-1 relative",
				Children: []core.Node{
					iosScrollPage(cx, &scrollRef,
						core.Dynamic(func(cx *core.Scope) core.Node {
							versions := m.RemoteVersions.Get()
							editing := remoteEditing.Get()
							selMap := remoteSelected.Get()
							isWebDAV := m.Config.Get().SyncProvider == keptcore.ProviderWebDAV
							selCount := 0
							for _, v := range versions {
								if selMap[v.File] {
									selCount++
								}
							}
							allSelected := len(versions) > 0 && selCount == len(versions)

							var rows []core.Node
							if !isWebDAV {
								rows = append(rows, core.View{Class: "px-4 py-4", Children: []core.Node{
									core.Text{Class: "text-[15px] text-gv-fg2", Content: "当前为 GitHub Gist 模式，远端版本历史仅在 WebDAV 模式下可用。"},
								}})
							} else if len(versions) == 0 {
								rows = append(rows, core.View{Class: "px-4 py-4", Children: []core.Node{
									core.Text{Class: "text-[15px] text-gv-fg2", Content: "暂无远端版本记录，推送一次后会自动创建版本快照。"},
								}})
							} else {
								for _, v := range versions {
									entry := v
									ts := entry.Timestamp
									if t := entry.ParsedTime(); !t.IsZero() {
										ts = t.Local().Format("2006-01-02 15:04")
									}
									sub := ts
									if entry.Count > 0 {
										sub = fmt.Sprintf("%s · %d 条书签", ts, entry.Count)
									}
									rows = append(rows, versionRow(
										fmt.Sprintf("版本 #%d", entry.DisplaySeq()),
										sub,
										editing,
										selMap[entry.File],
										func() {
											next := cloneMap(remoteSelected.Get())
											if next[entry.File] {
												delete(next, entry.File)
											} else {
												next[entry.File] = true
											}
											remoteSelected.Set(next)
										},
										func() { m.InspectRemoteVersion(entry) },
										func() { m.RestoreRemoteVersion(entry) },
										func() { m.DeleteRemoteVersion(entry) },
									))
								}
							}

							countForHeader := 0
							if isWebDAV {
								countForHeader = len(versions)
							}
							headerNode := sectionHeader(
								"WebDAV 远端版本",
								countForHeader,
								editing && isWebDAV && len(versions) > 0,
								selCount,
								nil,
								func() {
									snapEditing.Set(false)
									snapSelected.Set(map[string]bool{})
									remoteSelected.Set(map[string]bool{})
									remoteEditing.Set(true)
								},
								func() {
									if allSelected {
										remoteSelected.Set(map[string]bool{})
										return
									}
									next := make(map[string]bool, len(versions))
									for _, v := range versions {
										next[v.File] = true
									}
									remoteSelected.Set(next)
								},
								func() {
									remoteEditing.Set(false)
									remoteSelected.Set(map[string]bool{})
								},
								allSelected,
							)
							hint := "点按任意版本可对比差异，向左滑动可对比、恢复或删除。"
							if editing {
								hint = "点按版本可多选，点击底部按钮批量删除。"
							}
							return core.View{
								Class: "gap-1.5",
								Children: []core.Node{
									headerNode,
									sectionCard(rows),
									core.Text{Class: "text-[12px] text-gv-fg3 px-4 pt-0.5 leading-[17px]", Content: hint},
								},
							}
						}),
						core.Dynamic(func(cx *core.Scope) core.Node {
							snaps := m.Metadata.Get().LocalSnapshots
							editing := snapEditing.Get()
							selMap := snapSelected.Get()
							selCount := 0
							for _, s := range snaps {
								if selMap[s.ID] {
									selCount++
								}
							}
							allSelected := len(snaps) > 0 && selCount == len(snaps)

							var rows []core.Node
							if len(snaps) == 0 {
								rows = append(rows, core.View{Class: "px-4 py-4", Children: []core.Node{
									core.Text{Class: "text-[15px] text-gv-fg2", Content: "合并或恢复版本前，系统会自动生成本地回滚快照。"},
								}})
							} else {
								for _, s := range snaps {
									snap := s
									rows = append(rows, versionRow(
										snap.Label,
										fmt.Sprintf("%s · %d 条书签", snap.CreatedAt.Local().Format("2006-01-02 15:04"), snap.Count),
										editing,
										selMap[snap.ID],
										func() {
											next := cloneMap(snapSelected.Get())
											if next[snap.ID] {
												delete(next, snap.ID)
											} else {
												next[snap.ID] = true
											}
											snapSelected.Set(next)
										},
										func() { m.ShowDiff("本地快照："+snap.Label, snap.Nodes) },
										func() { m.RestoreLocalSnapshot(snap) },
										func() { m.DeleteLocalSnapshot(snap.ID) },
									))
								}
							}
							headerNode := sectionHeader(
								"本地安全快照",
								len(snaps),
								editing && len(snaps) > 0,
								selCount,
								nil,
								func() {
									remoteEditing.Set(false)
									remoteSelected.Set(map[string]bool{})
									snapSelected.Set(map[string]bool{})
									snapEditing.Set(true)
								},
								func() {
									if allSelected {
										snapSelected.Set(map[string]bool{})
										return
									}
									next := make(map[string]bool, len(snaps))
									for _, s := range snaps {
										next[s.ID] = true
									}
									snapSelected.Set(next)
								},
								func() {
									snapEditing.Set(false)
									snapSelected.Set(map[string]bool{})
								},
								allSelected,
							)
							return core.View{
								Class: "gap-1.5",
								Children: []core.Node{
									headerNode,
									sectionCard(rows),
								},
							}
						}),
					),
					core.Dynamic(func(cx *core.Scope) core.Node {
						rEdit := remoteEditing.Get()
						sEdit := snapEditing.Get()
						if !rEdit && !sEdit {
							return nil
						}
						count := 0
						busy := false
						var onDelete func()
						if rEdit {
							selMap := remoteSelected.Get()
							files := make([]string, 0, countMap(selMap))
							for _, v := range m.RemoteVersions.Get() {
								if selMap[v.File] {
									files = append(files, v.File)
								}
							}
							count = len(files)
							busy = m.VersionsBusy.Get()
							onDelete = func() {
								m.DeleteRemoteVersions(files, func() {
									remoteEditing.Set(false)
									remoteSelected.Set(map[string]bool{})
								})
							}
						} else {
							selMap := snapSelected.Get()
							ids := make([]string, 0, countMap(selMap))
							for _, s := range m.Metadata.Get().LocalSnapshots {
								if selMap[s.ID] {
									ids = append(ids, s.ID)
								}
							}
							count = len(ids)
							onDelete = func() {
								m.DeleteLocalSnapshots(ids, func() {
									snapEditing.Set(false)
									snapSelected.Set(map[string]bool{})
								})
							}
						}
						label := "请选择要删除的项"
						btnClass := "flex-row items-center justify-center gap-2 h-[48px] rounded-full bg-gv-card border border-gv-line opacity-60"
						textClass := "text-[16px] font-semibold text-gv-fg2"
						if count > 0 && !busy {
							label = fmt.Sprintf("删除已选 (%d)", count)
							btnClass = "flex-row items-center justify-center gap-2 h-[48px] rounded-full bg-gv-danger active:opacity-80"
							textClass = "text-[16px] font-semibold text-white"
						} else if busy {
							label = "正在删除…"
						}
						return core.View{
							Class: "absolute left-4 right-4",
							StyleFunc: func() core.Style {
								return core.Style{Bottom: core.Pt(ui.TabBarInset(cx) + 12)}
							},
							Children: []core.Node{
								core.View{
									Role:  core.RoleButton,
									Class: btnClass,
									Style: core.Style{BorderCurve: core.BorderCurveContinuous},
									OnPress: func(core.PressEvent) {
										if count > 0 && !busy {
											onDelete()
										}
									},
									Children: []core.Node{
										core.Text{Class: textClass, Content: label},
									},
								},
							},
						}
					}),
				},
			},
		},
	}, ui.NavHeader{
		Title:  "版本历史",
		Scroll: &scrollRef,
		Trailing: []core.Node{
			ui.Button{Icon: lucide.RefreshCw, Label: "刷新远端", Variant: ui.ButtonGhost, Side: 32, IconSize: 17,
				Busy: m.VersionsBusy.Get, OnPress: m.RefreshRemoteVersions},
			ui.Button{Icon: lucide.Plus, Label: "创建本地快照", Variant: ui.ButtonGhost, Side: 32, IconSize: 19,
				OnPress: func() {
					m.CreateLocalSnapshot("手动快照 "+time.Now().Format("01-02 15:04"), false)
				}},
		},
		Symbols: func() []core.HeaderSymbol {
			return []core.HeaderSymbol{
				{Name: "arrow.clockwise", Label: "刷新远端"},
				{Name: "plus", Label: "创建本地快照"},
			}
		},
	})
}

// ── Mobile Cleanup & Logs Pages ──────────────────────────────────────────────

func mobileCleanupPage(cx *core.Scope, m *AppModel) base.NavPage {
	var scrollRef core.Ref
	return ui.NavPage(cx, base.NavPage{
		Title: "重复与整理",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				core.Dynamic(func(cx *core.Scope) core.Node {
					nodes := m.Nodes.Get()
					groups := keptcore.BuildDuplicateGroups(nodes)
					tracking := keptcore.FindTrackingBookmarks(nodes)
					empties := keptcore.FindEmptyFolders(nodes)

					var optRows []core.Node
					if len(tracking) > 0 {
						optRows = append(optRows, iosActionRow(fmt.Sprintf("净化追踪参数（%d 条）", len(tracking)), "text-gv-accent", m.CleanAllTrackingParams))
					}
					if len(empties) > 0 {
						optRows = append(optRows, iosActionRow(fmt.Sprintf("删除空文件夹（%d 个）", len(empties)), "text-gv-danger", m.DeleteAllEmptyFolders))
					}
					if len(optRows) == 0 {
						optRows = append(optRows, core.View{Class: "px-4 py-4", Children: []core.Node{
							core.Text{Class: "text-[15px] text-gv-fg2", Content: "未发现需要清理的冗余项。"},
						}})
					}

					var dupRows []core.Node
					if len(groups) == 0 {
						dupRows = append(dupRows, core.View{Class: "px-4 py-4", Children: []core.Node{
							core.Text{Class: "text-[15px] text-gv-fg2", Content: "未发现完全重复的链接。"},
						}})
					} else {
						for _, g := range groups {
							group := g
							dupRows = append(dupRows, core.View{
								Class: "flex-row items-center gap-3 px-4 min-h-[56px] py-2.5",
								Children: []core.Node{
									siteBadge(m, group.Items[0].Monogram(), group.Items[0].URL, group.Items[0].Host(), 30, false),
									core.View{
										Class: "flex-1 gap-0.5 overflow-hidden",
										Children: []core.Node{
											core.Text{MaxLines: 1, Class: "text-[15px] font-medium text-gv-fg", Content: fmt.Sprintf("%s（%d 条）", group.Items[0].Title, len(group.Items))},
											core.Text{MaxLines: 1, Class: "text-[12.5px] text-gv-fg2", Content: group.Key},
										},
									},
									ui.Button{Text: "清理", Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: func() { m.DedupeGroup(group) }},
								},
							})
						}
					}

					busy := m.LinkCheckBusy.Get()
					mode := m.LinkCheckMode.Get()
					activeFilter := m.LinkCheckFilter.Get()
					btnLabel := "开始检测失效链接"
					if busy {
						btnLabel = fmt.Sprintf("检测中 %d / %d（点击停止）", m.LinkCheckDone.Get(), m.LinkCheckTotal.Get())
					}

					filterChip := func(key, label string, count int) core.Node {
						on := activeFilter == key
						return core.View{
							Role:    core.RoleButton,
							OnPress: func(core.PressEvent) {
								cx.AnimateLayout(core.LayoutEaseInEaseOutPreset)
								m.LinkCheckFilter.Set(key)
							},
							ClassFunc: func() string {
								if on {
									return "flex-1 h-[32px] rounded-[8px] bg-gv-card items-center justify-center px-1"
								}
								return "flex-1 h-[32px] rounded-[8px] items-center justify-center px-1"
							},
							Children: []core.Node{
								core.Text{
									MaxLines: 1,
									StyleFunc: func() core.Style {
										c := themeColor(cx, "gv-fg2")
										fw := core.FontWeight(500)
										if on {
											c = themeColor(cx, "gv-fg")
											fw = 600
										}
										return core.Style{FontSize: 12.5, FontWeight: fw, Color: c}
									},
									Content: fmt.Sprintf("%s %d", label, count),
								},
							},
						}
					}

					var resultBlocks []core.Node
					if mode == "domain" {
						dResults := m.DomainCheckResults.Get()
						if len(dResults) > 0 {
							var okList, warnList, brokenList, skipList []keptcore.DomainCheckResult
							for _, r := range dResults {
								switch r.Status {
								case keptcore.LinkOK:
									okList = append(okList, r)
								case keptcore.LinkWarn:
									warnList = append(warnList, r)
								case keptcore.LinkBroken:
									brokenList = append(brokenList, r)
								default:
									skipList = append(skipList, r)
								}
							}
							var shown []keptcore.DomainCheckResult
							switch activeFilter {
							case "warn":
								shown = warnList
							case "ok":
								shown = okList
							case "skipped":
								shown = skipList
							default:
								shown = brokenList
							}
							var rows []core.Node
							rows = append(rows, core.View{
								Class: "px-3 py-2.5",
								Children: []core.Node{
									core.View{
										Class: "flex-row items-center p-1 rounded-[10px] bg-gv-fill gap-0.5",
										Children: []core.Node{
											filterChip("broken", "失效", len(brokenList)),
											filterChip("warn", "待确认", len(warnList)),
											filterChip("ok", "正常", len(okList)),
											filterChip("skipped", "跳过IP", len(skipList)),
										},
									},
								},
							})
							if len(shown) == 0 {
								rows = append(rows, core.View{Class: "px-4 py-4", Children: []core.Node{
									core.Text{Class: "text-[14.5px] text-gv-fg2", Content: "该分类下暂无域名"},
								}})
							} else {
								limit := len(shown)
								if limit > 80 {
									limit = 80
								}
								for _, r := range shown[:limit] {
									res := r
									color := themeColor(cx, "gv-fg3")
									switch res.Status {
									case keptcore.LinkBroken:
										color = themeColor(cx, "gv-danger")
									case keptcore.LinkWarn:
										color = themeColor(cx, "gv-warn")
									case keptcore.LinkOK:
										color = themeColor(cx, "gv-success")
									}
									rows = append(rows, core.View{
										Role:    core.RoleButton,
										Class:   "flex-row items-center gap-3 px-4 min-h-[56px] py-2.5 active:bg-gv-fill",
										OnPress: func(core.PressEvent) { m.OpenQuickPreview(res.ProbeURL, res.Domain) },
										Children: []core.Node{
											siteBadge(m, strings.ToUpper(res.Domain[:1]), res.ProbeURL, res.Domain, 28, res.Status == keptcore.LinkSkipped),
											core.View{
												Class: "flex-1 gap-0.5 overflow-hidden",
												Children: []core.Node{
													core.Text{MaxLines: 1, Class: "text-[15px] font-medium text-gv-fg", Content: fmt.Sprintf("%s（%d 条）", res.Domain, res.BookmarkCount())},
													core.Text{MaxLines: 1, Style: core.Style{FontSize: 12.5, Color: color}, Content: res.Reason},
												},
											},
											icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
										},
									})
								}
							}
							resultBlocks = append(resultBlocks, iosSection("检测结果（按域名）", "点击任意域名可在全屏预览中确认是否仍可访问。", rows...))
						}
					} else {
						uResults := m.LinkCheckResults.Get()
						if len(uResults) > 0 {
							var okList, warnList, brokenList, skipList []keptcore.LinkCheckResult
							for _, r := range uResults {
								switch r.Status {
								case keptcore.LinkOK:
									okList = append(okList, r)
								case keptcore.LinkWarn:
									warnList = append(warnList, r)
								case keptcore.LinkBroken:
									brokenList = append(brokenList, r)
								default:
									skipList = append(skipList, r)
								}
							}
							var shown []keptcore.LinkCheckResult
							switch activeFilter {
							case "warn":
								shown = warnList
							case "ok":
								shown = okList
							case "skipped":
								shown = skipList
							default:
								shown = brokenList
							}
							var rows []core.Node
							rows = append(rows, core.View{
								Class: "px-3 py-2.5",
								Children: []core.Node{
									core.View{
										Class: "flex-row items-center p-1 rounded-[10px] bg-gv-fill gap-0.5",
										Children: []core.Node{
											filterChip("broken", "失效", len(brokenList)),
											filterChip("warn", "待确认", len(warnList)),
											filterChip("ok", "正常", len(okList)),
											filterChip("skipped", "跳过IP", len(skipList)),
										},
									},
								},
							})
							if len(shown) == 0 {
								rows = append(rows, core.View{Class: "px-4 py-4", Children: []core.Node{
									core.Text{Class: "text-[14.5px] text-gv-fg2", Content: "该分类下暂无链接"},
								}})
							} else {
								limit := len(shown)
								if limit > 80 {
									limit = 80
								}
								for _, r := range shown[:limit] {
									res := r
									color := themeColor(cx, "gv-fg3")
									switch res.Status {
									case keptcore.LinkBroken:
										color = themeColor(cx, "gv-danger")
									case keptcore.LinkWarn:
										color = themeColor(cx, "gv-warn")
									case keptcore.LinkOK:
										color = themeColor(cx, "gv-success")
									}
									rows = append(rows, core.View{
										Role:    core.RoleButton,
										Class:   "flex-row items-center gap-3 px-4 min-h-[56px] py-2.5 active:bg-gv-fill",
										OnPress: func(core.PressEvent) { m.OpenQuickPreview(res.Item.URL, res.Item.Title) },
										Children: []core.Node{
											siteBadge(m, res.Item.Monogram(), res.Item.URL, res.Item.Host(), 28, res.Status == keptcore.LinkSkipped),
											core.View{
												Class: "flex-1 gap-0.5 overflow-hidden",
												Children: []core.Node{
													core.Text{MaxLines: 1, Class: "text-[15px] font-medium text-gv-fg", Content: res.Item.Title},
													core.Text{MaxLines: 1, Style: core.Style{FontSize: 12.5, Color: color}, Content: res.Reason},
												},
											},
											icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
										},
									})
								}
							}
							resultBlocks = append(resultBlocks, iosSection("检测结果（逐条链接）", "点击任意链接可在全屏预览中确认。", rows...))
						}
					}

					children := []core.Node{
						iosSection("数据概览", "",
							iosInfoRow("书签总数", func() string { return fmt.Sprintf("%d", keptcore.CountBookmarks(nodes)) }),
							iosInfoRow("完全重复", func() string { return fmt.Sprintf("%d 组", len(groups)) }),
							iosInfoRow("追踪参数", func() string { return fmt.Sprintf("%d 条", len(tracking)) }),
							iosInfoRow("空文件夹", func() string { return fmt.Sprintf("%d 个", len(empties)) }),
						),
						iosSection("失效链接检测", "默认按域名去重探测，并自动跳过全部 IP 地址。",
							iosSelectRow(cx, "检测模式", []ui.Option[string]{
								{Value: "domain", Label: "按域名"},
								{Value: "url", Label: "按链接"},
							}, m.LinkCheckMode.Get, func(v string) {
								if !busy {
									m.LinkCheckMode.Set(v)
								}
							}),
							iosSwitchRow("跳过全部 IP 地址", m.LinkCheckSkipLAN.Get, m.LinkCheckSkipLAN.Set),
							iosActionRow(btnLabel, "text-gv-accent font-medium", func() {
								if busy {
									m.StopLinkCheck()
								} else {
									m.StartLinkCheck()
								}
							}),
						),
					}
					children = append(children, resultBlocks...)
					children = append(children,
						iosSection("优化建议", "", optRows...),
						iosSection("完全重复链接", "", dupRows...),
					)
					return core.View{Class: "gap-6", Children: children}
				}),
			),
		},
	}, ui.NavHeader{Title: "重复与整理", Scroll: &scrollRef})
}

func mobileLogsPage(cx *core.Scope, m *AppModel) base.NavPage {
	var scrollRef core.Ref
	return ui.NavPage(cx, base.NavPage{
		Title: "同步日志",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				core.Dynamic(func(cx *core.Scope) core.Node {
					logs := m.Metadata.Get().SyncLogs
					var rows []core.Node
					if len(logs) == 0 {
						return iosEmptyState(lucide.FileText, "暂无同步记录", "每次拉取或推送完成后，结果会自动记录在这里。", "", nil)
					}
						for _, l := range logs {
							glyph := lucide.CircleCheck()
							color := themeColor(cx, "gv-success")
							if l.Status != "ok" {
								glyph = lucide.CircleX()
								color = themeColor(cx, "gv-danger")
							}
							rows = append(rows, core.View{
								Class: "flex-row items-center gap-3 px-4 min-h-[56px] py-2.5",
								Children: []core.Node{
									iconColor(glyph, 18, color),
									core.View{
										Class: "flex-1 gap-0.5 overflow-hidden",
										Children: []core.Node{
											core.Text{Class: "text-[15px] font-medium text-gv-fg", Content: l.Summary},
											core.Text{Class: "text-[12.5px] text-gv-fg2", Content: fmt.Sprintf("%s · %s · %s", l.Provider.DisplayName(), l.Mode, l.Time.Local().Format("01-02 15:04:05"))},
										},
									},
								},
							})
						}
					return core.View{
						Class: "gap-6",
						Children: []core.Node{
							iosSection(fmt.Sprintf("记录（%d）", len(logs)), "", rows...),
							core.Show{
								When: func() bool { return len(logs) > 0 },
								Then: func(*core.Scope) core.Node {
									return iosSection("", "",
										iosActionRow("清空同步日志", "text-gv-danger", func() {
											m.ConfirmDanger("清空同步日志", "确定清空全部同步历史记录？", "清空", func() {
												m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
													p.SyncLogs = []keptcore.SyncLogEntry{}
													return p
												})
											})
										}),
									)
								},
							},
						},
					}
				}),
			),
		},
	}, ui.NavHeader{Title: "同步日志", Scroll: &scrollRef})
}
