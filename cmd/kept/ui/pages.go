package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
	"kept/internal/keptcore"
)

func firstRef(refs []*core.Ref) *core.Ref {
	if len(refs) > 0 {
		return refs[0]
	}
	return nil
}

func cleanupHealthView(cx *core.Scope, m *AppModel, scrollRef ...*core.Ref) core.Node {
	isMobile := cx.Env().OS() == core.OSIOS
	padClass := "w-full max-w-[700px] self-center px-7 pt-6 pb-10 gap-5"
	if isMobile {
		padClass = "w-full px-4 pt-4 gap-4"
	}
	return core.Scroll{
		Ref:   firstRef(scrollRef),
		Class: "flex-1 bg-gv-canvas",
		StyleFunc: func() core.Style {
			if isMobile {
				return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx) + 20}}
			}
			return core.Style{}
		},
		Children: []core.Node{
			core.View{
				Class: padClass,
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						nodes := m.Nodes.Get()
						groups := keptcore.BuildDuplicateGroups(nodes)
						tracking := keptcore.FindTrackingBookmarks(nodes)
						empties := keptcore.FindEmptyFolders(nodes)
						longTitles := keptcore.FindLongTitleBookmarks(nodes, 50)

						var blocks []core.Node

						// Summary row
						blocks = append(blocks, sectionBlock("数据体检概览", card(
							core.View{
								Class: "flex-row flex-wrap items-center gap-4 px-4 py-3.5",
								Children: []core.Node{
									statMini("书签总数", fmt.Sprintf("%d", keptcore.CountBookmarks(nodes))),
									statMini("完全重复", fmt.Sprintf("%d 组", len(groups))),
									statMini("追踪参数", fmt.Sprintf("%d 条", len(tracking))),
									statMini("空目录", fmt.Sprintf("%d 个", len(empties))),
									statMini("长标题 (>50)", fmt.Sprintf("%d 条", len(longTitles))),
								},
							},
						)))

						// Dead Link Checker card
						blocks = append(blocks, deadLinkCheckerSection(cx, m))

						// Exact duplicate groups
						var dupRows []core.Node
						if len(groups) == 0 {
							dupRows = append(dupRows, core.View{
								Class: "flex-row items-center gap-2.5 px-4 py-3.5",
								Children: []core.Node{
									iconColor(lucide.CircleCheck(), 16, themeColor(cx, "gv-success")),
									core.Text{Class: "text-[13px] text-gv-fg", Content: "未发现完全重复的 URL，书签非常干净。"},
								},
							})
						} else {
							for _, g := range groups {
								group := g
								dupRows = append(dupRows, core.View{
									Class: "flex-row items-center gap-3 px-4 py-3",
									Children: []core.Node{
										siteBadge(m, group.Items[0].Monogram(), group.Items[0].URL, group.Items[0].Host(), 28, false),
										core.View{
											Class: "flex-1 gap-0.5 overflow-hidden",
											Children: []core.Node{
												core.Text{MaxLines: 1, Class: "text-[13px] font-semibold text-gv-fg", Content: fmt.Sprintf("%s（重复 %d 条）", group.Items[0].Title, len(group.Items))},
												core.Text{MaxLines: 1, Class: "text-[11px] text-gv-fg2", Content: group.Key},
											},
										},
										ui.Button{Text: "保留 1 条并清理", Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: func() { m.DedupeGroup(group) }},
									},
								})
							}
						}
						blocks = append(blocks, sectionBlock("完全重复链接", card(dupRows...)))

						// Actionable optimizations: tracking params, empty folders, LAN IPs
						var optRows []core.Node
						if len(tracking) > 0 {
							optRows = append(optRows, settingsRow(
								fmt.Sprintf("追踪参数链接（%d 条）", len(tracking)),
								"自动移除 URL 中的 utm_* / spm / fbclid / gclid 等追踪参数",
								ui.Button{Text: "一键净化", Variant: ui.ButtonTinted, Size: ui.SizeSmall, OnPress: m.CleanAllTrackingParams},
							))
						}
						if len(empties) > 0 {
							optRows = append(optRows, settingsRow(
								fmt.Sprintf("空文件夹（%d 个）", len(empties)),
								strings.Join(empties, "、"),
								ui.Button{Text: "删除空目录", Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: m.DeleteAllEmptyFolders},
							))
						}
						if len(optRows) == 0 {
							optRows = append(optRows, core.View{
								Class: "flex-row items-center gap-2.5 px-4 py-3.5",
								Children: []core.Node{
									iconColor(lucide.Sparkles(), 15, themeColor(cx, "gv-success")),
									core.Text{Class: "text-[13px] text-gv-fg", Content: "当前没有可一键清理的冗余项。"},
								},
							})
						}
						blocks = append(blocks, sectionBlock("优化建议", card(optRows...)))

						// Long titles sample
						if len(longTitles) > 0 {
							limit := len(longTitles)
							if limit > 12 {
								limit = 12
							}
							var ltRows []core.Node
							for _, item := range longTitles[:limit] {
								b := item
								ltRows = append(ltRows, core.View{
									Class: "flex-row items-center gap-3 px-4 py-2.5",
									Children: []core.Node{
										siteBadge(m, b.Monogram(), b.URL, b.Host(), 24, false),
										core.View{
											Class: "flex-1 gap-0.5 overflow-hidden",
											Children: []core.Node{
												core.Text{MaxLines: 1, Class: "text-[12.5px] font-medium text-gv-fg", Content: b.Title},
												core.Text{MaxLines: 1, Class: "text-[11px] text-gv-fg2", Content: fmt.Sprintf("%s · %d 字", b.DisplayFolder(), len([]rune(b.Title)))},
											},
										},
										ui.Button{Icon: lucide.Compass, Label: "预览网页", Variant: ui.ButtonGhost, Side: 26, IconSize: 14,
											Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() {
												m.OpenQuickPreview(b.URL, b.Title)
											}},
										ui.Button{Icon: lucide.FolderOpen, Label: "定位到文件夹", Variant: ui.ButtonGhost, Side: 26, IconSize: 14,
											Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() {
												m.RevealBookmarkInFolder(b)
											}},
										ui.Button{Text: "编辑", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
											m.StartEdit(b)
										}},
										ui.Button{Icon: lucide.Trash, Label: "删除书签", Variant: ui.ButtonGhost, Side: 26, IconSize: 14,
											Tint: func() core.Color { return themeColor(cx, "gv-danger") }, OnPress: func() {
												m.DeleteBookmark(b)
											}},
									},
								})
							}
							blocks = append(blocks, sectionBlock(fmt.Sprintf("超长标题（显示前 %d / 共 %d 条）", limit, len(longTitles)), card(ltRows...)))
						}

						return core.View{Class: "gap-5", Children: blocks}
					}),
				},
			},
		},
	}
}

func statMini(label, value string) core.Node {
	return core.View{
		Class: "flex-1 gap-0.5",
		Children: []core.Node{
			core.Text{Class: "text-[11px] text-gv-fg2", Content: label},
			core.Text{Class: "text-[17px] font-bold text-gv-fg tabular-nums", Content: value},
		},
	}
}

func deadLinkCheckerSection(cx *core.Scope, m *AppModel) core.Node {
	mode := m.LinkCheckMode.Get()
	busy := m.LinkCheckBusy.Get()
	done := m.LinkCheckDone.Get()
	total := m.LinkCheckTotal.Get()
	activeFilter := m.LinkCheckFilter.Get()

	chip := func(key, label string, count int, tint core.Color) core.Node {
		isOn := activeFilter == key
		return core.View{
			Role:    core.RoleButton,
			OnPress: func(core.PressEvent) { m.LinkCheckFilter.Set(key) },
			Class:   "h-[24px] px-2.5 rounded-full items-center justify-center",
			StyleFunc: func() core.Style {
				if isOn {
					return core.Style{Background: tint}
				}
				return core.Style{Background: themeColor(cx, "gv-fill")}
			},
			Children: []core.Node{
				core.Text{
					Style: core.Style{
						FontSize:   11.5,
						FontWeight: 500,
						Color: func() core.Color {
							if isOn {
								return core.RGB(0xffffff)
							}
							return themeColor(cx, "gv-fg2")
						}(),
					},
					Content: fmt.Sprintf("%s %d", label, count),
				},
			},
		}
	}

	var rows []core.Node
	rows = append(rows, settingsRow(
		"检测模式",
		"按域名去重探测更快（如 github.com 的 98 条只请求 1 次）；按链接可查单篇文章 404",
		ui.Select[string]{
			Style: core.Style{Width: core.Pt(164)},
			Options: []ui.Option[string]{
				{Value: "domain", Label: "按域名检测（推荐）"},
				{Value: "url", Label: "按链接逐条检测"},
			},
			Value:    m.LinkCheckMode.Get,
			OnChange: func(v string) {
				if !busy {
					m.LinkCheckMode.Set(v)
				}
			},
		},
	))

	rows = append(rows, settingsRow(
		"过滤全部 IP 地址（不加入失效检测）",
		"自动跳过公网 IP（如 183.6.x.x）、内网 IP（10.x / 192.168.x）、IPv6 与 localhost",
		ui.Switch{
			Checked:  m.LinkCheckSkipLAN.Get,
			OnChange: m.LinkCheckSkipLAN.Set,
		},
	))

	rows = append(rows, settingsRow(
		func() string {
			if mode == "domain" {
				return "开始按域名检测失效"
			}
			return "开始按链接检测失效（HEAD + 回退 GET）"
		}(),
		func() string {
			if busy {
				unit := "个域名"
				if mode == "url" {
					unit = "条链接"
				}
				return fmt.Sprintf("正在并发检测 %d / %d %s…", done, total, unit)
			}
			return "404/410/DNS 失败/超时判为失效；403 反爬与需登录单独归为「需确认」"
		}(),
		core.View{
			Class: "flex-row items-center gap-2",
			Children: func() []core.Node {
				if busy {
					return []core.Node{
						ui.Button{Text: "停止检测", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: m.StopLinkCheck},
					}
				}
				return []core.Node{
					ui.Button{Text: "开始检测", Icon: lucide.Activity, Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: m.StartLinkCheck},
				}
			}(),
		},
	))

	if busy && total > 0 {
		pct := float32(done) / float32(total) * 100
		rows = append(rows, core.View{
			Class: "px-4 py-2.5",
			Children: []core.Node{
				core.View{
					Class: "h-[4px] rounded-full bg-gv-fill overflow-hidden",
					Children: []core.Node{
						core.View{
							Class: "h-full rounded-full bg-gv-accent",
							Style: core.Style{Width: core.Pct(pct)},
						},
					},
				},
			},
		})
	}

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
			rows = append(rows, core.View{
				Class: "flex-row flex-wrap items-center gap-1.5 px-4 py-2.5",
				Children: []core.Node{
					chip("broken", "失效域名", len(brokenList), themeColor(cx, "gv-danger")),
					chip("warn", "需确认", len(warnList), themeColor(cx, "gv-warn")),
					chip("ok", "正常", len(okList), themeColor(cx, "gv-success")),
					chip("skipped", "已跳过IP", len(skipList), themeColor(cx, "gv-fg3")),
				},
			})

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

			if len(shown) == 0 {
				rows = append(rows, core.View{
					Class: "px-4 py-4 items-center",
					Children: []core.Node{
						core.Text{Class: "text-[12.5px] text-gv-fg2", Content: "该分类下暂无域名"},
					},
				})
			} else {
				limit := len(shown)
				if limit > 80 {
					limit = 80
				}
				for _, r := range shown[:limit] {
					res := r
					badgeColor := themeColor(cx, "gv-fg3")
					switch res.Status {
					case keptcore.LinkBroken:
						badgeColor = themeColor(cx, "gv-danger")
					case keptcore.LinkWarn:
						badgeColor = themeColor(cx, "gv-warn")
					case keptcore.LinkOK:
						badgeColor = themeColor(cx, "gv-success")
					}
					rows = append(rows, core.View{
						Class: "flex-row items-center gap-2.5 px-4 py-2.5",
						Children: []core.Node{
							siteBadge(m, strings.ToUpper(res.Domain[:1]), res.ProbeURL, res.Domain, 24, res.Status == keptcore.LinkSkipped),
							core.View{
								Class: "flex-1 gap-0.5 overflow-hidden",
								Children: []core.Node{
									core.Text{MaxLines: 1, Class: "text-[12.5px] font-semibold text-gv-fg", Content: fmt.Sprintf("%s（%d 条书签）", res.Domain, res.BookmarkCount())},
									core.View{
										Class: "flex-row items-center gap-1.5",
										Children: []core.Node{
											core.Text{MaxLines: 1, Style: core.Style{FontSize: 11, FontWeight: 600, Color: badgeColor}, Content: res.Reason},
											core.Text{MaxLines: 1, Class: "text-[11px] text-gv-fg3", Content: "· " + res.ProbeURL},
										},
									},
								},
							},
							ui.Button{Text: "筛选", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() { m.FilterByDomain(res.Domain) }},
							ui.Button{Text: "预览", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() { m.OpenQuickPreview(res.ProbeURL, res.Domain) }},
							ui.Button{Icon: lucide.Folder, Label: "移至待核查", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
								Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() { m.MoveDomainBookmarksToReview(res) }},
							ui.Button{Icon: lucide.X, Label: "忽略", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
								Tint: func() core.Color { return themeColor(cx, "gv-fg3") }, OnPress: func() { m.DismissDomainCheckResult(res.Domain) }},
							ui.Button{Icon: lucide.Trash, Label: "删除此域名全部书签", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
								Tint: func() core.Color { return themeColor(cx, "gv-danger") }, OnPress: func() { m.DeleteDomainBookmarks(res) }},
						},
					})
				}
			}
		}
	} else {
		results := m.LinkCheckResults.Get()
		if len(results) > 0 {
			var okList, warnList, brokenList, skipList []keptcore.LinkCheckResult
			for _, r := range results {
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
			actionBar := []core.Node{
				chip("broken", "失效", len(brokenList), themeColor(cx, "gv-danger")),
				chip("warn", "需确认", len(warnList), themeColor(cx, "gv-warn")),
				chip("ok", "正常", len(okList), themeColor(cx, "gv-success")),
				chip("skipped", "已跳过IP", len(skipList), themeColor(cx, "gv-fg3")),
				core.View{Class: "flex-1"},
			}
			if len(brokenList) > 0 && !busy {
				actionBar = append(actionBar,
					ui.Button{Text: "移至待核查", Variant: ui.ButtonTinted, Size: ui.SizeSmall, OnPress: m.MoveAllBrokenLinksToReview},
					ui.Button{Text: "清理全部失效", Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: m.DeleteAllBrokenLinks},
				)
			}
			rows = append(rows, core.View{
				Class:    "flex-row flex-wrap items-center gap-1.5 px-4 py-2.5",
				Children: actionBar,
			})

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

			if len(shown) == 0 {
				rows = append(rows, core.View{
					Class: "px-4 py-4 items-center",
					Children: []core.Node{
						core.Text{Class: "text-[12.5px] text-gv-fg2", Content: "该分类下暂无记录"},
					},
				})
			} else {
				limit := len(shown)
				if limit > 60 {
					limit = 60
				}
				for _, r := range shown[:limit] {
					res := r
					badgeColor := themeColor(cx, "gv-fg3")
					switch res.Status {
					case keptcore.LinkBroken:
						badgeColor = themeColor(cx, "gv-danger")
					case keptcore.LinkWarn:
						badgeColor = themeColor(cx, "gv-warn")
					case keptcore.LinkOK:
						badgeColor = themeColor(cx, "gv-success")
					}
					rows = append(rows, core.View{
						Class: "flex-row items-center gap-2.5 px-4 py-2.5",
						Children: []core.Node{
							siteBadge(m, res.Item.Monogram(), res.Item.URL, res.Item.Host(), 24, res.Status == keptcore.LinkSkipped),
							core.View{
								Class: "flex-1 gap-0.5 overflow-hidden",
								Children: []core.Node{
									core.Text{MaxLines: 1, Class: "text-[12.5px] font-medium text-gv-fg", Content: res.Item.Title},
									core.View{
										Class: "flex-row items-center gap-1.5",
										Children: []core.Node{
											core.Text{MaxLines: 1, Style: core.Style{FontSize: 11, FontWeight: 600, Color: badgeColor}, Content: res.Reason},
											core.Text{MaxLines: 1, Class: "text-[11px] text-gv-fg3", Content: "· " + res.Item.DisplayFolder()},
											core.Text{MaxLines: 1, Class: "text-[11px] text-gv-fg3", Content: "· " + res.Item.DisplaySubtitle()},
										},
									},
								},
							},
							ui.Button{Text: "预览", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() {
								m.OpenQuickPreview(res.Item.URL, res.Item.Title)
							}},
							ui.Button{Icon: lucide.ExternalLink, Label: "浏览器打开", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
								Tint: func() core.Color { return themeColor(cx, "gv-fg2") }, OnPress: func() { cx.OpenURL(res.Item.URL, nil) }},
							ui.Button{Icon: lucide.X, Label: "忽略", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
								Tint: func() core.Color { return themeColor(cx, "gv-fg3") }, OnPress: func() { m.DismissLinkCheckResult(res.Item.ID) }},
							ui.Button{Icon: lucide.Trash, Label: "删除书签", Variant: ui.ButtonGhost, Side: 24, IconSize: 12,
								Tint: func() core.Color { return themeColor(cx, "gv-danger") }, OnPress: func() { m.DeleteCheckedBookmark(res.Item) }},
						},
					})
				}
			}
		}
	}

	return sectionBlock("失效检测（域名 / 链接）", card(rows...))
}

func versionsView(cx *core.Scope, m *AppModel, scrollRef ...*core.Ref) core.Node {
	isMobile := cx.Env().OS() == core.OSIOS
	remoteEditing := core.NewSignal(cx, false)
	remoteSelected := core.NewSignalFunc(cx, map[string]bool{}, neverEqual[map[string]bool])
	snapEditing := core.NewSignal(cx, false)
	snapSelected := core.NewSignalFunc(cx, map[string]bool{}, neverEqual[map[string]bool])
	cloneSel := func(src map[string]bool) map[string]bool {
		dst := make(map[string]bool, len(src))
		for k, v := range src {
			if v {
				dst[k] = true
			}
		}
		return dst
	}
	selCircle := func(selected bool) core.Node {
		if selected {
			return core.View{
				Class: "w-[20px] h-[20px] rounded-full bg-gv-accent items-center justify-center shrink-0",
				Children: []core.Node{
					icon(lucide.Check(), 12, "text-white"),
				},
			}
		}
		return core.View{
			Class: "w-[20px] h-[20px] rounded-full border-[1.5px] border-gv-line-strong shrink-0",
		}
	}
	diffCard := func(cx *core.Scope) core.Node {
		diff := m.DiffData.Get()
		if diff == nil {
			if isMobile {
				return nil
			}
			return core.View{
				Class: "flex-1 items-center justify-center gap-2",
				Children: []core.Node{
					icon(lucide.GitCompareArrows(), 28, "text-gv-fg3"),
					core.Text{Class: "text-[12.5px] text-gv-fg2", Content: "点击任意版本的「对比」查看差异"},
				},
			}
		}
		var sections []core.Node
		sections = append(sections,
			core.Text{Class: "text-[15px] font-bold text-gv-fg", Content: "差异对比"},
			core.Text{Class: "text-[11.5px] text-gv-fg2", Content: m.DiffLabel.Get()},
			core.Text{Class: "text-[12.5px] font-semibold text-gv-accent", Content: diff.Summary()},
		)
		for _, item := range diff.Added {
			sections = append(sections, diffRow("+", item.Title, item.URL, core.RGBA(0x1e9e5a, 0.12), core.RGB(0x1e9e5a)))
		}
		for _, item := range diff.Removed {
			sections = append(sections, diffRow("−", item.Title, item.URL, core.RGBA(0xd93025, 0.12), core.RGB(0xd93025)))
		}
		for _, item := range diff.Moved {
			sections = append(sections, diffRow("↻", item.Title, item.FromFolder+" → "+item.ToFolder, core.RGBA(0xf08a0a, 0.12), core.RGB(0xb86e00)))
		}
		if isMobile {
			return sectionBlock("差异对比", card(core.View{Class: "p-3.5 gap-2", Children: sections}))
		}
		return core.Scroll{Class: "flex-1", Children: []core.Node{core.View{Class: "gap-2", Children: sections}}}
	}

	mainList := func(cx *core.Scope) core.Node {
		padClass := "p-6 gap-5"
		if isMobile {
			padClass = "p-4 gap-4"
		}
		actions := core.View{
			Class: "flex-row flex-wrap items-center gap-2",
			Children: []core.Node{
				ui.Button{Text: "创建本地快照", Icon: lucide.Plus, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
					m.CreateLocalSnapshot("手动快照 "+time.Now().Format("01-02 15:04"), false)
				}},
				ui.Button{Text: "刷新远端", Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Busy: m.VersionsBusy.Get, OnPress: m.RefreshRemoteVersions},
			},
		}
		var header core.Node = actions
		if !isMobile {
			header = core.View{
				Class: "flex-row items-center justify-between gap-2",
				Children: []core.Node{
					core.View{
						Class: "flex-1 gap-0.5",
						Children: []core.Node{
							core.Text{Class: "text-[20px] font-bold text-gv-fg", Content: "版本历史"},
							core.Text{Class: "text-[12px] text-gv-fg2", Content: "兼容 GistBookmarkSync WebDAV versions/index.json，并自动保存本地安全快照"},
						},
					},
					actions,
				},
			}
		}

		blocks := []core.Node{
			header,
			core.Dynamic(func(cx *core.Scope) core.Node {
				versions := m.RemoteVersions.Get()
				editing := remoteEditing.Get()
				selMap := remoteSelected.Get()
				isWebDAV := m.Config.Get().SyncProvider == keptcore.ProviderWebDAV
				selFiles := make([]string, 0)
				for _, v := range versions {
					if selMap[v.File] {
						selFiles = append(selFiles, v.File)
					}
				}
				allSelected := len(versions) > 0 && len(selFiles) == len(versions)

				var rows []core.Node
				if !isWebDAV {
					rows = append(rows, core.Text{Class: "text-[12.5px] text-gv-fg2 p-4", Content: "当前为 GitHub Gist 模式，远端历史版本仅在 WebDAV 模式下可用。"})
				} else if len(versions) == 0 {
					rows = append(rows, core.Text{Class: "text-[12.5px] text-gv-fg2 p-4", Content: "暂无远端版本记录，推送一次后会自动创建版本快照。"})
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
						if editing {
							rows = append(rows, core.View{
								Role:  core.RoleButton,
								Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
								OnPress: func(core.PressEvent) {
									next := cloneSel(remoteSelected.Get())
									if next[entry.File] {
										delete(next, entry.File)
									} else {
										next[entry.File] = true
									}
									remoteSelected.Set(next)
								},
								Children: []core.Node{
									selCircle(selMap[entry.File]),
									categoryBadge(lucide.ArchiveRestore, 0x8860c5, 28),
									core.View{
										Class: "flex-1 gap-0.5 overflow-hidden",
										Children: []core.Node{
											core.Text{Class: "text-[13px] font-semibold text-gv-fg", Content: fmt.Sprintf("版本 #%d", entry.DisplaySeq())},
											core.Text{MaxLines: 1, Class: "text-[11.5px] text-gv-fg2", Content: sub},
										},
									},
								},
							})
							continue
						}
						rows = append(rows, core.View{
							Class: "flex-row items-center gap-3 px-4 py-3",
							Children: []core.Node{
								categoryBadge(lucide.ArchiveRestore, 0x8860c5, 28),
								core.View{
									Class: "flex-1 gap-0.5 overflow-hidden",
									Children: []core.Node{
										core.Text{Class: "text-[13px] font-semibold text-gv-fg", Content: fmt.Sprintf("版本 #%d", entry.DisplaySeq())},
										core.Text{MaxLines: 1, Class: "text-[11.5px] text-gv-fg2", Content: sub},
									},
								},
								ui.Button{Text: "对比", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.InspectRemoteVersion(entry) }},
								ui.Button{Text: "恢复", Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: func() { m.RestoreRemoteVersion(entry) }},
								ui.Button{Icon: lucide.Trash, Label: "删除", Variant: ui.ButtonGhost, Side: 26, IconSize: 13,
									Tint: func() core.Color { return themeColor(cx, "gv-danger") }, OnPress: func() { m.DeleteRemoteVersion(entry) }},
							},
						})
					}
				}
				headerKids := []core.Node{
					core.Text{Class: "text-[12px] font-semibold text-gv-fg2 pl-1", Content: fmt.Sprintf("WebDAV 远端版本（%d）", len(versions))},
				}
				if isWebDAV && len(versions) > 0 {
					if editing {
						allLabel := "全选"
						if allSelected {
							allLabel = "取消全选"
						}
						headerKids = append(headerKids, core.View{
							Class: "flex-row items-center gap-1.5",
							Children: []core.Node{
								ui.Button{
									Text: allLabel, Variant: ui.ButtonGhost, Size: ui.SizeSmall,
									OnPress: func() {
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
								},
								ui.Button{
									Text: fmt.Sprintf("删除已选 (%d)", len(selFiles)), Icon: lucide.Trash, Variant: ui.ButtonGhost, Size: ui.SizeSmall,
									Disabled: func() bool { return len(selFiles) == 0 || m.VersionsBusy.Get() },
									Tint:     func() core.Color { return themeColor(cx, "gv-danger") },
									OnPress: func() {
										m.DeleteRemoteVersions(selFiles, func() {
											remoteEditing.Set(false)
											remoteSelected.Set(map[string]bool{})
										})
									},
								},
								ui.Button{
									Text: "取消", Variant: ui.ButtonGhost, Size: ui.SizeSmall,
									OnPress: func() {
										remoteEditing.Set(false)
										remoteSelected.Set(map[string]bool{})
									},
								},
							},
						})
					} else {
						headerKids = append(headerKids, ui.Button{
							Text: "选择", Variant: ui.ButtonGhost, Size: ui.SizeSmall,
							OnPress: func() {
								snapEditing.Set(false)
								snapSelected.Set(map[string]bool{})
								remoteSelected.Set(map[string]bool{})
								remoteEditing.Set(true)
							},
						})
					}
				}
				return core.View{
					Class: "gap-1.5",
					Children: []core.Node{
						core.View{Class: "flex-row items-center justify-between gap-2", Children: headerKids},
						card(rows...),
					},
				}
			}),
			core.Dynamic(func(cx *core.Scope) core.Node {
				snaps := m.Metadata.Get().LocalSnapshots
				editing := snapEditing.Get()
				selMap := snapSelected.Get()
				selIDs := make([]string, 0)
				for _, s := range snaps {
					if selMap[s.ID] {
						selIDs = append(selIDs, s.ID)
					}
				}
				allSelected := len(snaps) > 0 && len(selIDs) == len(snaps)

				var rows []core.Node
				if len(snaps) == 0 {
					rows = append(rows, core.Text{Class: "text-[12.5px] text-gv-fg2 p-4", Content: "合并或恢复版本前，系统会自动生成本地回滚快照。"})
				} else {
					for _, s := range snaps {
						snap := s
						if editing {
							rows = append(rows, core.View{
								Role:  core.RoleButton,
								Class: "flex-row items-center gap-3 px-4 py-3 active:bg-gv-fill",
								OnPress: func(core.PressEvent) {
									next := cloneSel(snapSelected.Get())
									if next[snap.ID] {
										delete(next, snap.ID)
									} else {
										next[snap.ID] = true
									}
									snapSelected.Set(next)
								},
								Children: []core.Node{
									selCircle(selMap[snap.ID]),
									categoryBadge(lucide.HardDrive, 0x5c708a, 28),
									core.View{
										Class: "flex-1 gap-0.5 overflow-hidden",
										Children: []core.Node{
											core.Text{MaxLines: 1, Class: "text-[13px] font-semibold text-gv-fg", Content: snap.Label},
											core.Text{MaxLines: 1, Class: "text-[11.5px] text-gv-fg2", Content: fmt.Sprintf("%s · %d 条书签", snap.CreatedAt.Local().Format("2006-01-02 15:04"), snap.Count)},
										},
									},
								},
							})
							continue
						}
						rows = append(rows, core.View{
							Class: "flex-row items-center gap-3 px-4 py-3",
							Children: []core.Node{
								categoryBadge(lucide.HardDrive, 0x5c708a, 28),
								core.View{
									Class: "flex-1 gap-0.5 overflow-hidden",
									Children: []core.Node{
										core.Text{MaxLines: 1, Class: "text-[13px] font-semibold text-gv-fg", Content: snap.Label},
										core.Text{MaxLines: 1, Class: "text-[11.5px] text-gv-fg2", Content: fmt.Sprintf("%s · %d 条书签", snap.CreatedAt.Local().Format("2006-01-02 15:04"), snap.Count)},
									},
								},
								ui.Button{Text: "对比", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.ShowDiff("本地快照："+snap.Label, snap.Nodes) }},
								ui.Button{Text: "恢复", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() { m.RestoreLocalSnapshot(snap) }},
								ui.Button{Icon: lucide.Trash, Label: "删除", Variant: ui.ButtonGhost, Side: 26, IconSize: 13,
									Tint: func() core.Color { return themeColor(cx, "gv-danger") }, OnPress: func() { m.DeleteLocalSnapshot(snap.ID) }},
							},
						})
					}
				}
				headerKids := []core.Node{
					core.Text{Class: "text-[12px] font-semibold text-gv-fg2 pl-1", Content: fmt.Sprintf("本地安全快照（%d）", len(snaps))},
				}
				if len(snaps) > 0 {
					if editing {
						allLabel := "全选"
						if allSelected {
							allLabel = "取消全选"
						}
						headerKids = append(headerKids, core.View{
							Class: "flex-row items-center gap-1.5",
							Children: []core.Node{
								ui.Button{
									Text: allLabel, Variant: ui.ButtonGhost, Size: ui.SizeSmall,
									OnPress: func() {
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
								},
								ui.Button{
									Text: fmt.Sprintf("删除已选 (%d)", len(selIDs)), Icon: lucide.Trash, Variant: ui.ButtonGhost, Size: ui.SizeSmall,
									Disabled: func() bool { return len(selIDs) == 0 },
									Tint:     func() core.Color { return themeColor(cx, "gv-danger") },
									OnPress: func() {
										m.DeleteLocalSnapshots(selIDs, func() {
											snapEditing.Set(false)
											snapSelected.Set(map[string]bool{})
										})
									},
								},
								ui.Button{
									Text: "取消", Variant: ui.ButtonGhost, Size: ui.SizeSmall,
									OnPress: func() {
										snapEditing.Set(false)
										snapSelected.Set(map[string]bool{})
									},
								},
							},
						})
					} else {
						headerKids = append(headerKids, ui.Button{
							Text: "选择", Variant: ui.ButtonGhost, Size: ui.SizeSmall,
							OnPress: func() {
								remoteEditing.Set(false)
								remoteSelected.Set(map[string]bool{})
								snapSelected.Set(map[string]bool{})
								snapEditing.Set(true)
							},
						})
					}
				}
				return core.View{
					Class: "gap-1.5",
					Children: []core.Node{
						core.View{Class: "flex-row items-center justify-between gap-2", Children: headerKids},
						card(rows...),
					},
				}
			}),
		}
		if isMobile {
			blocks = append(blocks, core.Dynamic(diffCard))
		}
		return core.Scroll{
			Ref:   firstRef(scrollRef),
			Class: "flex-1 bg-gv-canvas",
			StyleFunc: func() core.Style {
				if isMobile {
					return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx) + 20}}
				}
				return core.Style{}
			},
			Children: []core.Node{core.View{Class: padClass, Children: blocks}},
		}
	}

	if isMobile {
		return mainList(cx)
	}
	return core.View{
		Class: "flex-1 flex-row bg-gv-canvas overflow-hidden",
		Children: []core.Node{
			mainList(cx),
			core.View{Class: "w-px bg-gv-line"},
			core.View{
				Class:    "bg-gv-list p-5 gap-3",
				Style:    core.Style{Width: core.Pt(330), FlexShrink: core.NoShrink},
				Children: []core.Node{core.Dynamic(diffCard)},
			},
		},
	}
}

func diffRow(prefix, title, sub string, bg, fg core.Color) core.Node {
	return core.View{
		Class: "flex-row items-start gap-2 px-2.5 py-2 rounded-[7px]",
		Style: core.Style{Background: bg},
		Children: []core.Node{
			core.Text{Style: core.Style{FontSize: 12, FontWeight: 700, Color: fg}, Content: prefix},
			core.View{
				Class: "flex-1 gap-0.5 overflow-hidden",
				Children: []core.Node{
					core.Text{MaxLines: 1, Class: "text-[12px] font-medium text-gv-fg", Content: title},
					core.Text{MaxLines: 1, Class: "text-[10.5px] text-gv-fg2", Content: sub},
				},
			},
		},
	}
}

func syncLogView(cx *core.Scope, m *AppModel, scrollRef ...*core.Ref) core.Node {
	isMobile := cx.Env().OS() == core.OSIOS
	statusChip := func(key, label string, dotColor core.Color) core.Node {
		active := func() bool { return m.LogStatusFilter.Get() == key }
		inner := []core.Node{}
		if key != "all" {
			inner = append(inner, core.View{
				StyleFunc: func() core.Style {
					c := dotColor
					if active() {
						c = core.RGB(0xffffff)
					}
					return core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: c}
				},
			})
		}
		inner = append(inner, core.Text{
			StyleFunc: func() core.Style {
				c := themeColor(cx, "gv-fg2")
				if active() {
					c = core.RGB(0xffffff)
				}
				return core.Style{FontSize: 12, FontWeight: 500, Color: c}
			},
			Content: label,
		})
		return core.View{
			Role:    core.RoleButton,
			OnPress: func(core.PressEvent) { m.LogStatusFilter.Set(key) },
			ClassFunc: func() string {
				if active() {
					return "flex-row items-center gap-1.5 h-[26px] px-3 rounded-full bg-gv-accent"
				}
				return "flex-row items-center gap-1.5 h-[26px] px-3 rounded-full bg-gv-fill hover:bg-gv-fill-strong"
			},
			Children: inner,
		}
	}
	providerChip := func(key, label string) core.Node {
		active := func() bool { return m.LogProviderFilter.Get() == key }
		return core.View{
			Role:    core.RoleButton,
			OnPress: func(core.PressEvent) { m.LogProviderFilter.Set(key) },
			ClassFunc: func() string {
				if active() {
					return "h-[26px] px-3 rounded-full bg-gv-fg items-center justify-center"
				}
				return "h-[26px] px-3 rounded-full bg-gv-fill border border-gv-line hover:bg-gv-fill-strong items-center justify-center"
			},
			Children: []core.Node{
				core.Text{
					StyleFunc: func() core.Style {
						c := themeColor(cx, "gv-fg2")
						if active() {
							c = themeColor(cx, "gv-canvas")
						}
						return core.Style{FontSize: 12, FontWeight: 500, Color: c}
					},
					Content: label,
				},
			},
		}
	}
	return core.Scroll{
		Ref:   firstRef(scrollRef),
		Class: "flex-1 bg-gv-canvas",
		StyleFunc: func() core.Style {
			if isMobile {
				return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx) + 20}}
			}
			return core.Style{}
		},
		Children: []core.Node{
			core.View{
				Class: func() string {
					if isMobile {
						return "w-full px-4 pt-4 gap-4"
					}
					return "w-full max-w-[660px] self-center px-7 pt-5 pb-10 gap-4"
				}(),
				Children: []core.Node{
					core.View{
						Class: "flex-row flex-wrap items-center justify-between gap-2",
						Children: []core.Node{
							core.View{
								Class: "flex-row items-center gap-2",
								Children: []core.Node{
									core.View{
										Class: "flex-row items-center gap-1",
										Children: []core.Node{
											statusChip("all", "全部", themeColor(cx, "gv-fg3")),
											statusChip("ok", "成功", themeColor(cx, "gv-success")),
											statusChip("error", "失败", themeColor(cx, "gv-danger")),
										},
									},
									core.View{Class: "w-px h-[18px] bg-gv-line"},
									core.View{
										Class: "flex-row items-center gap-1",
										Children: []core.Node{
											providerChip("all", "全部源"),
											providerChip("webdav", "WebDAV"),
											providerChip("gist", "Gist"),
										},
									},
								},
							},
							ui.Button{Text: "清空日志", Icon: lucide.Trash, Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: func() {
								if len(m.Metadata.Get().SyncLogs) == 0 {
									return
								}
								m.ConfirmDanger("清空同步日志", "确定清空全部同步历史记录？", "清空", func() {
									m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
										p.SyncLogs = []keptcore.SyncLogEntry{}
										return p
									})
								})
							}},
						},
					},
					core.Dynamic(func(cx *core.Scope) core.Node {
						sf := m.LogStatusFilter.Get()
						pf := m.LogProviderFilter.Get()
						var filtered []keptcore.SyncLogEntry
						for _, l := range m.VisibleSyncLogs() {
							if sf == "ok" && l.Status != "ok" {
								continue
							}
							if sf == "error" && l.Status == "ok" {
								continue
							}
							if pf == "webdav" && l.Provider != keptcore.ProviderWebDAV {
								continue
							}
							if pf == "gist" && l.Provider != keptcore.ProviderGist {
								continue
							}
							filtered = append(filtered, l)
						}
						var rows []core.Node
						if len(filtered) == 0 {
							rows = append(rows, core.View{
								Class: "items-center justify-center py-10 gap-2",
								Children: []core.Node{
									icon(lucide.FileText(), 24, "text-gv-fg3"),
									core.Text{Class: "text-[13px] text-gv-fg2", Content: "暂无匹配的同步记录"},
								},
							})
						} else {
							for _, l := range filtered {
								glyph := lucide.CircleCheck()
								color := themeColor(cx, "gv-success")
								if l.Status != "ok" {
									glyph = lucide.CircleX()
									color = themeColor(cx, "gv-danger")
								}
								rows = append(rows, core.View{
									Class: "flex-row items-center gap-3 px-4 py-3",
									Children: []core.Node{
										iconColor(glyph, 16, color),
										core.View{
											Class: "flex-1 gap-0.5 overflow-hidden",
											Children: []core.Node{
												core.Text{Class: "text-[13px] font-medium text-gv-fg", Content: l.Summary},
												core.Text{Class: "text-[11px] text-gv-fg2", Content: fmt.Sprintf("%s · %s · %s", l.Provider.DisplayName(), l.Mode, l.Time.Local().Format("2006-01-02 15:04:05"))},
											},
										},
									},
								})
							}
						}
						return card(rows...)
					}),
				},
			},
		},
	}
}

func settingsView(cx *core.Scope, m *AppModel, scrollRef ...*core.Ref) core.Node {
	isMobile := cx.Env().OS() == core.OSIOS
	dlPath := m.DownloadsConfigPath()
	_, dlExists := os.Stat(dlPath)

	importControls := []core.Node{
		ui.Button{Text: "导入配置 JSON…", Icon: lucide.FolderOpen, Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: func() {
			cx.PickFiles(core.PickFilesOptions{Title: "选择 bookmark-sync-config.json", Types: []string{".json"}}, func(files []core.File, err error) {
				if err != nil || len(files) == 0 {
					return
				}
				m.ImportConfigFromPath(files[0].Path)
			})
		}},
	}
	if dlExists == nil {
		importControls = append(importControls, ui.Button{Text: "从下载目录导入", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
			m.ImportConfigFromPath(dlPath)
		}})
	}

	var heading []core.Node
	if !isMobile {
		heading = append(heading, core.Text{Class: "text-[22px] font-bold text-gv-fg", Content: "设置"})
	}
	syncSub := "也可直接点击左下角状态条快速切换"
	if isMobile {
		syncSub = "切换默认同步服务（WebDAV / GitHub Gist）"
	}
	exportBtn := ui.Button{
		Text: "导出…", Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
		OnPress: func() {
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
		},
	}
	var configCardChild core.Node
	if isMobile {
		configCardChild = core.View{
			Class: "px-4 py-3 gap-2.5",
			Children: []core.Node{
				core.View{
					Class: "gap-0.5",
					Children: []core.Node{
						core.Text{Class: "text-[13.5px] font-medium text-gv-fg", Content: "导入 / 导出同步配置"},
						core.Text{Class: "text-[11.5px] text-gv-fg2", Content: "凭据仅保存在本机应用数据目录（权限 0600）"},
					},
				},
				core.View{
					Class:    "flex-row flex-wrap items-center gap-2",
					Children: append(importControls, exportBtn),
				},
			},
		}
	} else {
		configCardChild = settingsRow(
			"导入 / 导出同步配置",
			"凭据仅保存在本机应用数据目录（权限 0600）",
			core.View{
				Class:    "flex-row items-center gap-2",
				Children: append(importControls, exportBtn),
			},
		)
	}

	syncActionsStatus := core.Text{
		Class: "text-[11.5px] text-gv-fg2",
		ContentFunc: func() string {
			cfg := m.Config.Get()
			if cfg.SyncProvider == keptcore.ProviderWebDAV {
				if strings.TrimSpace(cfg.GitHubToken) != "" && strings.TrimSpace(cfg.GistID) != "" {
					return "备用 GitHub Gist 已配置"
				}
				return "当前仅配置 WebDAV"
			}
			if strings.TrimSpace(cfg.WebDAVURL) != "" {
				return "备用 WebDAV 已配置"
			}
			return "当前仅配置 GitHub Gist"
		},
	}
	syncActionsButtons := core.View{
		Class: "flex-row flex-wrap items-center gap-2",
		Children: []core.Node{
			ui.Button{Text: "测试连接", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
				m.PersistConfig()
				m.TestConnection()
			}},
			ui.Button{Text: "拉取", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
				m.PersistConfig()
				m.PullRemote(false, false)
			}},
			ui.Button{Text: "推送", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
				m.PersistConfig()
				m.PushRemote(false)
			}},
			ui.Button{Text: "保存配置", Variant: ui.ButtonPrimary, Size: ui.SizeSmall, OnPress: func() {
				m.PersistConfig()
				m.ToastSuccess("配置已保存", "")
			}},
		},
	}
	var syncActionsRow core.Node
	if isMobile {
		syncActionsRow = core.View{
			Class:    "px-4 py-3 gap-2.5",
			Children: []core.Node{syncActionsStatus, syncActionsButtons},
		}
	} else {
		syncActionsRow = core.View{
			Class:    "flex-row items-center justify-between px-4 py-3",
			Children: []core.Node{syncActionsStatus, syncActionsButtons},
		}
	}

	return core.Scroll{
		Ref:   firstRef(scrollRef),
		Class: "flex-1 bg-gv-canvas",
		StyleFunc: func() core.Style {
			if isMobile {
				return core.Style{Padding: core.Edges{Bottom: ui.TabBarInset(cx) + 20}}
			}
			return core.Style{}
		},
		Children: []core.Node{
			core.View{
				Class: func() string {
					if isMobile {
						return "w-full px-4 pt-4 gap-5"
					}
					return "w-full max-w-[660px] self-center px-7 pt-6 pb-10 gap-6"
				}(),
				Children: append(heading,
					sectionBlock("外观、图标与快捷键", card(
						settingsRow("界面主题", "即时应用浅色、深色或跟随系统", ui.Select[string]{
							Style: core.Style{Width: core.Pt(150)},
							Options: []ui.Option[string]{
								{Value: "system", Label: "跟随系统"},
								{Value: "light", Label: "浅色"},
								{Value: "dark", Label: "深色"},
							},
							Value: func() string { return m.Metadata.Get().Appearance },
							OnChange: func(v string) {
								m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
									p.Appearance = v
									return p
								})
								m.ApplyAppearance(cx)
							},
						}),
						settingsRow("显示网站图标（Favicon）", "后台抓取并缓存站点图标，内网失败自动回退为首字母徽章", ui.Switch{
							Checked:  func() bool { return m.Metadata.Get().ShowFavicons },
							OnChange: m.SetShowFavicons,
						}),
						settingsRow("本地安全快照上限", "超过上限自动删除最旧的本地快照（默认 8 条）",
							countStepper(cx, func() int { return m.Metadata.Get().LocalSnapshotLimit() }, 1, 50, m.SetMaxLocalSnapshots),
						),
						settingsRow("远端版本历史上限", "WebDAV 超过上限自动删除远端旧版本文件（默认 10 条）",
							countStepper(cx, func() int { return m.Metadata.Get().RemoteVersionLimit() }, 1, 50, m.SetMaxRemoteVersions),
						),
						settingsRow("清除图标缓存", "重新拉取所有站点的最新 favicon", ui.Button{
							Text: "清除缓存", Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
							OnPress: func() {
								if m.Favicons != nil {
									m.Favicons.ClearCache()
									m.FaviconTick.Set(m.FaviconTick.Get() + 1)
								}
								m.ToastInfo("已清除网站图标缓存", "")
							},
						}),
						core.Show{
							When: func() bool { return cx.Env().OS() != core.OSIOS },
							Then: func(*core.Scope) core.Node {
								return settingsRow("全局快速收藏热键", "在任意应用中按 ⌘⇧B 读取剪贴板并预览收藏", ui.Switch{
									Checked: func() bool { return m.Metadata.Get().GlobalHotkeyEnabled },
									OnChange: func(on bool) {
										m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
											p.GlobalHotkeyEnabled = on
											return p
										})
										m.RegisterGlobalShortcut()
									},
								})
							},
						},
						core.Show{
							When: func() bool { return cx.Env().OS() != core.OSIOS },
							Then: func(*core.Scope) core.Node {
								return settingsRow(
									"应用图标显示位置",
									"二选一：仅程序坞（Dock）或仅顶部菜单栏图标（低打扰剪贴板收件）",
									ui.Select[string]{
										Style: core.Style{Width: core.Pt(196)},
										Options: []ui.Option[string]{
											{Value: "dock", Label: "仅程序坞图标 (Dock)"},
											{Value: "tray", Label: "仅菜单栏图标 (状态栏)"},
										},
										Value: m.EffectiveDockMode,
										OnChange: func(mode string) {
											m.SetDockMode(mode)
										},
									},
								)
							},
						},
					)),
					sectionBlock("配置文件（兼容 bookmark-sync-config.json）", card(
						configCardChild,
					)),
					sectionBlock("同步服务（GistBookmarkSync 协议）", card(
						settingsRow(
							"主同步方式",
							syncSub,
							ui.Select[keptcore.SyncProvider]{
								Style: core.Style{Width: core.Pt(156)},
								Options: []ui.Option[keptcore.SyncProvider]{
									{Value: keptcore.ProviderWebDAV, Label: "WebDAV"},
									{Value: keptcore.ProviderGist, Label: "GitHub Gist"},
								},
								Value:    func() keptcore.SyncProvider { return m.Config.Get().SyncProvider },
								OnChange: m.SwitchProvider,
							},
						),
						core.Dynamic(func(*core.Scope) core.Node {
							if m.Config.Get().SyncProvider == keptcore.ProviderGist {
								return core.View{
									Class: "px-4 py-3 gap-2.5",
									Children: []core.Node{
										ui.Input{Placeholder: "GitHub Token（需 gist 权限）", Masked: true, Value: func() string { return m.Config.Get().GitHubToken }, OnChange: func(v string) {
											cfg := m.Config.Get(); cfg.GitHubToken = v; m.Config.Set(cfg)
										}},
										core.View{
											Class: "flex-row gap-2",
											Children: []core.Node{
												core.View{Class: "flex-1", Children: []core.Node{ui.Input{Placeholder: "Gist ID", Value: func() string { return m.Config.Get().GistID }, OnChange: func(v string) {
													cfg := m.Config.Get(); cfg.GistID = v; m.Config.Set(cfg)
												}}}},
												core.View{Class: "flex-1", Children: []core.Node{ui.Input{Placeholder: "文件名（如 bookmarks）", Value: func() string { return m.Config.Get().GistFileName }, OnChange: func(v string) {
													cfg := m.Config.Get(); cfg.GistFileName = v; m.Config.Set(cfg)
												}}}},
											},
										},
									},
								}
							}
							return core.View{
								Class: "px-4 py-3 gap-2.5",
								Children: []core.Node{
									core.View{
										Class: "flex-row gap-2",
										Children: []core.Node{
											ui.Select[string]{
												Style: core.Style{Width: core.Pt(104)},
												Options: []ui.Option[string]{
													{Value: "https", Label: "https://"},
													{Value: "http", Label: "http://"},
												},
												Value: func() string { return m.Config.Get().WebDAVProtocol },
												OnChange: func(v string) {
													cfg := m.Config.Get(); cfg.WebDAVProtocol = v; m.Config.Set(cfg)
												},
											},
											core.View{Class: "flex-1", Children: []core.Node{
												ui.Input{Placeholder: "pan.example.com", NoAutoCorrect: true, Value: func() string { return m.Config.Get().WebDAVURL }, OnChange: func(v string) {
													cfg := m.Config.Get(); cfg.WebDAVURL = v; m.Config.Set(cfg)
												}},
											}},
										},
									},
									core.View{
										Class: "flex-row gap-2",
										Children: []core.Node{
											core.View{Class: "flex-1", Children: []core.Node{ui.Input{Placeholder: "用户名", Value: func() string { return m.Config.Get().WebDAVUsername }, OnChange: func(v string) {
												cfg := m.Config.Get(); cfg.WebDAVUsername = v; m.Config.Set(cfg)
											}}}},
											core.View{Class: "flex-1", Children: []core.Node{ui.Input{Placeholder: "密码", Masked: true, Value: func() string { return m.Config.Get().WebDAVPassword }, OnChange: func(v string) {
												cfg := m.Config.Get(); cfg.WebDAVPassword = v; m.Config.Set(cfg)
											}}}},
										},
									},
									core.Text{Class: "text-[11px] text-gv-fg3", Content: "路径：gist-bookmark-sync/bookmarks.json · 版本索引：versions/index.json"},
								},
							}
						}),
						settingsRow("定时拉取间隔", "后台定期从远端合并最新书签", ui.Select[int]{
							Style: core.Style{Width: core.Pt(132)},
							Options: []ui.Option[int]{
								{Value: 0, Label: "仅手动"},
								{Value: 5, Label: "每 5 分钟"},
								{Value: 15, Label: "每 15 分钟"},
								{Value: 30, Label: "每 30 分钟"},
								{Value: 60, Label: "每 1 小时"},
							},
							Value: func() int { return m.Config.Get().SyncIntervalMinutes },
							OnChange: func(mins int) {
								cfg := m.Config.Get()
								cfg.SyncIntervalMinutes = mins
								m.Config.Set(cfg)
								m.PersistConfig()
							},
						}),
						settingsRow("修改后自动推送", "增删改书签后防抖 2.5 秒自动上传", ui.Switch{
							Checked: func() bool { return m.Metadata.Get().AutoSyncOnChange },
							OnChange: func(on bool) {
								m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
									p.AutoSyncOnChange = on
									return p
								})
							},
						}),
						settingsRow("随行同步（镜像备份到备用源）", "主源推送成功后，若备用源已配置则自动同步备份", ui.Switch{
							Checked: func() bool { return m.Config.Get().AdvancedConcurrentSync },
							OnChange: func(on bool) {
								cfg := m.Config.Get()
								cfg.AdvancedConcurrentSync = on
								m.Config.Set(cfg)
								m.PersistConfig()
							},
						}),
						syncActionsRow,
					)),
					sectionBlock("剪贴板智能监听", card(
						settingsRow("自动监听剪贴板链接", "轻量检查 changeCount，仅读取新复制的 URL", ui.Switch{
							Checked:  func() bool { return m.Metadata.Get().ClipboardMonitorEnabled },
							OnChange: m.SetClipboardMonitor,
						}),
						settingsRow("自动忽略已收藏链接", "避免重复提示已在书签库中的地址", ui.Switch{
							Checked: func() bool { return m.Metadata.Get().IgnoreExistingClipboardURLs },
							OnChange: func(on bool) {
								m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
									p.IgnoreExistingClipboardURLs = on
									return p
								})
							},
						}),
						settingsRow("自动抓取网页标题", "捕获剪贴板链接后后台解析 <title>", ui.Switch{
							Checked: func() bool { return m.Metadata.Get().AutoFetchTitle },
							OnChange: func(on bool) {
								m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
									p.AutoFetchTitle = on
									return p
								})
							},
						}),
					)),
					sectionBlock(func() string {
						if isMobile {
							return "关于"
						}
						return "关于与更新"
					}(), card(
						settingsRow("Kept 版本", fmt.Sprintf("%s · GitHub: JohnBebee01/kept", appVersionLabel()), core.View{
							Class: "flex-row items-center gap-2",
							Children: func() []core.Node {
								items := []core.Node{
									ui.Button{Text: "Releases", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() {
										cx.OpenURL("https://github.com/JohnBebee01/kept/releases", nil)
									}},
								}
								if !isMobile {
									items = append(items, ui.Button{Text: "检查更新…", Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: func() {
										updater.Check(cx)
									}})
								}
								return items
							}(),
						}),
					)),
				),
			},
		},
	}
}
