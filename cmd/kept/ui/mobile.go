package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

type mobileRoute struct {
	Kind       string // "bookmarks" | "categories" | "folder" | "cleanup" | "logs" | "detail" | "versions" | "settings"
	Title      string
	FolderPath string
	BookmarkID string
}

// mobileShellView uses 100% official NSGo iOS primitives:
// - ui.TabShell with SF Symbols (SystemIcon) → native UITabBar / Liquid Glass floating bar
// - base.Nav + ui.NavPage + ui.NavHeader → native UINavigationController with swipe-back & blur
// - core.HeaderSearch with Scopes → native UISearchController
// - ui.TabBarInset → keeps scrolling content clear of the floating bottom bar
func mobileShellView(cx *core.Scope, m *AppModel) core.Node {
	selectedTab := core.NewSignal(cx, 0)

	bookmarksNav := base.NewNav(cx, mobileRoute{Kind: "bookmarks", Title: "全部书签"})
	categoriesNav := base.NewNav(cx, mobileRoute{Kind: "categories", Title: "分类"})
	versionsNav := base.NewNav(cx, mobileRoute{Kind: "versions", Title: "版本历史"})
	settingsNav := base.NewNav(cx, mobileRoute{Kind: "settings", Title: "设置"})

	renderPage := func(nav *base.Nav[mobileRoute]) func(*core.Scope, mobileRoute, func() int) base.NavPage {
		return func(cx *core.Scope, r mobileRoute, _ func() int) base.NavPage {
			switch r.Kind {
			case "bookmarks":
				return mobileBookmarksPage(cx, m, nav, r, true)
			case "folder":
				return mobileBookmarksPage(cx, m, nav, r, false)
			case "categories":
				return mobileCategoriesPage(cx, m, nav)
			case "cleanup":
				return ui.NavPage(cx, base.NavPage{
					Title:    "重复与整理",
					Children: []core.Node{cleanupHealthView(cx, m)},
				}, ui.NavHeader{Title: "重复与整理"})
			case "logs":
				return ui.NavPage(cx, base.NavPage{
					Title:    "同步日志",
					Children: []core.Node{syncLogView(cx, m)},
				}, ui.NavHeader{Title: "同步日志"})
			case "detail":
				return mobileDetailPage(cx, m, nav, r.BookmarkID)
			case "versions":
				return ui.NavPage(cx, base.NavPage{
					Title: "版本历史",
					Children: []core.Node{
						core.View{
							Class:     "flex-1 bg-gv-canvas",
							StyleFunc: func() core.Style { return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx)}} },
							Children:  []core.Node{versionsView(cx, m)},
						},
					},
				}, ui.NavHeader{
					Title: "版本历史",
					Trailing: []core.Node{
						ui.Button{Icon: lucide.RefreshCw, Label: "刷新远端", Variant: ui.ButtonGhost, Side: 32, IconSize: 17,
							Busy: m.VersionsBusy.Get, OnPress: m.RefreshRemoteVersions},
					},
				})
			case "settings":
				return ui.NavPage(cx, base.NavPage{
					Title: "设置",
					Children: []core.Node{
						core.View{
							Class:     "flex-1 bg-gv-canvas",
							StyleFunc: func() core.Style { return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx)}} },
							Children:  []core.Node{settingsView(cx, m)},
						},
					},
				}, ui.NavHeader{Title: "设置"})
			default:
				return ui.NavPage(cx, base.NavPage{Title: r.Title}, ui.NavHeader{Title: r.Title})
			}
		}
	}

	return core.View{
		TestID: "mobile-shell-root",
		Class:  "flex-1 bg-gv-canvas",
		Children: []core.Node{
			ui.TabShell{
				TestID:   "mobile-tab-shell",
				Selected: selectedTab.Get,
				OnChange: func(i int) {
					selectedTab.Set(i)
					if i == 2 {
						m.RefreshRemoteVersions()
					}
				},
				Tabs: []ui.ShellTab{
					{
						Text:       "书签",
						Icon:       lucide.Bookmark,
						SystemIcon: "bookmark",
						TestID:     "tab-bookmarks",
						Content: func(*core.Scope) core.Node {
							return bookmarksNav.Stack(core.Style{FlexGrow: 1}, renderPage(bookmarksNav))
						},
					},
					{
						Text:       "分类",
						Icon:       lucide.LayoutGrid,
						SystemIcon: "square.grid.2x2",
						TestID:     "tab-categories",
						Content: func(*core.Scope) core.Node {
							return categoriesNav.Stack(core.Style{FlexGrow: 1}, renderPage(categoriesNav))
						},
					},
					{
						Text:       "版本",
						Icon:       lucide.ArchiveRestore,
						SystemIcon: "clock.arrow.circlepath",
						TestID:     "tab-versions",
						Content: func(*core.Scope) core.Node {
							return versionsNav.Stack(core.Style{FlexGrow: 1}, renderPage(versionsNav))
						},
					},
					{
						Text:       "设置",
						Icon:       lucide.Settings,
						SystemIcon: "gearshape",
						TestID:     "tab-settings",
						Content: func(*core.Scope) core.Node {
							return settingsNav.Stack(core.Style{FlexGrow: 1}, renderPage(settingsNav))
						},
					},
				},
			},
			quickCaptureDialog(cx, m),
			quickPreviewDialog(cx, m),
			folderDialog(cx, m),
			moveBookmarkDialog(cx, m),
			confirmDangerDialog(cx, m),
			ui.Toasts{Toaster: m.Toaster, Placement: ui.ToastTop},
		},
	}
}

func mobileBookmarksPage(cx *core.Scope, m *AppModel, nav *base.Nav[mobileRoute], r mobileRoute, isRoot bool) base.NavPage {
	var scrollRef core.Ref
	localQuery := core.NewSignal(cx, "")
	scopeIdx := core.NewSignal(cx, 0) // 0=全部 1=仅域名 2=仅 IP

	header := ui.NavHeader{
		Title:  r.Title,
		Scroll: &scrollRef,
		Search: &core.HeaderSearch{
			TextFunc:    localQuery.Get,
			Placeholder: "搜索书签、域名或备注",
			OnChange:    localQuery.Set,
			OnCancel:    func() { localQuery.Set("") },
			Scopes:      []string{"全部", "仅域名", "仅 IP"},
			SelectedScopeFunc: scopeIdx.Get,
			OnScopeChange: func(i int) {
				scopeIdx.Set(i)
			},
		},
		Trailing: []core.Node{
			ui.Button{
				Icon: lucide.RefreshCw, Label: "同步", Variant: ui.ButtonGhost, Side: 32, IconSize: 17,
				Busy:    func() bool { return m.SyncState.Get() == SyncBusy },
				OnPress: func() { m.PullRemote(false, false) },
			},
			ui.Button{
				Icon: lucide.Plus, Label: "新建书签", Variant: ui.ButtonGhost, Side: 32, IconSize: 19,
				OnPress: m.StartCreate,
			},
		},
	}

	page := base.NavPage{
		Title: r.Title,
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				if r.FolderPath == "__inbox__" {
					return core.View{
						Class:     "flex-1 bg-gv-canvas",
						StyleFunc: func() core.Style { return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx)}} },
						Children:  []core.Node{inboxListView(cx, m)},
					}
				}
				all := m.AllBookmarks.Get()
				cfg := m.Config.Get()
				var baseItems []keptcore.BookmarkItem
				switch r.FolderPath {
				case "", "__all__":
					for _, b := range all {
						if !cfg.IsHiddenURL(b.URL) {
							baseItems = append(baseItems, b)
						}
					}
				case "__hidden__":
					for _, b := range all {
						if cfg.IsHiddenURL(b.URL) {
							baseItems = append(baseItems, b)
						}
					}
				default:
					for _, b := range all {
						if b.FolderPath == r.FolderPath || len(b.FolderPath) > len(r.FolderPath) && b.FolderPath[:len(r.FolderPath)+3] == r.FolderPath+" / " {
							baseItems = append(baseItems, b)
						}
					}
				}

				si := scopeIdx.Get()
				q := localQuery.Get()
				var items []keptcore.BookmarkItem
				for _, b := range baseItems {
					isIP := keptcore.IsIPAddressURL(b.URL)
					if si == 1 && isIP {
						continue
					}
					if si == 2 && !isIP {
						continue
					}
					if q != "" && !matchesSimple(b, q, m.Metadata.Get().Notes[b.URL]) {
						continue
					}
					items = append(items, b)
				}

				if len(items) == 0 {
					return listEmptyState(cx, m)
				}
				var rows []core.Node
				for _, item := range items {
					b := item
					isHidden := cfg.IsHiddenURL(b.URL)
					rows = append(rows, core.View{
						Role:  core.RoleButton,
						Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
						OnPress: func(core.PressEvent) {
							m.SelectedID.Set(b.ID)
							nav.Push(mobileRoute{Kind: "detail", Title: b.Title, BookmarkID: b.ID})
						},
						Children: []core.Node{
							siteBadge(m, b.Monogram(), b.URL, b.Host(), 36, isHidden),
							core.View{
								Class: "flex-1 gap-0.5 overflow-hidden",
								Children: []core.Node{
									core.Text{MaxLines: 1, Class: "text-[15px] font-medium text-gv-fg", Content: b.Title},
									core.Text{MaxLines: 1, Class: "text-[12px] text-gv-fg2", Content: b.DisplaySubtitle()},
								},
							},
							icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
						},
					})
				}
				return core.Scroll{
					Ref:   &scrollRef,
					Class: "flex-1 bg-gv-canvas",
					StyleFunc: func() core.Style {
						return core.Style{Padding: core.Edges{Left: 14, Right: 14, Top: 10, Bottom: ui.TabBarInset(cx) + 16}}
					},
					Children: []core.Node{card(rows...)},
				}
			}),
		},
	}
	_ = isRoot
	return ui.NavPage(cx, page, header)
}

func matchesSimple(b keptcore.BookmarkItem, q, note string) bool {
	return containsFold(b.Title, q) || containsFold(b.URL, q) || containsFold(b.FolderPath, q) || containsFold(note, q)
}

func containsFold(s, sub string) bool {
	if sub == "" {
		return true
	}
	ls := []rune(toLowerASCII(s))
	lq := []rune(toLowerASCII(sub))
	if len(lq) > len(ls) {
		return false
	}
	for i := 0; i <= len(ls)-len(lq); i++ {
		ok := true
		for j := range lq {
			if ls[i+j] != lq[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func toLowerASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func mobileCategoriesPage(cx *core.Scope, m *AppModel, nav *base.Nav[mobileRoute]) base.NavPage {
	var scrollRef core.Ref
	catRow := func(label string, glyph func() *core.SVG, tint uint32, count func() int, onPress func()) core.Node {
		return core.View{
			Role:    core.RoleButton,
			Class:   "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
			OnPress: func(core.PressEvent) { onPress() },
			Children: []core.Node{
				categoryBadge(glyph, tint, 26),
				core.Text{Class: "flex-1 text-[15px] font-medium text-gv-fg", Content: label},
				core.Show{
					When: func() bool { return count != nil && count() > 0 },
					Then: func(*core.Scope) core.Node {
						return core.Text{Class: "text-[13px] text-gv-fg2 tabular-nums", ContentFunc: func() string { return fmt.Sprintf("%d", count()) }}
					},
				},
				icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
			},
		}
	}
	return ui.NavPage(cx, base.NavPage{
		Title: "分类",
		Children: []core.Node{
			core.Scroll{
				Ref:   &scrollRef,
				Class: "flex-1 bg-gv-canvas",
				StyleFunc: func() core.Style {
					return core.Style{Padding: core.Edges{Left: 14, Right: 14, Top: 10, Bottom: ui.TabBarInset(cx) + 16}}
				},
				Children: []core.Node{
					core.View{
						Class: "gap-5",
						Children: []core.Node{
							sectionBlock("分类", card(
								catRow("全部书签", lucide.LayoutGrid, 0x2f6fe4, m.VisibleCount, func() {
									nav.Push(mobileRoute{Kind: "folder", Title: "全部书签", FolderPath: "__all__"})
								}),
								catRow("剪贴板收件箱", lucide.Inbox, 0x14a38b, func() int { return len(m.InboxEntries()) }, func() {
									nav.Push(mobileRoute{Kind: "folder", Title: "剪贴板收件箱", FolderPath: "__inbox__"})
								}),
								catRow("重复与整理", lucide.Copy, 0xf08a0a, func() int {
									nodes := m.Nodes.Get()
									return len(keptcore.BuildDuplicateGroups(nodes)) + len(keptcore.FindTrackingBookmarks(nodes)) + len(keptcore.FindEmptyFolders(nodes))
								}, func() {
									nav.Push(mobileRoute{Kind: "cleanup", Title: "重复与整理"})
								}),
								catRow("已隐藏域名", lucide.EyeOff, 0x6b7a90, m.HiddenCount, func() {
									nav.Push(mobileRoute{Kind: "folder", Title: "已隐藏域名", FolderPath: "__hidden__"})
								}),
								catRow("同步日志", lucide.FileText, 0x5c708a, func() int { return len(m.Metadata.Get().SyncLogs) }, func() {
									nav.Push(mobileRoute{Kind: "logs", Title: "同步日志"})
								}),
							)),
							core.Dynamic(func(cx *core.Scope) core.Node {
								paths := m.FolderPaths.Get()
								if len(paths) == 0 {
									return sectionBlock("文件夹", card(
										core.Text{Class: "text-[13px] text-gv-fg2 p-4", Content: "暂无文件夹，请先在「设置」中配置并同步。"},
									))
								}
								var rows []core.Node
								for _, p := range paths {
									path := p
									rows = append(rows, core.View{
										Role:    core.RoleButton,
										Class:   "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
										OnPress: func(core.PressEvent) {
											nav.Push(mobileRoute{Kind: "folder", Title: leafFolderName(path), FolderPath: path})
										},
										Children: []core.Node{
											iconColor(lucide.Folder(), 18, themeColor(cx, "gv-accent")),
											core.Text{MaxLines: 1, Class: "flex-1 text-[15px] font-medium text-gv-fg", Content: leafFolderName(path)},
											core.Text{MaxLines: 1, Class: "text-[11.5px] text-gv-fg3", Content: parentFolderPath(path)},
											icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
										},
									})
								}
								return sectionBlock(fmt.Sprintf("文件夹（%d）", len(paths)), card(rows...))
							}),
						},
					},
				},
			},
		},
	}, ui.NavHeader{Title: "分类", Scroll: &scrollRef})
}

func mobileDetailPage(cx *core.Scope, m *AppModel, nav *base.Nav[mobileRoute], bookmarkID string) base.NavPage {
	var scrollRef core.Ref
	find := func() *keptcore.BookmarkItem {
		for _, b := range m.AllBookmarks.Get() {
			if b.ID == bookmarkID {
				cp := b
				return &cp
			}
		}
		return nil
	}
	return ui.NavPage(cx, base.NavPage{
		TitleFunc: func() string {
			if b := find(); b != nil {
				return b.Title
			}
			return "书签详情"
		},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				b := find()
				if b == nil {
					return detailEmpty(cx, m)
				}
				isHidden := m.Config.Get().IsHiddenURL(b.URL)
				note := m.Metadata.Get().Notes[b.URL]
				children := []core.Node{
					core.View{
						Class: "flex-row items-center gap-3.5",
						Children: []core.Node{
							siteBadge(m, b.Monogram(), b.URL, b.Host(), 52, isHidden),
							core.View{
								Class: "flex-1 gap-1",
								Children: []core.Node{
									core.Text{Class: "text-[18px] font-bold text-gv-fg", Content: b.Title},
									core.Text{Class: "text-[12.5px] text-gv-fg2", Content: b.DisplayFolder()},
								},
							},
						},
					},
					card(
						core.View{
							Class: "p-4 gap-1",
							Children: []core.Node{
								core.Text{Class: "text-[11.5px] font-medium text-gv-fg2", Content: "链接地址"},
								core.Text{Class: "text-[14px] text-gv-accent", Selectable: core.SelectableOn, Content: b.URL},
							},
						},
					),
					core.View{
						Class: "flex-row gap-2",
						Children: []core.Node{
							core.View{Class: "flex-1", Children: []core.Node{ui.Button{Text: "预览", Icon: lucide.Compass, Variant: ui.ButtonPrimary, OnPress: func() { m.OpenQuickPreview(b.URL, b.Title) }}}},
							core.View{Class: "flex-1", Children: []core.Node{ui.Button{Text: "浏览器打开", Icon: lucide.ExternalLink, Variant: ui.ButtonSecondary, OnPress: func() { cx.OpenURL(b.URL, nil) }}}},
						},
					},
					card(
						core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
							cx.SetClipboard(b.URL); m.ToastInfo("已复制链接", b.URL)
						}, Children: []core.Node{icon(lucide.Copy(), 16, "text-gv-fg2"), core.Text{Class: "text-[15px] text-gv-fg", Content: "复制链接"}}},
						core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
							m.StartEdit(*b)
						}, Children: []core.Node{icon(lucide.Pencil(), 16, "text-gv-fg2"), core.Text{Class: "text-[15px] text-gv-fg", Content: "编辑书签"}}},
						core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
							m.OpenMoveDialog(*b)
						}, Children: []core.Node{icon(lucide.Folder(), 16, "text-gv-fg2"), core.Text{Class: "text-[15px] text-gv-fg", Content: "移动到文件夹…"}}},
						core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
							m.ToggleHiddenHost(b.URL)
						}, Children: []core.Node{icon(lucide.EyeOff(), 16, "text-gv-fg2"), core.Text{Class: "text-[15px] text-gv-fg", Content: "隐藏 / 取消隐藏此域名"}}},
					),
				}
				if note != "" {
					children = append(children, sectionBlock("备注", card(
						core.View{Class: "p-4", Children: []core.Node{core.Text{Class: "text-[14px] text-gv-fg", Content: note}}},
					)))
				}
				children = append(children, ui.Button{Text: "删除书签", Icon: lucide.Trash, Variant: ui.ButtonDanger, OnPress: func() {
					m.ConfirmDanger("删除书签", "确定删除「"+b.Title+"」？\n"+b.URL, "删除", func() {
						m.deleteBookmarkNow(*b)
						nav.Pop(1)
					})
				}})
				return core.Scroll{
					Ref:   &scrollRef,
					Class: "flex-1 bg-gv-canvas",
					StyleFunc: func() core.Style {
						return core.Style{Padding: core.Edges{Left: 14, Right: 14, Top: 12, Bottom: ui.TabBarInset(cx) + 20}}
					},
					Children: []core.Node{core.View{Class: "gap-4", Children: children}},
				}
			}),
		},
	}, ui.NavHeader{Scroll: &scrollRef})
}
