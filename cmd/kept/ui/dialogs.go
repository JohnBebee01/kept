package ui

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

func quickCaptureDialog(cx *core.Scope, m *AppModel) core.Node {
	save := func() {
		if _, ok := keptcore.NormalizeHTTPURL(m.QuickURL.Get()); !ok {
			m.ToastError("链接无效", "请输入有效的 http:// 或 https:// 地址")
			return
		}
		m.SaveDraft()
	}
	fetchTitle := func() {
		u, ok := keptcore.NormalizeHTTPURL(m.QuickURL.Get())
		if !ok {
			m.ToastError("链接无效", "请先输入有效的 http:// 或 https:// 地址")
			return
		}
		m.QuickBusy.Set(true)
		go func() {
			t := keptcore.FetchTitle(context.Background(), u)
			m.Scope.Post(func() {
				m.QuickBusy.Set(false)
				if t != "" {
					m.QuickTitle.Set(t)
				} else {
					m.ToastInfo("未获取到标题", "可手动输入")
				}
			})
		}()
	}
	return ui.Dialog{
		TestID: "quick-capture-dialog",
		Open:   m.QuickOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				m.QuickOpen.Set(false)
				m.EditingID.Set("")
			}
		},
		TitleFunc: func() string {
			if m.EditingID.Get() != "" {
				return "编辑书签"
			}
			return "新建书签"
		},
		DescriptionFunc: func() string {
			if m.EditingID.Get() != "" {
				return "修改链接、标题、文件夹或本地备注"
			}
			return "支持剪贴板读取、自动抓取标题与重复检测（⌘N / ⌘⇧B）"
		},
		Style: core.Style{Width: core.Pt(480), MaxWidth: core.Pct(92)},
		Children: []core.Node{
			core.View{
				Class: "gap-3.5",
				Children: []core.Node{
					core.View{
						Class: "gap-1",
						Children: []core.Node{
							core.View{
								Class: "flex-row items-center justify-between",
								Children: []core.Node{
									core.Text{Class: "text-[11.5px] font-semibold text-gv-fg2", Content: "链接地址 *"},
									core.View{
										Class: "flex-row items-center gap-1",
										Children: []core.Node{
											ui.Button{Text: "读取剪贴板", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() {
												m.Scope.ReadClipboard(func(text string) {
													u, ok := keptcore.ExtractURL(text)
													if !ok {
														m.ToastInfo("未检测到链接", "剪贴板中没有有效的 http/https 链接")
														return
													}
													m.QuickURL.Set(u)
													m.QuickFolder.Set(keptcore.SuggestFolder(u, m.Nodes.Get()))
													fetchTitle()
												})
											}},
											ui.Button{Text: "抓取标题", Icon: lucide.WandSparkles, Variant: ui.ButtonGhost, Size: ui.SizeSmall, Busy: m.QuickBusy.Get, OnPress: fetchTitle},
										},
									},
								},
							},
							ui.Input{
								Placeholder:   "https://example.com",
								AutoFocus:     m.QuickURL.Get() == "",
								NoAutoCorrect: true,
								Value:         m.QuickURL.Get,
								OnChange: func(v string) {
									m.QuickURL.Set(v)
									if m.EditingID.Get() == "" {
										if norm, ok := keptcore.NormalizeHTTPURL(v); ok {
											m.QuickFolder.Set(keptcore.SuggestFolder(norm, m.Nodes.Get()))
										}
									}
								},
							},
							core.Show{
								When: func() bool {
									if m.EditingID.Get() != "" {
										return false
									}
									norm, ok := keptcore.NormalizeHTTPURL(m.QuickURL.Get())
									if !ok {
										return false
									}
									return keptcore.ExistingURLKeys(m.Nodes.Get())[keptcore.CanonicalURLKey(norm)]
								},
								Then: func(*core.Scope) core.Node {
									return core.Text{Class: "text-[11px] font-medium text-gv-warn", Content: "⚠ 书签库中已存在相同链接"}
								},
							},
						},
					},
					core.View{
						Class: "gap-1",
						Children: []core.Node{
							core.View{
								Class: "flex-row items-center gap-2",
								Children: []core.Node{
									core.Text{Class: "text-[11.5px] font-semibold text-gv-fg2", Content: "标题"},
									core.Show{
										When: m.QuickBusy.Get,
										Then: func(*core.Scope) core.Node {
											return core.Text{Class: "text-[11px] text-gv-fg3", Content: "正在抓取网页标题…"}
										},
									},
								},
							},
							ui.Input{
								Placeholder:    "留空自动使用域名",
								AutoFocus:      m.QuickURL.Get() != "",
								SubmitBehavior: core.SubmitBehaviorSubmit,
								Value:          m.QuickTitle.Get,
								OnChange:       m.QuickTitle.Set,
								OnSubmit:       func(string) { save() },
							},
						},
					},
					core.View{
						Class: "gap-1.5",
						Children: []core.Node{
							core.Text{Class: "text-[11.5px] font-semibold text-gv-fg2", Content: "目标文件夹"},
							folderPickerWidget(cx, m, m.QuickFolder, 188, true),
						},
					},
					core.View{
						Class: "gap-1",
						Children: []core.Node{
							core.Text{Class: "text-[11.5px] font-semibold text-gv-fg2", Content: "备注（仅本地，可选）"},
							ui.Input{
								Placeholder: "输入补充说明…",
								Value:       m.QuickNote.Get,
								OnChange:    m.QuickNote.Set,
							},
						},
					},
				},
			},
		},
		Footer: []core.Node{
			ui.Button{Text: "预览", Variant: ui.ButtonGhost, OnPress: func() {
				if norm, ok := keptcore.NormalizeHTTPURL(m.QuickURL.Get()); ok {
					m.QuickOpen.Set(false)
					m.OpenQuickPreview(norm, m.QuickTitle.Get())
				} else {
					m.ToastInfo("请先输入有效链接", "")
				}
			}},
			ui.Button{Text: "取消", Variant: ui.ButtonSecondary, OnPress: func() { m.QuickOpen.Set(false); m.EditingID.Set("") }},
			ui.Button{
				TextFunc: func() string {
					if m.EditingID.Get() != "" {
						return "保存更改"
					}
					return "保存书签"
				},
				Variant: ui.ButtonPrimary,
				OnPress: save,
			},
		},
	}
}

func quickPreviewDialog(cx *core.Scope, m *AppModel) core.Node {
	confirmSave := func() {
		u := m.ModalNavURL.Get()
		if u == "" {
			u = m.QuickURL.Get()
		}
		if _, ok := keptcore.NormalizeHTTPURL(u); !ok {
			m.ToastError("链接无效", "当前页面不是有效的 http:// 或 https:// 地址")
			return
		}
		title := m.QuickTitle.Get()
		if strings.TrimSpace(title) == "" {
			title = m.ModalTitle.Get()
		}
		m.AddBookmark(title, u, m.QuickFolder.Get(), "")
		m.PreviewModal.Set(nil)
	}
	return ui.Dialog{
		TestID: "quick-preview-dialog",
		Open:   func() bool { return m.PreviewModal.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				m.PreviewModal.Set(nil)
			}
		},
		Style: core.Style{Width: core.Pt(1060), MaxWidth: core.Pct(94), MaxHeight: core.Pct(90), Padding: core.All(14)},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				target := m.PreviewModal.Get()
				if target == nil {
					return nil
				}
				isAlreadySaved := func() bool {
					u := m.ModalNavURL.Get()
					if u == "" {
						u = target.URL
					}
					norm, ok := keptcore.NormalizeHTTPURL(u)
					if !ok {
						return false
					}
					return keptcore.ExistingURLKeys(m.Nodes.Get())[keptcore.CanonicalURLKey(norm)]
				}
				return core.View{
					Class: "gap-2.5",
					Children: []core.Node{
						// Single compact Safari-style top bar (replaces redundant Title + URL bar + empty Footer)
						core.View{
							Class: "flex-row items-center gap-2",
							Children: []core.Node{
								core.View{
									Class: "flex-row items-center gap-0.5",
									Children: []core.Node{
										ui.Button{Icon: lucide.ChevronLeft, Label: "后退", Variant: ui.ButtonGhost, Side: 28, IconSize: 14,
											Disabled: func() bool { return !m.ModalBack.Get() }, OnPress: m.ModalWebRef.GoBack},
										ui.Button{Icon: lucide.ChevronRight, Label: "前进", Variant: ui.ButtonGhost, Side: 28, IconSize: 14,
											Disabled: func() bool { return !m.ModalFwd.Get() }, OnPress: m.ModalWebRef.GoForward},
										ui.Button{Icon: lucide.RotateCw, Label: "刷新", Variant: ui.ButtonGhost, Side: 28, IconSize: 14,
											Busy: m.ModalLoad.Get, OnPress: m.ModalWebRef.Reload},
									},
								},
								// Rounded pill address bar
								core.View{
									Class: "flex-1 flex-row items-center gap-1.5 h-[30px] pl-3 pr-1 rounded-full bg-gv-fill border border-gv-line-soft",
									Children: []core.Node{
										icon(lucide.Globe(), 12, "text-gv-fg3"),
										core.Text{MaxLines: 1, Class: "flex-1 text-[12px] text-gv-fg2", ContentFunc: func() string {
											if u := m.ModalNavURL.Get(); u != "" {
												return u
											}
											return target.URL
										}},
										ui.Button{Icon: lucide.Copy, Label: "复制链接", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
											Tint: func() core.Color { return themeColor(cx, "gv-fg2") },
											OnPress: func() {
												u := m.ModalNavURL.Get()
												if u == "" {
													u = target.URL
												}
												cx.SetClipboard(u)
												m.ToastInfo("已复制当前页面链接", u)
											}},
										ui.Button{Icon: lucide.ExternalLink, Label: "默认浏览器打开", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
											Tint: func() core.Color { return themeColor(cx, "gv-fg2") },
											OnPress: func() {
												u := m.ModalNavURL.Get()
												if u == "" {
													u = target.URL
												}
												cx.OpenURL(u, nil)
											}},
									},
								},
								ui.Button{Icon: lucide.X, Label: "关闭预览", Variant: ui.ButtonGhost, Side: 28, IconSize: 15,
									Tint: func() core.Color { return themeColor(cx, "gv-fg2") },
									OnPress: func() { m.PreviewModal.Set(nil) }},
							},
						},
						// Left/Right split when previewing a NEW unbookmarked URL (fixed height, zero screen overflow!)
						core.View{
							Class: "flex-row gap-3",
							Style: core.Style{Height: core.Pt(540), FlexShrink: core.NoShrink},
							Children: []core.Node{
								// Left: full-height WebKit preview surface
								core.View{
									Class: "flex-1 border border-gv-line rounded-[10px] overflow-hidden",
									Children: []core.Node{
										core.WebView{
											Ref:                 &m.ModalWebRef,
											Source:              core.WebSrc(target.URL),
											BackForwardGestures: true,
											Style:               core.Style{FlexGrow: 1},
											OnLoadStart: func(nav core.WebNavigation) {
												m.ModalLoad.Set(true)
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
									},
								},
								// Right: always-visible save panel ONLY for unbookmarked URLs
								core.Show{
									When: func() bool { return !isAlreadySaved() },
									Then: func(cx *core.Scope) core.Node {
										return core.View{
											Style: core.Style{Width: core.Pt(320), FlexShrink: core.NoShrink},
											Class: "p-3.5 rounded-[10px] bg-gv-fill border border-gv-line gap-3",
											Children: []core.Node{
												core.Text{Class: "text-[13.5px] font-semibold text-gv-fg", Content: "收藏到 Kept"},
												core.View{
													Class: "gap-1",
													Children: []core.Node{
														core.Text{Class: "text-[11.5px] font-medium text-gv-fg2", Content: "网页标题"},
														ui.Input{Placeholder: "加载完成后自动填入", Value: m.QuickTitle.Get, OnChange: m.QuickTitle.Set},
													},
												},
												core.View{
													Class: "flex-1 gap-1 overflow-hidden",
													Children: []core.Node{
														core.Text{Class: "text-[11.5px] font-medium text-gv-fg2", Content: "目标文件夹"},
														folderPickerWidget(cx, m, m.QuickFolder, 280, true),
													},
												},
												core.View{
													Class: "flex-row items-center justify-end gap-2 pt-1",
													Children: []core.Node{
														ui.Button{Text: "取消", Variant: ui.ButtonSecondary, OnPress: func() { m.PreviewModal.Set(nil) }},
														ui.Button{Text: "确认收藏", Icon: lucide.BookmarkPlus, Variant: ui.ButtonPrimary, OnPress: confirmSave},
													},
												},
											},
										}
									},
								},
							},
						},
					},
				}
			}),
		},
	}
}

func folderDialog(cx *core.Scope, m *AppModel) core.Node {
	return ui.Dialog{
		Open: func() bool { return m.FolderModal.Get().Open },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				m.FolderModal.Set(FolderModalState{})
			}
		},
		TitleFunc: func() string {
			st := m.FolderModal.Get()
			if st.RenamePath != "" {
				return "重命名文件夹"
			}
			if st.ParentPath != "" {
				return "新建子文件夹"
			}
			return "新建文件夹"
		},
		Children: []core.Node{
			ui.Input{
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
			},
		},
		Footer: []core.Node{
			ui.Button{Text: "取消", Variant: ui.ButtonSecondary, OnPress: func() { m.FolderModal.Set(FolderModalState{}) }},
			ui.Button{Text: "确定", Variant: ui.ButtonPrimary, OnPress: m.SubmitFolderModal},
		},
	}
}

func moveBookmarkDialog(cx *core.Scope, m *AppModel) core.Node {
	confirm := func() {
		target := m.MoveTarget.Get()
		if target == nil {
			return
		}
		m.MoveBookmark(target.ID, m.MoveFolder.Get())
		m.MoveTarget.Set(nil)
	}
	isMobile := cx.Env().OS() == core.OSIOS
	dlgStyle := core.Style{Width: core.Pt(440), MaxWidth: core.Pct(92)}
	treeH := core.Points(240)
	if isMobile {
		dlgStyle = core.Style{Width: core.Pct(100), MaxWidth: core.Pct(100)}
		treeH = 260
	}
	return ui.Dialog{
		TestID: "move-bookmark-dialog",
		Open:   func() bool { return m.MoveTarget.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				m.MoveTarget.Set(nil)
			}
		},
		Title: "移动到文件夹",
		DescriptionFunc: func() string {
			if t := m.MoveTarget.Get(); t != nil {
				return t.Title
			}
			return ""
		},
		Style: dlgStyle,
		Children: []core.Node{
			folderPickerWidget(cx, m, m.MoveFolder, treeH, true),
		},
		Footer: []core.Node{
			ui.Button{Text: "取消", Variant: ui.ButtonSecondary, OnPress: func() { m.MoveTarget.Set(nil) }},
			ui.Button{Text: "移动到此处", Variant: ui.ButtonPrimary, OnPress: confirm},
		},
	}
}

func confirmDangerDialog(cx *core.Scope, m *AppModel) core.Node {
	return ui.AlertDialog{
		TestID: "confirm-danger-dialog",
		Open:   func() bool { return m.ConfirmState.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				m.ConfirmState.Set(nil)
			}
		},
		TitleFunc: func() string {
			if st := m.ConfirmState.Get(); st != nil {
				return st.Title
			}
			return "确认操作"
		},
		DescriptionFunc: func() string {
			st := m.ConfirmState.Get()
			if st == nil {
				return ""
			}
			if st.Detail != "" {
				return st.Message + "\n" + st.Detail
			}
			return st.Message
		},
		Actions: []ui.AlertAction{
			{
				Text:    "取消",
				Variant: ui.ButtonSecondary,
				Role:    core.AlertCancel,
			},
			{
				TextFunc: func() string {
					if st := m.ConfirmState.Get(); st != nil && st.ConfirmLabel != "" {
						return st.ConfirmLabel
					}
					return "确定"
				},
				Variant: ui.ButtonDanger,
				Role:    core.AlertDestructive,
				OnPress: func() {
					if st := m.ConfirmState.Get(); st != nil && st.OnConfirm != nil {
						st.OnConfirm()
					}
				},
			},
		},
	}
}
