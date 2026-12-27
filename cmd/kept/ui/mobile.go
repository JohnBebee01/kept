package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

type mobileTab string

const (
	tabBookmarks  mobileTab = "bookmarks"
	tabCategories mobileTab = "categories"
	tabVersions   mobileTab = "versions"
	tabSettings   mobileTab = "settings"
)

// mobileShellView renders a true native iOS layout (safe-area header + full-width pushed pages + bottom tab bar).
func mobileShellView(cx *core.Scope, m *AppModel) core.Node {
	tab := core.NewSignal(cx, tabBookmarks)
	inSubList := core.NewSignal(cx, false) // true when pushed from Categories -> a folder/category list
	inDetail := core.NewSignal(cx, false)  // true when viewing a bookmark's detail page
	inLogs := core.NewSignal(cx, false)    // true when viewing sync logs from Settings/Categories

	safe := func() core.Edges { return core.Insets(cx) }

	openBookmarkDetail := func(b keptcore.BookmarkItem) {
		m.SelectedID.Set(b.ID)
		inDetail.Set(true)
	}

	openCategoryList := func(f SidebarFilter) {
		m.SetFilter(f)
		inSubList.Set(true)
		inDetail.Set(false)
		inLogs.Set(false)
		tab.Set(tabBookmarks)
	}

	return core.View{
		TestID: "mobile-shell-root",
		Class:  "flex-1 bg-gv-canvas overflow-hidden",
		Children: []core.Node{
			// Top navigation bar with iOS safe-area inset
			core.View{
				Class: "bg-gv-list border-b border-gv-line",
				StyleFunc: func() core.Style {
					return core.Style{Padding: core.Edges{Top: safe().Top, Left: 12, Right: 12, Bottom: 8}}
				},
				Children: []core.Node{
					core.View{
						Class: "flex-row items-center gap-2 h-[40px]",
						Children: []core.Node{
							core.Show{
								When: func() bool { return inDetail.Get() || inLogs.Get() || (tab.Get() == tabBookmarks && inSubList.Get()) },
								Then: func(*core.Scope) core.Node {
									return ui.Button{
										Icon: lucide.ChevronLeft, Label: "返回", Variant: ui.ButtonGhost, Side: 32, IconSize: 20,
										Tint: func() core.Color { return themeColor(cx, "gv-accent") },
										OnPress: func() {
											switch {
											case inDetail.Get():
												inDetail.Set(false)
											case inLogs.Get():
												inLogs.Set(false)
											case inSubList.Get():
												inSubList.Set(false)
												tab.Set(tabCategories)
											}
										},
									}
								},
							},
							core.Text{
								MaxLines: 1,
								Class:    "flex-1 text-[18px] font-bold text-gv-fg",
								ContentFunc: func() string {
									if inDetail.Get() {
										if b := m.ActiveBookmark(); b != nil {
											return b.Title
										}
										return "书签详情"
									}
									if inLogs.Get() {
										return "同步日志"
									}
									switch tab.Get() {
									case tabCategories:
										return "分类与文件夹"
									case tabVersions:
										return "版本历史"
									case tabSettings:
										return "设置"
									default:
										return m.CurrentTitle()
									}
								},
							},
							core.Show{
								When: func() bool { return !inDetail.Get() && !inLogs.Get() },
								Then: func(*core.Scope) core.Node {
									return core.View{
										Class: "flex-row items-center gap-1",
										Children: []core.Node{
											ui.Button{
												Icon: lucide.RefreshCw, Label: "同步", Variant: ui.ButtonGhost, Side: 34, IconSize: 17,
												Busy:    func() bool { return m.SyncState.Get() == SyncBusy },
												Tint:    func() core.Color { return themeColor(cx, "gv-fg2") },
												OnPress: func() { m.PullRemote(false, false) },
											},
											ui.Button{
												Icon: lucide.Plus, Label: "新建书签", Variant: ui.ButtonPrimary, Side: 34, IconSize: 17,
												OnPress: m.StartCreate,
											},
										},
									}
								},
							},
						},
					},
				},
			},
			// Main full-width content area
			core.View{
				Class: "flex-1 overflow-hidden",
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						if inDetail.Get() {
							b := m.ActiveBookmark()
							if b == nil {
								return detailEmpty(cx, m)
							}
							return mobileDetailView(cx, m, *b, func() { inDetail.Set(false) })
						}
						if inLogs.Get() {
							return syncLogView(cx, m)
						}
						switch tab.Get() {
						case tabCategories:
							return mobileCategoriesView(cx, m, openCategoryList, func() { inLogs.Set(true) })
						case tabVersions:
							return versionsView(cx, m)
						case tabSettings:
							return settingsView(cx, m)
						default:
							if m.Filter.Get().Kind == FilterDuplicates {
								return cleanupHealthView(cx, m)
							}
							return mobileBookmarksListView(cx, m, openBookmarkDetail)
						}
					}),
				},
			},
			// Bottom iOS Tab Bar with safe-area bottom inset
			core.View{
				Class: "bg-gv-list border-t border-gv-line",
				StyleFunc: func() core.Style {
					return core.Style{Padding: core.Edges{Top: 6, Bottom: maxPoints(safe().Bottom, 8), Left: 8, Right: 8}}
				},
				Children: []core.Node{
					core.View{
						Class: "flex-row items-center",
						Children: []core.Node{
							mobileTabItem(cx, "书签", lucide.Bookmark, func() bool { return tab.Get() == tabBookmarks && !inLogs.Get() }, func() {
								inDetail.Set(false); inLogs.Set(false); inSubList.Set(false)
								m.SetFilter(SidebarFilter{Kind: FilterAll})
								tab.Set(tabBookmarks)
							}),
							mobileTabItem(cx, "分类", lucide.LayoutGrid, func() bool { return tab.Get() == tabCategories && !inLogs.Get() }, func() {
								inDetail.Set(false); inLogs.Set(false); tab.Set(tabCategories)
							}),
							mobileTabItem(cx, "版本", lucide.ArchiveRestore, func() bool { return tab.Get() == tabVersions && !inLogs.Get() }, func() {
								inDetail.Set(false); inLogs.Set(false); tab.Set(tabVersions); m.RefreshRemoteVersions()
							}),
							mobileTabItem(cx, "设置", lucide.Settings, func() bool { return tab.Get() == tabSettings && !inLogs.Get() }, func() {
								inDetail.Set(false); inLogs.Set(false); tab.Set(tabSettings)
							}),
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

func maxPoints(a, b core.Points) core.Points {
	if a > b {
		return a
	}
	return b
}

func mobileTabItem(cx *core.Scope, label string, glyph func() *core.SVG, active func() bool, onPress func()) core.Node {
	return core.View{
		Role:    core.RoleButton,
		Label:   label,
		Class:   "flex-1 items-center justify-center gap-1 py-1",
		OnPress: func(core.PressEvent) { onPress() },
		Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				c := themeColor(cx, "gv-fg3")
				if active() {
					c = themeColor(cx, "gv-accent")
				}
				return iconColor(glyph(), 20, c)
			}),
			core.Text{
				StyleFunc: func() core.Style {
					c := themeColor(cx, "gv-fg3")
					w := core.FontWeight(400)
					if active() {
						c = themeColor(cx, "gv-accent")
						w = 600
					}
					return core.Style{FontSize: 10.5, FontWeight: w, Color: c}
				},
				Content: label,
			},
		},
	}
}

func mobileBookmarksListView(cx *core.Scope, m *AppModel, onOpen func(keptcore.BookmarkItem)) core.Node {
	return core.View{
		Class: "flex-1 bg-gv-canvas overflow-hidden",
		Children: []core.Node{
			// Full-width search bar + All/Domain/IP filter pills
			core.View{
				Class: "px-3 pt-2.5 pb-2 gap-2 bg-gv-list border-b border-gv-line-soft",
				Children: []core.Node{
					core.View{
						Class: "flex-row items-center gap-2 h-[36px] px-3 rounded-[10px] bg-gv-fill",
						Children: []core.Node{
							icon(lucide.Search(), 14, "text-gv-fg3"),
							base.Input{
								Placeholder:   "搜索书签、域名或备注",
								NoAutoCorrect: true,
								Value:         m.Search.Get,
								OnChange:      m.Search.Set,
								Class:         "flex-1 h-full text-[14px] text-gv-fg",
								StyleFunc: func() core.Style {
									return core.Style{PlaceholderColor: themeColor(cx, "gv-fg3"), CaretColor: themeColor(cx, "gv-accent"), Background: core.Transparent, BorderWidth: 0}
								},
							},
							core.Show{
								When: func() bool { return m.Search.Get() != "" },
								Then: func(*core.Scope) core.Node {
									return ui.Button{Icon: lucide.CircleX, Label: "清除", Variant: ui.ButtonGhost, Side: 22, IconSize: 14, OnPress: func() { m.Search.Set("") }}
								},
							},
						},
					},
					core.View{
						Class: "flex-row items-center gap-1.5",
						Children: func() []core.Node {
							pill := func(key, label string) core.Node {
								on := func() bool { return m.HostFilter.Get() == key }
								return core.View{
									Role:    core.RoleButton,
									OnPress: func(core.PressEvent) { m.HostFilter.Set(key) },
									ClassFunc: func() string {
										if on() {
											return "h-[26px] px-3 rounded-full bg-gv-accent items-center justify-center"
										}
										return "h-[26px] px-3 rounded-full bg-gv-fill items-center justify-center"
									},
									Children: []core.Node{
										core.Text{
											StyleFunc: func() core.Style {
												c := themeColor(cx, "gv-fg2")
												if on() {
													c = core.RGB(0xffffff)
												}
												return core.Style{FontSize: 12, FontWeight: 500, Color: c}
											},
											Content: label,
										},
									},
								}
							}
							return []core.Node{
								pill("all", "全部"),
								pill("domain", "仅域名"),
								pill("ip", "仅 IP"),
								core.View{Class: "flex-1"},
								core.Text{Class: "text-[11.5px] text-gv-fg3 tabular-nums", ContentFunc: func() string { return fmt.Sprintf("%d 项", len(m.FilteredBookmarks())) }},
							}
						}(),
					},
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
				var rows []core.Node
				for _, item := range items {
					b := item
					isHidden := cfg.IsHiddenURL(b.URL)
					rows = append(rows, core.View{
						Role:    core.RoleButton,
						Class:   "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
						OnPress: func(core.PressEvent) { onOpen(b) },
						Children: []core.Node{
							siteBadge(m, b.Monogram(), b.URL, b.Host(), 36, isHidden),
							core.View{
								Class: "flex-1 gap-0.5 overflow-hidden",
								Children: []core.Node{
									core.Text{MaxLines: 1, Class: "text-[14.5px] font-semibold text-gv-fg", Content: b.Title},
									core.Text{MaxLines: 1, Class: "text-[12px] text-gv-fg2", Content: b.DisplaySubtitle()},
								},
							},
							icon(lucide.ChevronRight(), 15, "text-gv-fg3"),
						},
					})
				}
				return core.Scroll{
					Class:    "flex-1",
					Children: []core.Node{core.View{Class: "p-3", Children: []core.Node{card(rows...)}}},
				}
			}),
		},
	}
}

func mobileCategoriesView(cx *core.Scope, m *AppModel, openCategory func(SidebarFilter), openLogs func()) core.Node {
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
	return core.Scroll{
		Class: "flex-1 bg-gv-canvas",
		Children: []core.Node{
			core.View{
				Class: "p-4 gap-5",
				Children: []core.Node{
					sectionBlock("分类", card(
						catRow("全部书签", lucide.LayoutGrid, 0x2f6fe4, m.VisibleCount, func() { openCategory(SidebarFilter{Kind: FilterAll}) }),
						catRow("剪贴板收件箱", lucide.Inbox, 0x14a38b, func() int { return len(m.InboxEntries()) }, func() { openCategory(SidebarFilter{Kind: FilterInbox}) }),
						catRow("最近添加", lucide.Sparkles, 0x2fb35a, m.RecentCount, func() { openCategory(SidebarFilter{Kind: FilterRecent}) }),
						catRow("重复与整理", lucide.Copy, 0xf08a0a, func() int {
							nodes := m.Nodes.Get()
							return len(keptcore.BuildDuplicateGroups(nodes)) + len(keptcore.FindTrackingBookmarks(nodes)) + len(keptcore.FindEmptyFolders(nodes))
						}, func() { openCategory(SidebarFilter{Kind: FilterDuplicates}) }),
						catRow("已隐藏域名", lucide.EyeOff, 0x6b7a90, m.HiddenCount, func() { openCategory(SidebarFilter{Kind: FilterHidden}) }),
						catRow("同步日志", lucide.FileText, 0x5c708a, func() int { return len(m.Metadata.Get().SyncLogs) }, openLogs),
					)),
					core.Dynamic(func(cx *core.Scope) core.Node {
						paths := m.FolderPaths.Get()
						if len(paths) == 0 {
							return sectionBlock("文件夹", card(
								core.Text{Class: "text-[13px] text-gv-fg2 p-4", Content: "暂无文件夹，请先在设置中同步书签。"},
							))
						}
						var rows []core.Node
						for _, p := range paths {
							path := p
							rows = append(rows, core.View{
								Role:    core.RoleButton,
								Class:   "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
								OnPress: func(core.PressEvent) { openCategory(SidebarFilter{Kind: FilterFolder, FolderPath: path}) },
								Children: []core.Node{
									iconColor(lucide.Folder(), 18, themeColor(cx, "gv-accent")),
									core.Text{MaxLines: 1, Class: "flex-1 text-[14.5px] font-medium text-gv-fg", Content: leafFolderName(path)},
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
	}
}

func mobileDetailView(cx *core.Scope, m *AppModel, b keptcore.BookmarkItem, onDeleted func()) core.Node {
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
			}, Children: []core.Node{icon(lucide.Copy(), 16, "text-gv-fg2"), core.Text{Class: "text-[14.5px] text-gv-fg", Content: "复制链接"}}},
			core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
				m.StartEdit(b)
			}, Children: []core.Node{icon(lucide.Pencil(), 16, "text-gv-fg2"), core.Text{Class: "text-[14.5px] text-gv-fg", Content: "编辑书签"}}},
			core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
				m.OpenMoveDialog(b)
			}, Children: []core.Node{icon(lucide.Folder(), 16, "text-gv-fg2"), core.Text{Class: "text-[14.5px] text-gv-fg", Content: "移动到文件夹…"}}},
			core.View{Role: core.RoleButton, Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill", OnPress: func(core.PressEvent) {
				m.ToggleHiddenHost(b.URL)
			}, Children: []core.Node{icon(lucide.EyeOff(), 16, "text-gv-fg2"), core.Text{Class: "text-[14.5px] text-gv-fg", Content: "隐藏 / 取消隐藏此域名"}}},
		),
	}
	if note != "" {
		children = append(children, sectionBlock("备注", card(
			core.View{Class: "p-4", Children: []core.Node{core.Text{Class: "text-[13.5px] text-gv-fg", Content: note}}},
		)))
	}
	children = append(children, ui.Button{Text: "删除书签", Icon: lucide.Trash, Variant: ui.ButtonDanger, OnPress: func() {
		m.ConfirmDanger("删除书签", "确定删除「"+b.Title+"」？\n"+b.URL, "删除", func() {
			m.deleteBookmarkNow(b)
			onDeleted()
		})
	}})
	return core.Scroll{
		Class:    "flex-1 bg-gv-canvas",
		Children: []core.Node{core.View{Class: "p-4 gap-4", Children: children}},
	}
}
