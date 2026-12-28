package ui

import (
	"fmt"
	"sort"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

type mobileRoute struct {
	Kind       string // "bookmarks" | "categories" | "folder" | "cleanup" | "logs" | "detail" | "versions" | "settings" | "settings-sync" | "settings-config" | "settings-clipboard"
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

	// On cold start and every return to foreground: check clipboard AND pull-then-push sync (skips push if unchanged).
	didInitialCheck := false
	prevLifecycle := core.LifecycleInactive
	cx.Effect(func() {
		cur := cx.Env().Lifecycle()
		if cur == core.LifecycleActive && (!didInitialCheck || prevLifecycle != core.LifecycleActive) {
			didInitialCheck = true
			m.checkClipboardOnceIOS(false)
			if m.Config.Get().IsConfigured() {
				m.SyncPullThenPush(true)
			}
		}
		prevLifecycle = cur
	})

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
				return mobileCleanupPage(cx, m)
			case "logs":
				return mobileLogsPage(cx, m)
			case "detail":
				return mobileDetailPage(cx, m, nav, r.BookmarkID)
			case "versions":
				return mobileVersionsPage(cx, m)
			case "settings":
				return mobileSettingsPage(cx, m, nav)
			case "settings-sync":
				return mobileSettingsSyncPage(cx, m)
			case "settings-config":
				return mobileSettingsConfigPage(cx, m)
			case "settings-clipboard":
				return mobileSettingsClipboardPage(cx, m)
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
					if i == 2 && m.Config.Get().SyncProvider == keptcore.ProviderWebDAV && m.Config.Get().IsConfigured() {
						m.RefreshRemoteVersions()
					}
				},
				Tabs: []ui.ShellTab{
					{
						Text:       "书签",
						Icon:       lucide.Bookmark,
						SystemIcon: "bookmark.square",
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
			mobilePreviewOverlay(cx, m),
			mobileBookmarkEditorOverlay(cx, m),
			mobileMoveOverlay(cx, m),
			mobileDiffOverlay(cx, m),
			mobileFolderOverlay(cx, m),
			confirmDangerDialog(cx, m),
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
		Symbols: func() []core.HeaderSymbol {
			return []core.HeaderSymbol{
				{Name: "arrow.clockwise", Label: "同步"},
				{Name: "plus", Label: "新建书签"},
			}
		},
	}

	segBtn := func(idx int, label string) core.Node {
		return core.View{
			Role:    core.RoleButton,
			OnPress: func(core.PressEvent) {
				cx.AnimateLayout(core.LayoutEaseInEaseOutPreset)
				scopeIdx.Set(idx)
			},
			ClassFunc: func() string {
				if scopeIdx.Get() == idx {
					return "flex-1 h-[32px] rounded-full bg-gv-card border border-gv-line-soft items-center justify-center"
				}
				return "flex-1 h-[32px] rounded-full items-center justify-center"
			},
			Children: []core.Node{
				core.Text{
					StyleFunc: func() core.Style {
						c := themeColor(cx, "gv-fg2")
						fw := core.FontWeight(500)
						if scopeIdx.Get() == idx {
							c = themeColor(cx, "gv-fg")
							fw = 600
						}
						return core.Style{FontSize: 13.5, FontWeight: fw, Color: c}
					},
					Content: label,
				},
			},
		}
	}

	inlineControls := core.View{
		Class: "gap-2.5",
		Children: []core.Node{
			core.View{
				Class: "flex-row items-center gap-2 h-[42px] pl-4 pr-3 rounded-full bg-gv-card border border-gv-line",
				Children: []core.Node{
					icon(lucide.Search(), 16, "text-gv-fg3"),
					core.View{
						Class: "flex-1",
						Children: []core.Node{
							base.Input{
								Placeholder:   "搜索书签、域名或备注",
								NoAutoCorrect: true,
								Value:         localQuery.Get,
								OnChange:      localQuery.Set,
								Style: core.Style{
									Height:           core.Pt(34),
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
					core.Dynamic(func(cx *core.Scope) core.Node {
						if localQuery.Get() != "" {
							return ui.Button{Icon: lucide.X, Label: "清除搜索", Variant: ui.ButtonGhost, Side: 24, IconSize: 13,
								OnPress: func() { localQuery.Set("") }}
						}
						if r.FolderPath != "" && r.FolderPath != "__all__" {
							return nil
						}
						return iosSyncStatusBadge(cx, m.SyncBadgeStatus.Get())
					}),
				},
			},
			core.View{
				Class:    "flex-row items-center p-1 rounded-full bg-gv-fill border border-gv-line-soft gap-0.5",
				Children: []core.Node{segBtn(0, "全部"), segBtn(1, "仅域名"), segBtn(2, "仅 IP")},
			},
		},
	}

	page := base.NavPage{
		Title: r.Title,
		Children: []core.Node{
			core.Scroll{
				Ref:           &scrollRef,
				HideIndicator: true,
				Class:         "flex-1 bg-gv-canvas",
				StyleFunc: func() core.Style {
					return core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 8, Bottom: ui.TabBarInset(cx) + 24}}
				},
				Children: []core.Node{
					core.View{
						Class: "gap-3.5",
						Children: []core.Node{
							core.Show{
								When: func() bool { return r.FolderPath != "__inbox__" },
								Then: func(*core.Scope) core.Node { return inlineControls },
							},
							core.Dynamic(func(cx *core.Scope) core.Node {
								if r.FolderPath == "__inbox__" {
									entries := m.InboxEntries()
									if len(entries) == 0 {
										return iosEmptyState(lucide.Clipboard, "剪贴板收件箱为空", "复制任意 http / https 链接后，可在此快速预览并收藏。", "立即读取剪贴板", m.ReadClipboardNow)
									}
									var inboxSwipe base.SwipeActionsGroup
									var rows []core.Node
									for _, entry := range entries {
										e := entry
										t := e.Title
										if t == "" {
											t = e.URL
										}
										rows = append(rows, iosSwipeRow(cx, &inboxSwipe, true, []iosSwipeAction{
											{
												Name:    "删除",
												Icon:    lucide.Trash,
												Color:   0xff3b30,
												Danger:  true,
												OnPress: func() { m.DismissInboxEntry(e.URL) },
											},
										}, core.View{
											Role:    core.RoleButton,
											Class:   "flex-row items-center gap-3 px-4 min-h-[58px] py-2.5 bg-gv-card active:bg-gv-fill",
											OnPress: func(core.PressEvent) { m.OpenQuickPreview(e.URL, t) },
											Children: []core.Node{
												siteBadge(m, "C", e.URL, e.URL, 36, false),
												core.View{
													Class: "flex-1 gap-0.5 overflow-hidden",
													Children: []core.Node{
														core.Text{MaxLines: 1, Class: "text-[16px] font-medium text-gv-fg", Content: t},
														core.Text{MaxLines: 1, Class: "text-[13px] text-gv-fg2", Content: e.URL},
													},
												},
												icon(lucide.ChevronRight(), 16, "text-gv-fg3"),
											},
										}))
									}
									return iosSection(fmt.Sprintf("待处理（%d）", len(entries)), "点击预览并收藏，向左滑动可删除。", rows...)
								}
								all := m.AllBookmarks.Get()
								var baseItems []keptcore.BookmarkItem
								switch r.FolderPath {
								case "", "__all__":
									baseItems = append(baseItems, all...)
								case "__recent__":
									cutoff := time.Now().Add(-7 * 24 * time.Hour)
									addedAt := m.Metadata.Get().AddedAt
									for _, b := range all {
										if t, ok := addedAt[b.URL]; ok && t.After(cutoff) {
											baseItems = append(baseItems, b)
										}
									}
									sort.Slice(baseItems, func(i, j int) bool {
										return addedAt[baseItems[i].URL].After(addedAt[baseItems[j].URL])
									})
								default:
									targetParts := keptcore.SplitFolderPath(r.FolderPath)
									for _, b := range all {
										bParts := keptcore.SplitFolderPath(b.FolderPath)
										if len(bParts) < len(targetParts) {
											continue
										}
										match := true
										for i := range targetParts {
											if bParts[i] != targetParts[i] {
												match = false
												break
											}
										}
										if match {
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
									if r.FolderPath == "__recent__" {
										return iosEmptyState(lucide.Clock, "暂无最近添加", "近 7 天内新增或从其他设备同步来的书签会显示在这里。", "", nil)
									}
									if r.FolderPath == "" || r.FolderPath == "__all__" {
										return iosEmptyState(lucide.Bookmark, "这里还没有书签", "先在「设置 → 同步服务」配置并拉取，或点右上角 + 新建。", "新建书签", m.StartCreate)
									}
									return iosEmptyState(lucide.Folder, "此文件夹暂无书签", "可返回分类浏览其他目录，或点右上角 + 添加。", "", nil)
								}
								var rows []core.Node
								for _, item := range items {
									b := item
									rows = append(rows, core.View{
										Role:  core.RoleButton,
										Class: "flex-row items-center gap-3 px-4 min-h-[58px] py-2.5 active:bg-gv-fill",
										OnPress: func(core.PressEvent) {
											m.SelectedID.Set(b.ID)
											nav.Push(mobileRoute{Kind: "detail", Title: b.Title, BookmarkID: b.ID})
										},
										Children: []core.Node{
											siteBadge(m, b.Monogram(), b.URL, b.Host(), 36, false),
											core.View{
												Class: "flex-1 gap-0.5 overflow-hidden",
												Children: []core.Node{
													core.Text{MaxLines: 1, Class: "text-[16px] font-medium text-gv-fg", Content: b.Title},
													core.Text{MaxLines: 1, Class: "text-[13px] text-gv-fg2", Content: b.DisplaySubtitle()},
												},
											},
											icon(lucide.ChevronRight(), 16, "text-gv-fg3"),
										},
									})
								}
								return iosSection("", "", rows...)
							}),
						},
					},
				},
			},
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
	var folderSwipe base.SwipeActionsGroup
	toggleExpand := func(path string) {
		cur := m.ExpandedFolders.Get()
		next := make(map[string]bool, len(cur)+1)
		for k, v := range cur {
			next[k] = v
		}
		if next[path] {
			delete(next, path)
		} else {
			next[path] = true
		}
		m.ExpandedFolders.Set(next)
	}
	hasSubfolders := func(n keptcore.SyncNode) bool {
		for _, ch := range n.Children {
			if ch.IsFolder() {
				return true
			}
		}
		return false
	}

	var buildFolderRows func(cx *core.Scope, nodes []keptcore.SyncNode, prefix string, depth int, exp map[string]bool, cfg keptcore.SyncConfig, out *[]core.Node)
	buildFolderRows = func(cx *core.Scope, nodes []keptcore.SyncNode, prefix string, depth int, exp map[string]bool, cfg keptcore.SyncConfig, out *[]core.Node) {
		for _, node := range nodes {
			if !node.IsFolder() {
				continue
			}
			fullPath := node.Title
			if prefix != "" {
				fullPath = prefix + " / " + node.Title
			}
			count := keptcore.CountBookmarks(node.Children)
			expandable := hasSubfolders(node)
			isOpen := exp[fullPath]
			pathCopy := fullPath
			titleCopy := node.Title

			indent := core.Points(16 + depth*20)
			var trailingSlot core.Node
			if expandable {
				glyph := lucide.ChevronRight()
				if isOpen {
					glyph = lucide.ChevronDown()
				}
				trailingSlot = core.View{
					Role:    core.RoleButton,
					Style:   core.Style{Width: core.Pt(46), MinHeight: core.Pt(50), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink},
					Class:   "active:bg-gv-fill",
					OnPress: func(core.PressEvent) { toggleExpand(pathCopy) },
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

			*out = append(*out, iosSwipeRow(cx, &folderSwipe, false, []iosSwipeAction{
				{
					Name:    "新建子文件夹",
					Icon:    lucide.FolderPlus,
					Color:   0x636366,
					OnPress: func() { m.FolderModal.Set(FolderModalState{Open: true, ParentPath: pathCopy}) },
				},
				{
					Name:    "重命名",
					Icon:    lucide.Pencil,
					Color:   0x0a84ff,
					OnPress: func() { m.FolderModal.Set(FolderModalState{Open: true, RenamePath: pathCopy, Draft: titleCopy}) },
				},
				{
					Name:    "删除",
					Icon:    lucide.Trash,
					Color:   0xff3b30,
					Danger:  true,
					OnPress: func() { m.DeleteFolder(pathCopy) },
				},
			}, core.View{
				Class: "flex-row items-center bg-gv-card active:bg-gv-fill",
				Children: []core.Node{
					core.View{
						Role:  core.RoleButton,
						Class: "flex-1 flex-row items-center gap-2.5 min-h-[50px] py-2",
						Style: core.Style{Padding: core.Edges{Left: indent, Right: 4}},
						OnPress: func(core.PressEvent) {
							nav.Push(mobileRoute{Kind: "folder", Title: titleCopy, FolderPath: pathCopy})
						},
						Children: []core.Node{
							iconColor(lucide.Folder(), 19, themeColor(cx, "gv-accent")),
							core.Text{MaxLines: 1, Class: "flex-1 text-[16px] text-gv-fg", Content: titleCopy},
							core.Text{Class: "text-[14px] text-gv-fg2 tabular-nums text-right", Content: fmt.Sprintf("%d", count)},
						},
					},
					trailingSlot,
				},
			}))

			if expandable && isOpen {
				buildFolderRows(cx, node.Children, fullPath, depth+1, exp, cfg, out)
			}
		}
	}

	catRow := func(label string, glyph func() *core.SVG, tint uint32, count func() int, onPress func()) core.Node {
		return core.View{
			Role:    core.RoleButton,
			Class:   "flex-row items-center gap-3 px-4 min-h-[48px] py-2.5 active:bg-gv-fill",
			OnPress: func(core.PressEvent) { onPress() },
			Children: []core.Node{
				categoryBadge(glyph, tint, 28),
				core.Text{Class: "flex-1 text-[16px] text-gv-fg", Content: label},
				core.Show{
					When: func() bool { return count != nil && count() > 0 },
					Then: func(*core.Scope) core.Node {
						return core.Text{Class: "text-[15px] text-gv-fg2 tabular-nums", ContentFunc: func() string { return fmt.Sprintf("%d", count()) }}
					},
				},
				icon(lucide.ChevronRight(), 16, "text-gv-fg3"),
			},
		}
	}
	return ui.NavPage(cx, base.NavPage{
		Title: "分类",
		Children: []core.Node{
			iosScrollPage(cx, &scrollRef,
				iosSection("分类", "",
					catRow("全部书签", lucide.Bookmark, 0x007aff, m.VisibleCount, func() {
						nav.Push(mobileRoute{Kind: "folder", Title: "全部书签", FolderPath: "__all__"})
					}),
					catRow("最近添加", lucide.Clock, 0x34c759, m.RecentCount, func() {
						nav.Push(mobileRoute{Kind: "folder", Title: "最近添加", FolderPath: "__recent__"})
					}),
					catRow("剪贴板收件箱", lucide.Inbox, 0x009fb7, func() int { return len(m.InboxEntries()) }, func() {
						nav.Push(mobileRoute{Kind: "folder", Title: "剪贴板收件箱", FolderPath: "__inbox__"})
					}),
					catRow("重复与整理", lucide.ShieldCheck, 0xff9500, func() int {
						nodes := m.Nodes.Get()
						return len(keptcore.BuildDuplicateGroups(nodes)) + len(keptcore.FindTrackingBookmarks(nodes)) + len(keptcore.FindEmptyFolders(nodes))
					}, func() {
						nav.Push(mobileRoute{Kind: "cleanup", Title: "重复与整理"})
					}),
					catRow("同步日志", lucide.ScrollText, 0x636366, func() int { return len(m.Metadata.Get().SyncLogs) }, func() {
						nav.Push(mobileRoute{Kind: "logs", Title: "同步日志"})
					}),
				),
				core.Dynamic(func(cx *core.Scope) core.Node {
					nodes := m.Nodes.Get()
					exp := m.ExpandedFolders.Get()
					cfg := m.Config.Get()
					var rows []core.Node
					buildFolderRows(cx, nodes, "", 0, exp, cfg, &rows)
					if len(rows) == 0 {
						return iosSection("文件夹", "",
							core.View{Class: "px-4 py-4", Children: []core.Node{
								core.Text{Class: "text-[15px] text-gv-fg2", Content: "暂无文件夹，请先在「设置」中配置并同步。"},
							}},
						)
					}
					return iosSection("文件夹", "点名称查看，点右侧圆钮展开，左滑可新建子目录、重命名或删除。", rows...)
				}),
			),
		},
	}, ui.NavHeader{
		Title:  "分类",
		Scroll: &scrollRef,
		Trailing: []core.Node{
			ui.Button{Icon: lucide.FolderPlus, Label: "新建文件夹", Variant: ui.ButtonGhost, Side: 32, IconSize: 19,
				OnPress: func() { m.FolderModal.Set(FolderModalState{Open: true}) }},
		},
		Symbols: func() []core.HeaderSymbol {
			return []core.HeaderSymbol{{Name: "folder.badge.plus", Label: "新建文件夹"}}
		},
	})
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
				note := m.Metadata.Get().Notes[b.URL]
				children := []core.Node{
					core.View{
						Class: "flex-row items-center gap-3.5 px-1",
						Children: []core.Node{
							siteBadge(m, b.Monogram(), b.URL, b.Host(), 52, false),
							core.View{
								Class: "flex-1 gap-1",
								Children: []core.Node{
									core.Text{Class: "text-[18px] font-bold text-gv-fg", Content: b.Title},
									core.Text{Class: "text-[13px] text-gv-fg2", Content: b.DisplayFolder()},
								},
							},
						},
					},
					iosSection("链接地址", "",
						core.View{
							Class: "px-4 py-3.5",
							Children: []core.Node{
								core.Text{Class: "text-[14.5px] text-gv-accent", Selectable: core.SelectableOn, Content: b.URL},
							},
						},
					),
					core.View{
						Class: "flex-row gap-2.5",
						Children: []core.Node{
							iosButton(cx, "预览", lucide.Eye, true, func() { m.OpenQuickPreview(b.URL, b.Title) }),
							iosButton(cx, "浏览器打开", lucide.ExternalLink, false, func() { cx.OpenURL(b.URL, nil) }),
						},
					},
					iosSection("操作", "",
						iosActionRow("复制链接", "text-gv-fg", func() {
							cx.SetClipboard(b.URL)
							m.ToastInfo("已复制链接", b.URL)
						}),
						iosActionRow("编辑书签", "text-gv-fg", func() {
							m.StartEdit(*b)
						}),
						iosNavRow(nil, 0, "移动到文件夹", func() string { return leafFolderName(b.FolderPath) }, func() {
							m.OpenMoveDialog(*b)
						}),
					),
				}
				if note != "" {
					children = append(children, iosSection("备注", "",
						core.View{Class: "px-4 py-3.5", Children: []core.Node{core.Text{Class: "text-[15px] text-gv-fg", Content: note}}},
					))
				}
				children = append(children, iosSection("", "",
					iosActionRow("删除书签", "text-gv-danger font-medium", func() {
						m.ConfirmDanger("删除书签", "确定删除「"+b.Title+"」？\n"+b.URL, "删除", func() {
							m.deleteBookmarkNow(*b)
							nav.Pop(1)
						})
					}),
				))
				return iosScrollPage(cx, &scrollRef, children...)
			}),
		},
	}, ui.NavHeader{Scroll: &scrollRef})
}
