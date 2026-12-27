package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

func bookmarkListView(cx *core.Scope, m *AppModel) core.Node {
	focused := core.NewSignal(cx, false)
	return core.View{
		Class: "bg-gv-list overflow-hidden",
		StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(core.Points(m.ListW.Get())), FlexShrink: core.NoShrink}
		},
		Children: []core.Node{
			// Search & Sort row (exact GoVault styling)
			core.View{
				Class: "flex-row items-center gap-1.5 px-3 py-2.5",
				Children: []core.Node{
					core.View{
						ClassFunc: func() string {
							if focused.Get() {
								return "flex-1 flex-row items-center gap-1.5 h-[30px] pl-2.5 pr-1.5 rounded-[8px] bg-gv-card border border-gv-accent"
							}
							return "flex-1 flex-row items-center gap-1.5 h-[30px] pl-2.5 pr-1.5 rounded-[8px] bg-gv-fill border border-transparent"
						},
						Children: []core.Node{
							icon(lucide.Search(), 13, "text-gv-fg3"),
							base.Input{
								Ref:           &m.SearchRef,
								Placeholder:   "搜索书签、域名或备注",
								NoAutoCorrect: true,
								Role:          core.RoleSearchField,
								Value:         m.Search.Get,
								OnChange:      m.Search.Set,
								OnFocus:       func() { focused.Set(true) },
								OnBlur:        func() { focused.Set(false) },
								Class:         "flex-1 h-full text-[13px] text-gv-fg",
								StyleFunc: func() core.Style {
									return core.Style{
										PlaceholderColor: themeColor(cx, "gv-fg3"),
										CaretColor:       themeColor(cx, "gv-accent"),
										Background:       core.Transparent,
										BorderWidth:      0,
									}
								},
							},
							core.Show{
								When: func() bool { return m.Search.Get() == "" },
								Then: func(cx *core.Scope) core.Node { return keycap(cx.KeyLabel("mod+f")) },
							},
							core.Show{
								When: func() bool { return m.Search.Get() != "" },
								Then: func(cx *core.Scope) core.Node {
									return ui.Button{
										Icon: lucide.CircleX, Label: "清除搜索", Variant: ui.ButtonGhost, Side: 20, IconSize: 13,
										Tint: func() core.Color { return themeColor(cx, "gv-fg3") },
										OnPress: func() { m.Search.Set("") },
									}
								},
							},
						},
					},
					ui.Menu{
						Label:     "排序",
						Placement: core.PlaceBottom,
						Align:     core.AlignEnd,
						Face: core.View{
							Class:    "w-[28px] h-[28px] rounded-[7px] items-center justify-center hover:bg-gv-fill",
							Children: []core.Node{icon(lucide.ArrowUpDown(), 14, "text-gv-fg2")},
						},
						Children: []core.Node{
							ui.MenuItem{Text: "名称 (A–Z)", Checked: func() bool { return m.Sort.Get() == SortNameAsc }, OnSelect: func() { m.Sort.Set(SortNameAsc) }},
							ui.MenuItem{Text: "名称 (Z–A)", Checked: func() bool { return m.Sort.Get() == SortNameDesc }, OnSelect: func() { m.Sort.Set(SortNameDesc) }},
							ui.MenuItem{Text: "最近添加", Checked: func() bool { return m.Sort.Get() == SortRecent }, OnSelect: func() { m.Sort.Set(SortRecent) }},
							ui.MenuItem{Text: "按域名", Checked: func() bool { return m.Sort.Get() == SortHost }, OnSelect: func() { m.Sort.Set(SortHost) }},
						},
					},
				},
			},
			// Compact host-type filter strip (全部 / 仅域名 / 仅 IP)
			core.Show{
				When: func() bool { return m.Filter.Get().Kind != FilterInbox },
				Then: func(cx *core.Scope) core.Node {
					pill := func(key, label string) core.Node {
						isOn := func() bool { return m.HostFilter.Get() == key }
						return core.View{
							Role:    core.RoleButton,
							OnPress: func(core.PressEvent) { m.HostFilter.Set(key) },
							ClassFunc: func() string {
								if isOn() {
									return "h-[22px] px-2.5 rounded-full bg-gv-accent items-center justify-center"
								}
								return "h-[22px] px-2.5 rounded-full bg-gv-fill hover:bg-gv-fill-strong items-center justify-center"
							},
							Children: []core.Node{
								core.Text{
									StyleFunc: func() core.Style {
										c := themeColor(cx, "gv-fg2")
										if isOn() {
											c = core.RGB(0xffffff)
										}
										return core.Style{FontSize: 11, FontWeight: 500, Color: c}
									},
									Content: label,
								},
							},
						}
					}
					return core.View{
						Class: "flex-row items-center gap-1.5 px-3 pb-2",
						Children: []core.Node{
							pill("all", "全部"),
							pill("domain", "仅域名"),
							pill("ip", "仅 IP"),
						},
					}
				},
			},
			// Non-intrusive Clipboard Smart Capture Banner
			core.Show{
				When: func() bool { return m.Filter.Get().Kind != FilterInbox && m.BannerEntry.Get() != nil },
				Then: func(cx *core.Scope) core.Node {
					entry := m.BannerEntry.Get()
					if entry == nil {
						return nil
					}
					e := *entry
					return core.View{
						Class: "mx-3 mb-2 p-2.5 rounded-[10px] bg-gv-inbox-soft border border-gv-inbox/30 gap-1.5",
						Children: []core.Node{
							core.View{
								Class: "flex-row items-center gap-1.5",
								Children: []core.Node{
									iconColor(lucide.ClipboardCheck(), 12, themeColor(cx, "gv-inbox")),
									core.Text{Class: "flex-1 text-[11.5px] font-semibold text-gv-fg", Content: "检测到剪贴板新链接"},
									ui.Button{
										Icon: lucide.X, Label: "忽略", Variant: ui.ButtonGhost, Side: 18, IconSize: 11,
										Tint:    func() core.Color { return themeColor(cx, "gv-fg2") },
										OnPress: func() { m.DismissInboxEntry(e.URL) },
									},
								},
							},
							core.Text{MaxLines: 1, Class: "text-[12px] font-medium text-gv-fg", Content: e.Title},
							core.View{
								Class: "flex-row items-center gap-1.5 pt-0.5",
								Children: []core.Node{
									ui.Button{Text: "预览并收藏", Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: func() { m.OpenQuickPreview(e.URL, e.Title) }},
									ui.Button{Text: "直接收藏", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.OpenQuickCapture(e.URL, e.Title) }},
								},
							},
						},
					}
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node {
				if m.Filter.Get().Kind == FilterInbox {
					return inboxListView(cx, m)
				}
				items := m.FilteredBookmarks()
				if len(items) == 0 {
					return listEmptyState(cx, m)
				}
				cfg := m.Config.Get()
				dups := m.DuplicateMap.Get()
				var rows []core.Node
				for _, item := range items {
					b := item
					rows = append(rows, bookmarkRow(cx, m, b, dups[keptcore.CanonicalURLKey(b.URL)], cfg.IsHiddenURL(b.URL)))
				}
				return core.Scroll{
					Class:    "flex-1 px-2.5 pb-3",
					Children: []core.Node{core.View{Class: "gap-0.5", Children: rows}},
				}
			}),
		},
	}
}

func bookmarkRow(cx *core.Scope, m *AppModel, b keptcore.BookmarkItem, isDup, isHidden bool) core.Node {
	selected := func() bool { return m.SelectedID.Get() == b.ID && !m.Creating.Get() }
	sub := b.DisplaySubtitle()
	var badges []core.Node
	if isDup {
		badges = append(badges, iconColor(lucide.Copy(), 11, core.RGB(0xf08a0a)))
	}
	if isHidden {
		badges = append(badges, icon(lucide.EyeOff(), 11, "text-gv-fg3"))
	}
	host := b.Host()
	hideText := func() string {
		if m.Config.Get().IsHiddenURL(b.URL) {
			if host != "" {
				return "取消隐藏 " + host
			}
			return "取消隐藏域名"
		}
		if host != "" {
			return "隐藏 " + host
		}
		return "隐藏此域名"
	}
	hideIcon := lucide.EyeOff
	if isHidden {
		hideIcon = lucide.Eye
	}
	return ui.ContextMenu{
		Trigger: core.View{
			Role: core.RoleButton,
			ClassFunc: func() string {
				if selected() {
					return "flex-row items-center gap-2.5 px-2.5 py-2 rounded-[9px] bg-gv-accent"
				}
				return "flex-row items-center gap-2.5 px-2.5 py-2 rounded-[9px] hover:bg-gv-fill"
			},
			OnPress: func(core.PressEvent) {
				m.SelectedID.Set(b.ID)
				m.EditMode.Set(false)
				m.Creating.Set(false)
			},
			Children: []core.Node{
				siteBadge(m, b.Monogram(), b.URL, b.Host(), 32, isHidden),
				core.View{
					Class: "flex-1 gap-[2px] overflow-hidden",
					Children: []core.Node{
						core.Text{
							MaxLines: 1,
							StyleFunc: func() core.Style {
								c := themeColor(cx, "gv-fg")
								if selected() {
									c = core.RGB(0xffffff)
								}
								return core.Style{FontSize: 13, FontWeight: 600, Color: c}
							},
							Content: b.Title,
						},
						core.Text{
							MaxLines: 1,
							StyleFunc: func() core.Style {
								c := themeColor(cx, "gv-fg2")
								if selected() {
									c = core.RGBA(0xffffff, 0.84)
								}
								return core.Style{FontSize: 11.5, Color: c}
							},
							Content: sub,
						},
					},
				},
				core.Show{
					When: func() bool { return len(badges) > 0 },
					Then: func(*core.Scope) core.Node {
						return core.View{Class: "flex-row items-center gap-1", Children: badges}
					},
				},
			},
		},
		Children: []core.Node{
			ui.MenuItem{Text: "快速预览", Icon: lucide.Compass, Shortcut: "mod+p", OnSelect: func() { m.SelectedID.Set(b.ID); m.OpenQuickPreview(b.URL, b.Title) }},
			ui.MenuItem{Text: "在浏览器打开", Icon: lucide.ExternalLink, Shortcut: "mod+o", OnSelect: func() { cx.OpenURL(b.URL, nil) }},
			ui.MenuItem{Text: "复制链接", Icon: lucide.Copy, Shortcut: "mod+l", OnSelect: func() { cx.SetClipboard(b.URL); m.ToastInfo("已复制链接", b.URL) }},
			ui.MenuSeparator{},
			ui.MenuItem{Text: "编辑…", Icon: lucide.Pencil, OnSelect: func() { m.StartEdit(b) }},
			ui.MenuItem{Text: "移动到文件夹…", Icon: lucide.Folder, OnSelect: func() { m.OpenMoveDialog(b) }},
			ui.MenuItem{TextFunc: hideText, Icon: hideIcon, OnSelect: func() { m.ToggleHiddenHost(b.URL) }},
			ui.MenuSeparator{},
			ui.MenuItem{Text: "删除书签", Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { m.DeleteBookmark(b) }},
		},
	}
}

func inboxListView(cx *core.Scope, m *AppModel) core.Node {
	entries := m.InboxEntries()
	if len(entries) == 0 {
		return core.View{
			Class: "flex-1 items-center justify-center p-6 gap-2.5",
			Children: []core.Node{
				icon(lucide.Clipboard(), 28, "text-gv-fg3"),
				core.Text{Class: "text-[13.5px] font-semibold text-gv-fg", Content: "剪贴板收件箱为空"},
				core.Text{Class: "text-[11.5px] text-gv-fg2 text-center", Content: "复制任意 http/https 链接后会自动出现在这里。"},
				ui.Button{Text: "立即读取剪贴板", Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: m.ReadClipboardNow},
			},
		}
	}
	var cards []core.Node
	for _, item := range entries {
		e := item
		host := e.Host()
		letter := "L"
		for _, r := range host {
			letter = strings.ToUpper(string(r))
			break
		}
		cards = append(cards, core.View{
			Class: "p-2.5 rounded-[10px] bg-gv-fill gap-2",
			Children: []core.Node{
				core.View{
					Class: "flex-row items-center gap-2.5",
					Children: []core.Node{
						siteBadge(m, letter, e.URL, host, 30, false),
						core.View{
							Class: "flex-1 gap-0.5 overflow-hidden",
							Children: []core.Node{
								core.Text{MaxLines: 1, Class: "text-[12.5px] font-semibold text-gv-fg", Content: e.Title},
								core.Text{MaxLines: 1, Class: "text-[11px] text-gv-fg2", Content: e.URL},
							},
						},
					},
				},
				core.View{
					Class: "flex-row items-center gap-1.5",
					Children: []core.Node{
						ui.Button{Text: "预览并收藏", Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: func() { m.OpenQuickPreview(e.URL, e.Title) }},
						ui.Button{Text: "直接收藏", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.OpenQuickCapture(e.URL, e.Title) }},
						core.View{Class: "flex-1"},
						ui.Button{Text: "忽略", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() { m.DismissInboxEntry(e.URL) }},
					},
				},
			},
		})
	}
	return core.View{
		Class: "flex-1",
		Children: []core.Node{
			core.View{
				Class: "flex-row items-center justify-between px-3 pb-2",
				Children: []core.Node{
					core.Text{Class: "text-[11.5px] text-gv-fg2", Content: "未收藏链接"},
					core.View{
						Class: "flex-row items-center gap-1",
						Children: []core.Node{
							ui.Button{Text: "读取当前", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: m.ReadClipboardNow},
							ui.Button{Text: "清空", Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: m.ClearInbox},
						},
					},
				},
			},
			core.Scroll{Class: "flex-1 px-3 pb-3", Children: []core.Node{core.View{Class: "gap-2", Children: cards}}},
		},
	}
}

func listEmptyState(cx *core.Scope, m *AppModel) core.Node {
	return core.View{
		Class: "flex-1 items-center justify-center p-6 gap-2.5",
		Children: []core.Node{
			icon(lucide.Bookmark(), 28, "text-gv-fg3"),
			core.Text{
				Class: "text-[13.5px] font-semibold text-gv-fg2",
				ContentFunc: func() string {
					if m.Search.Get() != "" {
						return "未找到匹配书签"
					}
					return "这里还没有书签"
				},
			},
			core.Show{
				When: func() bool { return !m.Config.Get().IsConfigured() && len(m.AllBookmarks.Get()) == 0 },
				Then: func(*core.Scope) core.Node {
					return ui.Button{Text: "前往设置导入配置", Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: func() { m.Route.Set(RouteSettings) }}
				},
			},
		},
	}
}

func detailPaneView(cx *core.Scope, m *AppModel) core.Node {
	return core.View{
		Class: "flex-1 bg-gv-canvas overflow-hidden",
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				b := m.ActiveBookmark()
				if b == nil {
					return detailEmpty(cx, m)
				}
				return bookmarkDetailContent(cx, m, *b)
			}),
		},
	}
}

func detailEmpty(cx *core.Scope, m *AppModel) core.Node {
	return core.View{
		Class: "flex-1 items-center justify-center p-8 gap-3",
		Children: []core.Node{
			brandEmblem(56),
			core.Text{Class: "text-[15px] font-semibold text-gv-fg", Content: "选择一个书签查看详情与预览"},
			core.Text{Class: "text-[12.5px] text-gv-fg2", Content: "支持内置 WebKit 快速预览、剪贴板自动捕获与版本历史管理"},
			core.View{
				Class: "flex-row items-center gap-2 mt-2",
				Children: []core.Node{
					ui.Button{Text: "从剪贴板快速收藏", Icon: lucide.ClipboardPlus, Variant: ui.ButtonPrimary, OnPress: m.OpenQuickCaptureFromClipboard},
					core.Show{
						When: func() bool { return !m.Config.Get().IsConfigured() },
						Then: func(*core.Scope) core.Node {
							return ui.Button{Text: "导入配置…", Variant: ui.ButtonSecondary, OnPress: func() { m.Route.Set(RouteSettings) }}
						},
					},
				},
			},
		},
	}
}

func bookmarkDetailContent(cx *core.Scope, m *AppModel, b keptcore.BookmarkItem) core.Node {
	isHidden := m.Config.Get().IsHiddenURL(b.URL)
	isDup := m.DuplicateMap.Get()[keptcore.CanonicalURLKey(b.URL)]
	note := m.Metadata.Get().Notes[b.URL]
	addedAt, hasAdded := m.Metadata.Get().AddedAt[b.URL]

	pills := []core.Node{
		metaPill(lucide.Bookmark(), "书签"),
		metaPill(lucide.Folder(), b.DisplayFolder()),
	}
	if h := b.Host(); h != "" {
		pills = append(pills, metaPill(lucide.Globe(), h))
	}
	if isHidden {
		pills = append(pills, metaPill(lucide.EyeOff(), "已隐藏"))
	}
	if isDup {
		pills = append(pills, metaPillTinted(lucide.Copy(), "重复", core.RGBA(0xf08a0a, 0.14), core.RGB(0xb86e00)))
	}

	urlCardRows := []core.Node{
		core.View{
			Class: "flex-row items-center gap-3 pl-4 pr-2.5 py-3",
			Children: []core.Node{
				core.View{
					Class: "flex-1 gap-0.5 overflow-hidden",
					Children: []core.Node{
						core.Text{Class: "text-[11.5px] font-medium text-gv-fg2", Content: "链接地址"},
						core.Text{Class: "text-[13.5px] text-gv-accent", Selectable: core.SelectableOn, Content: b.URL},
					},
				},
				ui.Button{Icon: lucide.ExternalLink, Label: "在默认浏览器打开", Variant: ui.ButtonGhost, Side: 28, IconSize: 14,
					Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() { cx.OpenURL(b.URL, nil) }},
				ui.Button{Icon: lucide.Copy, Label: "复制链接", Variant: ui.ButtonGhost, Side: 28, IconSize: 14,
					Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() { cx.SetClipboard(b.URL); m.ToastInfo("已复制链接", b.URL) }},
			},
		},
	}
	if b.FolderPath != "" {
		urlCardRows = append(urlCardRows, core.View{
			Class: "flex-row items-center gap-3 pl-4 pr-3 py-2.5",
			Children: []core.Node{
				core.View{
					Class: "flex-1 gap-0.5",
					Children: []core.Node{
						core.Text{Class: "text-[11.5px] font-medium text-gv-fg2", Content: "所在路径"},
						core.Text{Class: "text-[13px] text-gv-fg", Content: b.FolderPath},
					},
				},
				ui.Button{Text: "移动…", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
					m.OpenMoveDialog(b)
				}},
			},
		})
	}

	children := []core.Node{
		// Header mirroring GoVault Cloudflare item header
		core.View{
			Class: "flex-row items-start gap-4",
			Children: []core.Node{
				siteBadge(m, b.Monogram(), b.URL, b.Host(), 56, isHidden),
				core.View{
					Class: "flex-1 gap-2",
					Children: []core.Node{
						core.Text{Class: "text-[22px] font-bold text-gv-fg", MaxLines: 2, Content: b.Title},
						core.View{Class: "flex-row flex-wrap items-center gap-1.5", Children: pills},
					},
				},
				core.View{
					Class: "flex-row items-center gap-0.5",
					Style: core.Style{FlexShrink: core.NoShrink},
					Children: []core.Node{
						ui.Button{Icon: lucide.Compass, Label: "WebKit 预览 (⌘P)", Variant: ui.ButtonGhost, Side: 28, IconSize: 15,
							Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() { m.OpenQuickPreview(b.URL, b.Title) }},
						ui.Button{Icon: lucide.EyeOff, Label: "隐藏域名", Variant: ui.ButtonGhost, Side: 28, IconSize: 15,
							Tint: func() core.Color {
								if isHidden {
									return themeColor(cx, "gv-accent")
								}
								return themeColor(cx, "gv-fg2")
							}, OnPress: func() { m.ToggleHiddenHost(b.URL) }},
						ui.Button{Text: "编辑", Icon: lucide.Pencil, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.StartEdit(b) }},
					},
				},
			},
		},
		sectionBlock("网址与快捷操作", card(urlCardRows...)),
	}

	if note != "" {
		children = append(children, sectionBlock("备注（仅本地）", card(
			core.View{Class: "px-4 py-3", Children: []core.Node{core.Text{Class: "text-[13px] text-gv-fg", Selectable: core.SelectableOn, Content: note}}},
		)))
	}

	footerLeft := "来自同步书签树"
	if hasAdded {
		footerLeft = "添加于 " + addedAt.Local().Format("2006-01-02 15:04")
	}
	children = append(children, core.View{
		Class: "flex-row items-center justify-between pt-1",
		Children: []core.Node{
			core.Text{Class: "text-[11.5px] text-gv-fg3", Content: footerLeft},
			ui.Button{Text: "删除书签", Icon: lucide.Trash, Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: func() { m.DeleteBookmark(b) }},
		},
	})

	return core.Scroll{
		Class:    "flex-1",
		Children: []core.Node{core.View{Class: "p-6 gap-5", Children: children}},
	}
}

