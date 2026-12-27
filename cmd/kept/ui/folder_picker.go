package ui

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

func leafFolderName(path string) string {
	parts := keptcore.SplitFolderPath(path)
	if len(parts) == 0 {
		return "根目录"
	}
	return parts[len(parts)-1]
}

func parentFolderPath(path string) string {
	parts := keptcore.SplitFolderPath(path)
	if len(parts) <= 1 {
		return ""
	}
	return strings.Join(parts[:len(parts)-1], " / ")
}

// folderPickerWidget renders a compact trigger + quick suggested chips + an inline searchable folder tree panel.
// Reactive design rules to guarantee ZERO shrink/flicker:
// - Never read `selected.Get()` inside `core.Dynamic` (only inside `ClassFunc`, `StyleFunc`, `ContentFunc`, `core.Show.When`).
// - Picking a folder updates selection in place and keeps the panel open so the enclosing Dialog never collapses or jumps.
func folderPickerWidget(
	cx *core.Scope,
	m *AppModel,
	selected *core.Signal[string],
	panelHeight core.Points,
	defaultExpanded ...bool,
) core.Node {
	startOpen := false
	if len(defaultExpanded) > 0 {
		startOpen = defaultExpanded[0]
	}
	expanded := core.NewSignal(cx, startOpen)
	query := core.NewSignal(cx, "")
	treeOpen := core.NewSignalFunc(cx, map[string]bool{}, neverEqual[map[string]bool])

	ensureDefaultOpen := func() {
		if len(treeOpen.Get()) > 0 {
			return
		}
		next := map[string]bool{}
		for _, f := range m.Folders.Get() {
			next[f.Path] = true
		}
		treeOpen.Set(next)
	}
	if startOpen {
		ensureDefaultOpen()
	}

	pick := func(path string) {
		if selected.Get() == path {
			return
		}
		selected.Set(path)
	}

	return core.View{
		Class: "gap-2",
		Children: []core.Node{
			// Main selected folder trigger bar
			core.View{
				Role:  core.RoleButton,
				Label: "选择文件夹",
				ClassFunc: func() string {
					if expanded.Get() {
						return "flex-row items-center gap-2 h-[34px] px-2.5 rounded-[8px] bg-gv-card border border-gv-accent"
					}
					return "flex-row items-center gap-2 h-[34px] px-2.5 rounded-[8px] bg-gv-fill hover:bg-gv-fill-strong border border-gv-line"
				},
				OnPress: func(core.PressEvent) {
					ensureDefaultOpen()
					expanded.Set(!expanded.Get())
				},
				Children: []core.Node{
					iconColor(lucide.Folder(), 14, themeColor(cx, "gv-accent")),
					core.Text{
						MaxLines: 1,
						Class:    "text-[12.5px] font-semibold text-gv-fg",
						ContentFunc: func() string {
							return leafFolderName(selected.Get())
						},
					},
					core.Text{
						MaxLines: 1,
						Class:    "flex-1 text-[11px] text-gv-fg3",
						ContentFunc: func() string {
							return parentFolderPath(selected.Get())
						},
					},
					core.Dynamic(func(*core.Scope) core.Node {
						if expanded.Get() {
							return icon(lucide.ChevronUp(), 13, "text-gv-fg2")
						}
						return icon(lucide.ChevronDown(), 13, "text-gv-fg2")
					}),
				},
			},
			// Inline searchable tree panel with fixed height (zero layout jump or dialog shrink!)
			core.Show{
				When: expanded.Get,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Class: "rounded-[9px] bg-gv-card border border-gv-line overflow-hidden",
						Children: []core.Node{
							// Search input inside panel
							core.View{
								Class: "flex-row items-center gap-1.5 px-2.5 h-[32px] border-b border-gv-line-soft",
								Children: []core.Node{
									icon(lucide.Search(), 12, "text-gv-fg3"),
									base.Input{
										Placeholder:   "搜索文件夹（如 Mac、AI、Java）",
										NoAutoCorrect: true,
										Value:         query.Get,
										OnChange:      query.Set,
										Class:         "flex-1 h-full text-[12px] text-gv-fg",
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
										When: func() bool { return query.Get() != "" },
										Then: func(*core.Scope) core.Node {
											return ui.Button{
												Icon: lucide.X, Label: "清除", Variant: ui.ButtonGhost, Side: 18, IconSize: 11,
												OnPress: func() { query.Set("") },
											}
										},
									},
								},
							},
							// Scrollable tree with fixed Height — Dynamic tracks query/folders/treeOpen, NEVER selected!
							core.Scroll{
								Style: core.Style{Height: core.Pt(panelHeight)},
								Children: []core.Node{
									core.Dynamic(func(cx *core.Scope) core.Node {
										q := strings.ToLower(strings.TrimSpace(query.Get()))
										var rows []core.Node

										if q != "" {
											exactExists := false
											for _, p := range m.FolderPaths.Get() {
												path := p
												if strings.EqualFold(leafFolderName(path), q) || strings.EqualFold(path, q) {
													exactExists = true
												}
												if strings.Contains(strings.ToLower(path), q) {
													rows = append(rows, pickerRowBase(
														cx,
														leafFolderName(path),
														parentFolderPath(path),
														-1,
														func() bool { return selected.Get() == path },
														false, false, nil,
														func() { pick(path) },
													))
												}
											}
											if !exactExists {
												newName := strings.TrimSpace(query.Get())
												parent := "书签栏"
												if def := keptcore.DefaultFolderPath(m.Nodes.Get()); def != "" {
													parent = strings.Split(def, " / ")[0]
												}
												newPath := parent + " / " + newName
												rows = append(rows, core.View{
													Role:  core.RoleButton,
													Class: "flex-row items-center gap-2 px-3 h-[30px] rounded-[6px] hover:bg-gv-fill",
													OnPress: func(core.PressEvent) {
														next := keptcore.CloneNodes(m.Nodes.Get())
														keptcore.EnsureFolder(&next, newPath)
														m.Nodes.Set(next)
														m.PersistNodes()
														m.RebuildIndex()
														query.Set("")
														pick(newPath)
														m.ToastSuccess("已新建并选中", newPath)
													},
													Children: []core.Node{
														iconColor(lucide.Plus(), 12, themeColor(cx, "gv-accent")),
														core.Text{
															Class:   "text-[12px] font-medium text-gv-accent",
															Content: fmt.Sprintf("新建文件夹「%s」", newName),
														},
													},
												})
											}
										} else {
											rows = append(rows, pickerRowBase(
												cx,
												"根目录", "", 0,
												func() bool { return selected.Get() == "" },
												false, false, nil,
												func() { pick("") },
											))
											for _, f := range m.Folders.Get() {
												rows = append(rows, pickerTreeRows(cx, f, selected, treeOpen, pick)...)
											}
										}

										return core.View{Class: "p-1 gap-px", Children: rows}
									}),
								},
							},
						},
					}
				},
			},
		},
	}
}

func pickerTreeRows(
	cx *core.Scope,
	f keptcore.FolderSummary,
	selected *core.Signal[string],
	treeOpen *core.Signal[map[string]bool],
	onPick func(string),
) []core.Node {
	hasChildren := len(f.Children) > 0
	isOpen := treeOpen.Get()[f.Path]
	folder := f
	row := pickerRowBase(
		cx,
		folder.Name,
		"",
		folder.TotalCount,
		func() bool { return selected.Get() == folder.Path },
		hasChildren,
		isOpen,
		func() {
			next := map[string]bool{}
			for k, v := range treeOpen.Get() {
				next[k] = v
			}
			next[folder.Path] = !isOpen
			treeOpen.Set(next)
		},
		func() { onPick(folder.Path) },
		folder.Depth,
	)
	out := []core.Node{row}
	if hasChildren && isOpen {
		for _, child := range folder.Children {
			out = append(out, pickerTreeRows(cx, child, selected, treeOpen, onPick)...)
		}
	}
	return out
}

func pickerRowBase(
	cx *core.Scope,
	title, sub string,
	count int,
	isSelected func() bool,
	hasChildren, isOpen bool,
	onToggle func(),
	onSelect func(),
	depthOpt ...int,
) core.Node {
	depth := 0
	if len(depthOpt) > 0 {
		depth = depthOpt[0]
	}
	lead := []core.Node{}
	if hasChildren {
		glyph := lucide.ChevronRight()
		if isOpen {
			glyph = lucide.ChevronDown()
		}
		lead = append(lead, core.View{
			Style: core.Style{Width: core.Pt(14), AlignItems: core.AlignCenter},
			OnPress: func(core.PressEvent) {
				if onToggle != nil {
					onToggle()
				}
			},
			Children: []core.Node{icon(glyph, 11, "text-gv-fg3")},
		})
	} else {
		lead = append(lead, core.View{Style: core.Style{Width: core.Pt(14)}})
	}
	lead = append(lead, iconColor(lucide.Folder(), 13, themeColor(cx, "gv-accent")))
	lead = append(lead, core.Text{
		MaxLines: 1,
		Class:    "text-[12.5px] font-medium text-gv-fg",
		Content:  title,
	})
	if sub != "" {
		lead = append(lead, core.Text{
			MaxLines: 1,
			Class:    "flex-1 text-[11px] text-gv-fg3",
			Content:  sub,
		})
	} else {
		lead = append(lead, core.View{Class: "flex-1"})
	}
	if count >= 0 {
		lead = append(lead, core.Text{
			Class:   "text-[11px] text-gv-fg3 tabular-nums",
			Content: fmt.Sprintf("%d", count),
		})
	}
	// Reserve constant 14pt slot for the checkmark so row width never shifts on select!
	lead = append(lead, core.View{
		Style: core.Style{Width: core.Pt(14), AlignItems: core.AlignCenter},
		Children: []core.Node{
			core.Show{
				When: isSelected,
				Then: func(*core.Scope) core.Node {
					return iconColor(lucide.Check(), 13, themeColor(cx, "gv-accent"))
				},
			},
		},
	})

	return core.View{
		Role:    core.RoleButton,
		OnPress: func(core.PressEvent) { onSelect() },
		Style:   core.Style{Padding: core.Edges{Left: core.Points(6 + depth*14), Right: 8}},
		ClassFunc: func() string {
			if isSelected() {
				return "flex-row items-center gap-1.5 h-[28px] rounded-[6px] bg-gv-accent-soft"
			}
			return "flex-row items-center gap-1.5 h-[28px] rounded-[6px] hover:bg-gv-fill"
		},
		Children: lead,
	}
}
