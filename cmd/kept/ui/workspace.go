package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

func MainWindowView(cx *core.Scope, m *AppModel) core.Node {
	cx.SetTheme(KeptTheme())
	m.ApplyAppearance(cx)
	m.WindowScope = cx
	if cx.Env().OS() == core.OSIOS {
		ui.SetAdapt(cx, ui.Adapt{
			Touch:   ui.TouchAuto,
			Compact: ui.CompactAuto,
			System:  ui.SystemAuto,
		})
		return mobileShellView(cx, m)
	}
	bindShortcuts(cx, m)
	m.RegisterGlobalShortcut()

	// Desktop: auto pull-then-push whenever returning to foreground from background/hidden.
	prevLifecycle := cx.Env().Lifecycle()
	cx.Effect(func() {
		cur := cx.Env().Lifecycle()
		if cur == core.LifecycleActive && prevLifecycle != core.LifecycleActive {
			if m.Config.Get().IsConfigured() {
				m.SyncPullThenPush(true)
			}
		}
		prevLifecycle = cur
	})

	shellW := core.NewSignal[float32](cx, 0)
	return core.View{
		TestID: "main-window-root",
		Class:  "flex-1 flex-row bg-gv-list",
		OnLayout: func(b core.Bounds) {
			shellW.Set(float32(b.Size.Width))
			sw, lw := ClampPaneWidths(m.SidebarW.Get(), m.ListW.Get(), shellW.Get())
			m.SidebarW.Set(sw)
			m.ListW.Set(lw)
		},
		Children: []core.Node{
			sidebarView(cx, m),
			paneHandle(cx, m.SidebarW, func(w float32) float32 {
				sw, _ := ClampPaneWidths(w, m.ListW.Get(), shellW.Get())
				return sw
			}, m.PersistPaneWidths),
			core.View{
				Class: "flex-1 overflow-hidden",
				Style: core.Style{MinWidth: core.Pt(0)},
				Children: []core.Node{
					topToolbar(cx, m),
					core.Dynamic(func(cx *core.Scope) core.Node {
						switch m.Route.Get() {
						case RouteVersions:
							return versionsView(cx, m)
						case RouteLogs:
							return syncLogView(cx, m)
						case RouteSettings:
							return settingsView(cx, m)
						default:
							if m.Filter.Get().Kind == FilterDuplicates {
								return cleanupHealthView(cx, m)
							}
							return core.View{
								Class: "flex-1 flex-row overflow-hidden",
								Style: core.Style{MinWidth: core.Pt(0)},
								Children: []core.Node{
									bookmarkListView(cx, m),
									paneHandle(cx, m.ListW, func(w float32) float32 {
										_, lw := ClampPaneWidths(m.SidebarW.Get(), w, shellW.Get())
										return lw
									}, m.PersistPaneWidths),
									detailPaneView(cx, m),
								},
							}
						}
					}),
				},
			},
			quickCaptureDialog(cx, m),
			quickPreviewDialog(cx, m),
			folderDialog(cx, m),
			moveBookmarkDialog(cx, m),
			confirmDangerDialog(cx, m),
			ui.Toasts{Toaster: m.Toaster, Placement: ui.ToastBottomEnd},
		},
	}
}

func bindShortcuts(cx *core.Scope, m *AppModel) {
	cx.OnKeyWith("mod+f", core.KeyOptions{When: core.KeyAlways}, func() {
		m.Route.Set(RouteBookmarks)
		m.SearchRef.Focus()
	})
	cx.OnKeyWith("mod+n", core.KeyOptions{When: core.KeyAlways}, m.StartCreate)
	cx.OnKeyWith("mod+shift+b", core.KeyOptions{When: core.KeyAlways}, m.OpenQuickCaptureFromClipboard)
	cx.OnKeyWith("mod+r", core.KeyOptions{When: core.KeyAlways}, func() { m.PullRemote(false, false) })
	cx.OnKeyWith("mod+shift+r", core.KeyOptions{When: core.KeyAlways}, func() { m.PushRemote(false) })
	cx.OnKeyWith("mod+,", core.KeyOptions{When: core.KeyAlways}, func() { m.Route.Set(RouteSettings) })
	cx.OnKeyWith("mod+[", core.KeyOptions{When: core.KeyAlways}, m.GoBack)
	cx.OnKeyWith("mod+]", core.KeyOptions{When: core.KeyAlways}, m.GoForward)
	cx.OnKeyWith("mod+p", core.KeyOptions{When: core.KeyAlways}, func() {
		if b := m.ActiveBookmark(); b != nil {
			m.OpenQuickPreview(b.URL, b.Title)
		} else if entries := m.InboxEntries(); len(entries) > 0 {
			m.OpenQuickPreview(entries[0].URL, entries[0].Title)
		}
	})
	cx.OnKeyWith("mod+o", core.KeyOptions{When: core.KeyAlways}, func() {
		if b := m.ActiveBookmark(); b != nil {
			cx.OpenURL(b.URL, nil)
		}
	})
	cx.OnKeyWith("mod+l", core.KeyOptions{When: core.KeyAlways}, func() {
		if b := m.ActiveBookmark(); b != nil {
			cx.SetClipboard(b.URL)
			m.ToastInfo("已复制链接", b.URL)
		}
	})
	cx.OnKeyWith("mod+s", core.KeyOptions{When: core.KeyAlways}, func() {
		if m.EditMode.Get() {
			m.SaveDraft()
		}
	})
	cx.OnBackPress(func() bool {
		switch {
		case m.ConfirmState.Get() != nil:
			m.ConfirmState.Set(nil)
		case m.MoveTarget.Get() != nil:
			m.MoveTarget.Set(nil)
		case m.PreviewModal.Get() != nil:
			m.PreviewModal.Set(nil)
		case m.QuickOpen.Get():
			m.QuickOpen.Set(false)
		case m.EditMode.Get():
			m.EditMode.Set(false)
			m.Creating.Set(false)
		case m.Search.Get() != "":
			m.Search.Set("")
		default:
			return false
		}
		return true
	})
}

func windowDragPan(cx *core.Scope) func(core.PanEvent) {
	var startFrame core.WindowFrame
	var startScreen core.Point
	dragging := false
	return func(e core.PanEvent) {
		switch e.Phase {
		case core.GestureBegan:
			startFrame = desktop.Frame(cx)
			startScreen = e.ScreenPosition
			dragging = true
		case core.GestureChanged:
			if !dragging {
				return
			}
			dx := e.ScreenPosition.X - startScreen.X
			dy := e.ScreenPosition.Y - startScreen.Y
			desktop.SetWindowFrame(cx, core.WindowFrame{
				X:      startFrame.X + dx,
				Y:      startFrame.Y + dy,
				Move:   true,
				Width:  startFrame.Width,
				Height: startFrame.Height,
			})
		case core.GestureEnded, core.GestureCancelled:
			dragging = false
		}
	}
}

func topToolbar(cx *core.Scope, m *AppModel) core.Node {
	navBtn := func(label string, glyph func() *core.SVG, enabled func() bool, onPress func()) core.Node {
		return ui.Button{
			Icon:     glyph,
			Label:    label,
			Variant:  ui.ButtonGhost,
			Side:     26,
			IconSize: 15,
			Disabled: func() bool { return !enabled() },
			Tint:     func() core.Color { return themeColor(cx, "gv-fg2") },
			OnPress:  onPress,
		}
	}
	drag := windowDragPan(cx)
	return core.View{
		Class: "flex-row items-center gap-2.5 pl-3 pr-3 border-b border-gv-line-soft bg-gv-list",
		Style: core.Style{Height: core.Pt(titleBarHeight)},
		OnPan: drag,
		Children: []core.Node{
			core.View{
				Class: "flex-row items-center gap-0.5",
				Children: []core.Node{
					navBtn("后退", lucide.ChevronLeft, m.CanBack.Get, m.GoBack),
					navBtn("前进", lucide.ChevronRight, m.CanForward.Get, m.GoForward),
				},
			},
			core.View{
				Class: "flex-row items-baseline gap-2 shrink",
				Style: core.Style{MinWidth: core.Pt(0)},
				OnPan: drag,
				Children: []core.Node{
					core.Text{MaxLines: 1, Class: "text-[15px] font-semibold text-gv-fg", ContentFunc: m.CurrentTitle},
					core.Text{
						MaxLines: 1,
						Class:    "text-[12px] text-gv-fg3 tabular-nums",
						ContentFunc: func() string {
							switch m.Route.Get() {
							case RouteVersions:
								return fmt.Sprintf("%d 个远端版本", len(m.RemoteVersions.Get()))
							case RouteLogs:
								return fmt.Sprintf("%d 条记录", len(m.VisibleSyncLogs()))
							case RouteSettings:
								return ""
							}
							if m.Filter.Get().Kind == FilterInbox {
								return fmt.Sprintf("%d 条待处理", len(m.InboxEntries()))
							}
							if m.Filter.Get().Kind == FilterDuplicates {
								return fmt.Sprintf("%d 组重复", len(keptcore.BuildDuplicateGroups(m.Nodes.Get())))
							}
							return fmt.Sprintf("%d 项", len(m.FilteredBookmarks()))
						},
					},
				},
			},
			core.View{Class: "flex-1", Style: core.Style{Height: core.Pt(titleBarHeight)}, OnPan: drag},
			core.View{
				Class: "flex-row items-center gap-1",
				Style: core.Style{FlexShrink: core.NoShrink},
				Children: []core.Node{
					ui.Menu{
						Label:     "同步",
						Placement: core.PlaceBottom,
						Align:     core.AlignEnd,
						Trigger: ui.Button{
							Variant: ui.ButtonGhost,
							Style: core.Style{
								Width:       core.Pt(30),
								Height:      core.Pt(30),
								BorderWidth: 0,
								Padding:     core.All(0),
								Background:  core.Transparent,
							},
						},
						Face: core.View{
							Class: "w-[30px] h-[30px] rounded-[7px] items-center justify-center",
							Children: []core.Node{
								core.Dynamic(func(*core.Scope) core.Node {
									if m.SyncState.Get() == SyncBusy {
										return ui.Spinner{Size: 14}
									}
									return icon(lucide.RefreshCw(), 16, "text-gv-fg2")
								}),
							},
						},
						Children: []core.Node{
							ui.MenuItem{Text: "拉取并合并", Icon: lucide.Download, Shortcut: "mod+r", OnSelect: func() { m.PullRemote(false, false) }},
							ui.MenuItem{Text: "推送到远端", Icon: lucide.Upload, Shortcut: "mod+shift+r", OnSelect: func() { m.PushRemote(false) }},
							ui.MenuSeparator{},
							ui.MenuItem{Text: "远端覆盖本地…", Icon: lucide.RefreshCw, OnSelect: func() {
								m.ConfirmDanger("远端覆盖本地", "将使用远端书签完全替换当前本地书签（执行前会自动创建本地备份）。", "确认覆盖", func() {
									m.PullRemote(true, false)
								})
							}},
							ui.MenuItem{Text: "强制推送并新建版本", Icon: lucide.CloudUpload, OnSelect: func() { m.PushRemote(true) }},
							ui.MenuSeparator{},
							ui.MenuItem{Text: "查看版本历史", Icon: lucide.ArchiveRestore, OnSelect: func() { m.Route.Set(RouteVersions); m.RefreshRemoteVersions() }},
							ui.MenuItem{Text: "同步设置…", Icon: lucide.Settings, OnSelect: func() { m.Route.Set(RouteSettings) }},
						},
					},
					core.View{Class: "w-px h-[18px] mx-1 bg-gv-line"},
					ui.Button{
						TestID:  "toolbar-new-bookmark",
						Text:    "新建书签",
						Icon:    lucide.Plus,
						Variant: ui.ButtonPrimary,
						OnPress: m.StartCreate,
					},
				},
			},
		},
	}
}

func sidebarView(cx *core.Scope, m *AppModel) core.Node {
	isFilter := func(k FilterKind) func() bool {
		return func() bool { return m.Route.Get() == RouteBookmarks && m.Filter.Get().Kind == k }
	}
	return core.View{
		TestID: "sidebar",
		Class:  "bg-gv-sidebar",
		StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(core.Points(m.SidebarW.Get())), FlexShrink: core.NoShrink}
		},
		Children: []core.Node{
			core.View{Style: core.Style{Height: core.Pt(titleBarHeight)}, OnPan: windowDragPan(cx)},
			core.View{
				Class: "px-2.5 pb-1.5 gap-px",
				Children: []core.Node{
					sidebarRow("全部书签", lucide.Bookmark, 0x007aff, m.VisibleCount, isFilter(FilterAll), func() { m.SetFilter(SidebarFilter{Kind: FilterAll}) }),
				},
			},
			core.Scroll{
				Class: "flex-1 px-2.5 pb-3",
				Children: []core.Node{
					sectionLabel("分类"),
					sidebarRow("剪贴板收件箱", lucide.Inbox, 0x009fb7, func() int { return len(m.InboxEntries()) }, isFilter(FilterInbox), func() { m.SetFilter(SidebarFilter{Kind: FilterInbox}) }),
					sidebarRow("最近添加", lucide.Clock, 0x34c759, m.RecentCount, isFilter(FilterRecent), func() { m.SetFilter(SidebarFilter{Kind: FilterRecent}) }),
					sidebarRow("重复与整理", lucide.ShieldCheck, 0xff9500, func() int {
						nodes := m.Nodes.Get()
						return len(keptcore.BuildDuplicateGroups(nodes)) + len(keptcore.FindTrackingBookmarks(nodes)) + len(keptcore.FindEmptyFolders(nodes))
					}, isFilter(FilterDuplicates), func() { m.SetFilter(SidebarFilter{Kind: FilterDuplicates}) }),

					core.View{
						Class: "flex-row items-center justify-between pt-4 pb-1 px-2",
						Children: []core.Node{
							core.Text{Class: "text-[11px] font-semibold text-gv-fg3", Content: "文件夹"},
							ui.Button{
								Icon:     lucide.Plus,
								Label:    "新建文件夹",
								Variant:  ui.ButtonGhost,
								Side:     20,
								IconSize: 13,
								Tint:     func() core.Color { return themeColor(cx, "gv-fg3") },
								OnPress:  func() { m.FolderModal.Set(FolderModalState{Open: true}) },
							},
						},
					},
					core.Dynamic(func(cx *core.Scope) core.Node {
						folders := m.Folders.Get()
						if len(folders) == 0 {
							return core.Text{Class: "text-[12px] text-gv-fg3 px-2 py-1.5", Content: "暂无文件夹"}
						}
						var rows []core.Node
						for _, f := range folders {
							rows = append(rows, folderTreeNodes(cx, m, f)...)
						}
						return core.View{Class: "gap-px", Children: rows}
					}),

					sectionLabel("管理"),
					sidebarRow("版本历史", lucide.ArchiveRestore, 0xaf52de, func() int {
						return len(m.RemoteVersions.Get()) + len(m.Metadata.Get().LocalSnapshots)
					}, func() bool { return m.Route.Get() == RouteVersions }, func() {
						m.Route.Set(RouteVersions)
						m.RefreshRemoteVersions()
					}),
					sidebarRow("同步日志", lucide.ScrollText, 0x636366, func() int { return len(m.VisibleSyncLogs()) }, func() bool { return m.Route.Get() == RouteLogs }, func() { m.Route.Set(RouteLogs) }),
					sidebarRow("设置", lucide.Settings, 0x8e8e93, nil, func() bool { return m.Route.Get() == RouteSettings }, func() { m.Route.Set(RouteSettings) }),
				},
			},
			core.View{Class: "h-px bg-gv-line-soft"},
			core.View{
				Class: "px-2 py-1.5",
				Children: []core.Node{
					ui.Menu{
						Label:     "快速切换同步方式",
						Placement: core.PlaceTop,
						Align:     core.AlignStart,
						Trigger: ui.Button{
							Variant: ui.ButtonGhost,
							Style: core.Style{
								Width:        core.Pct(100),
								CornerRadius: 8,
								BorderWidth:  0,
								Padding:      core.All(0),
								Background:   core.Transparent,
							},
						},
						Face: core.View{
							Class: "w-full flex-row items-center gap-2.5 px-2 py-1.5 rounded-[8px]",
							Children: []core.Node{
								core.View{
									Style: core.Style{
										Width: core.Pt(28), Height: core.Pt(28),
										CornerRadius: 14, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
										Background: themeColor(cx, "gv-fill-strong"),
										FlexShrink: core.NoShrink,
									},
									Children: []core.Node{
										core.Text{
											Class: "text-[10px] font-bold text-gv-fg2",
											ContentFunc: func() string {
												if m.Config.Get().SyncProvider == keptcore.ProviderGist {
													return "GH"
												}
												return "WD"
											},
										},
									},
								},
								core.View{
									Class: "flex-1 gap-0.5 overflow-hidden",
									Children: []core.Node{
										core.Text{
											MaxLines: 1,
											Class:    "text-[12px] font-semibold text-gv-fg",
											ContentFunc: func() string {
												cfg := m.Config.Get()
												if cfg.SyncProvider == keptcore.ProviderGist {
													if cfg.GistID == "" {
														return "GitHub Gist 未配置"
													}
													return "Gist · " + cfg.GistFileName
												}
												if cfg.WebDAVURL == "" {
													return "WebDAV 未配置"
												}
												return cfg.WebDAVURL
											},
										},
										core.View{
											Class: "flex-row items-center gap-1.5",
											Children: []core.Node{
												core.View{
													StyleFunc: func() core.Style {
														c := themeColor(cx, "gv-fg3")
														switch m.SyncState.Get() {
														case SyncBusy:
															c = themeColor(cx, "gv-accent")
														case SyncError:
															c = themeColor(cx, "gv-danger")
														default:
															if m.Config.Get().IsConfigured() {
																c = themeColor(cx, "gv-success")
															}
														}
														return core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: c}
													},
												},
												core.Text{MaxLines: 1, Class: "text-[10.5px] text-gv-fg2", ContentFunc: m.SyncFooterText},
											},
										},
									},
								},
								icon(lucide.ChevronsUpDown(), 13, "text-gv-fg3"),
							},
						},
						Children: []core.Node{
							ui.MenuItem{
								TextFunc: func() string {
									if u := m.Config.Get().WebDAVURL; u != "" {
										return "WebDAV (" + u + ")"
									}
									return "WebDAV"
								},
								Checked:  func() bool { return m.Config.Get().SyncProvider == keptcore.ProviderWebDAV },
								OnSelect: func() { m.SwitchProvider(keptcore.ProviderWebDAV) },
							},
							ui.MenuItem{
								TextFunc: func() string {
									cfg := m.Config.Get()
									if cfg.GistFileName != "" && cfg.GistID != "" {
										return "GitHub Gist (" + cfg.GistFileName + ")"
									}
									return "GitHub Gist"
								},
								Checked:  func() bool { return m.Config.Get().SyncProvider == keptcore.ProviderGist },
								OnSelect: func() { m.SwitchProvider(keptcore.ProviderGist) },
							},
							ui.MenuSeparator{},
							ui.MenuItem{Text: "立即拉取", Icon: lucide.Download, Shortcut: "mod+r", OnSelect: func() { m.PullRemote(false, false) }},
							ui.MenuItem{Text: "立即推送", Icon: lucide.Upload, Shortcut: "mod+shift+r", OnSelect: func() { m.PushRemote(false) }},
							ui.MenuSeparator{},
							ui.MenuItem{Text: "同步设置…", Icon: lucide.Settings, OnSelect: func() { m.Route.Set(RouteSettings) }},
						},
					},
				},
			},
		},
	}
}

func sectionLabel(title string) core.Node {
	return core.Text{Class: "text-[11px] font-semibold text-gv-fg3 px-2 pt-4 pb-1", Content: title}
}

func sidebarRow(label string, glyph func() *core.SVG, tint uint32, count func() int, active func() bool, onPress func()) core.Node {
	return core.View{
		Role:    core.RoleButton,
		Label:   label,
		ClassFunc: func() string {
			if active() {
				return "flex-row items-center gap-2.5 h-[30px] px-2 rounded-[7px] bg-gv-sel"
			}
			return "flex-row items-center gap-2.5 h-[30px] px-2 rounded-[7px] hover:bg-gv-fill"
		},
		OnPress: func(core.PressEvent) { onPress() },
		Children: []core.Node{
			categoryBadge(glyph, tint, 20),
			core.Text{
				MaxLines: 1,
				ClassFunc: func() string {
					if active() {
						return "flex-1 text-[13px] font-semibold text-gv-fg"
					}
					return "flex-1 text-[13px] text-gv-fg"
				},
				Content: label,
			},
			core.Show{
				When: func() bool { return count != nil && count() > 0 },
				Then: func(*core.Scope) core.Node {
					return core.Text{
						Class:       "text-[11.5px] font-medium text-gv-fg2 tabular-nums",
						ContentFunc: func() string { return fmt.Sprintf("%d", count()) },
					}
				},
			},
		},
	}
}

func folderTreeNodes(cx *core.Scope, m *AppModel, f keptcore.FolderSummary) []core.Node {
	expanded := m.ExpandedFolders.Get()[f.Path]
	active := func() bool {
		return m.Route.Get() == RouteBookmarks && m.Filter.Get().Kind == FilterFolder && m.Filter.Get().FolderPath == f.Path
	}
	folder := f
	row := ui.ContextMenu{
		Trigger: core.View{
			Role: core.RoleButton,
			ClassFunc: func() string {
				if active() {
					return "flex-row items-center gap-1.5 h-[28px] pr-2 rounded-[7px] bg-gv-sel"
				}
				return "flex-row items-center gap-1.5 h-[28px] pr-2 rounded-[7px] hover:bg-gv-fill"
			},
			Style: core.Style{Padding: core.Edges{Left: core.Points(6 + folder.Depth*14)}},
			OnPress: func(core.PressEvent) {
				m.SetFilter(SidebarFilter{Kind: FilterFolder, FolderPath: folder.Path})
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{Width: core.Pt(14), AlignItems: core.AlignCenter},
					OnPress: func(core.PressEvent) {
						if len(folder.Children) == 0 {
							return
						}
						next := map[string]bool{}
						for k, v := range m.ExpandedFolders.Get() {
							next[k] = v
						}
						next[folder.Path] = !expanded
						m.ExpandedFolders.Set(next)
					},
					Children: func() []core.Node {
						if len(folder.Children) == 0 {
							return nil
						}
						if expanded {
							return []core.Node{icon(lucide.ChevronDown(), 11, "text-gv-fg3")}
						}
						return []core.Node{icon(lucide.ChevronRight(), 11, "text-gv-fg3")}
					}(),
				},
				iconColor(lucide.Folder(), 15, themeColor(cx, "gv-accent")),
				core.Text{MaxLines: 1, Class: "flex-1 text-[13px] text-gv-fg", Content: folder.Name},
				core.Text{Class: "text-[11.5px] text-gv-fg3 tabular-nums", Content: fmt.Sprintf("%d", folder.TotalCount)},
			},
		},
		Children: []core.Node{
			ui.MenuItem{Text: "新建子文件夹…", Icon: lucide.FolderPlus, OnSelect: func() {
				m.FolderModal.Set(FolderModalState{Open: true, ParentPath: folder.Path})
			}},
			ui.MenuItem{Text: "重命名…", Icon: lucide.Pencil, OnSelect: func() {
				m.FolderModal.Set(FolderModalState{Open: true, RenamePath: folder.Path, Draft: folder.Name})
			}},
			ui.MenuSeparator{},
			ui.MenuItem{Text: "删除文件夹", Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { m.DeleteFolder(folder.Path) }},
		},
	}

	out := []core.Node{row}
	if expanded {
		for _, child := range folder.Children {
			out = append(out, folderTreeNodes(cx, m, child)...)
		}
	}
	return out
}

func paneHandle(cx *core.Scope, width *core.Signal[float32], clamp func(float32) float32, persist func()) core.Node {
	var start float32
	return ui.ResizeHandle{
		Label:       "调整分栏宽度",
		OnDragStart: func() { start = width.Get() },
		OnDragMove: func(offset core.Points) {
			width.Set(clamp(start + float32(offset)))
		},
		OnDragEnd: func(core.Points) { persist() },
	}
}
