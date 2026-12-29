package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
	"kept/internal/keptcore"
)

type FilterKind string

const (
	FilterAll        FilterKind = "all"
	FilterInbox      FilterKind = "inbox"
	FilterRecent     FilterKind = "recent"
	FilterDuplicates FilterKind = "duplicates"
	FilterFolder     FilterKind = "folder"
)

type MainRoute string

const (
	RouteBookmarks MainRoute = "bookmarks"
	RouteVersions  MainRoute = "versions"
	RouteLogs      MainRoute = "logs"
	RouteSettings  MainRoute = "settings"
)

type SortMode string

const (
	SortNameAsc  SortMode = "name_asc"
	SortNameDesc SortMode = "name_desc"
	SortRecent   SortMode = "recent"
	SortHost     SortMode = "host"
)

type SyncStatus string

const (
	SyncIdle    SyncStatus = "idle"
	SyncBusy    SyncStatus = "busy"
	SyncError   SyncStatus = "error"
)

type SidebarFilter struct {
	Kind       FilterKind
	FolderPath string
}

type PreviewTarget struct {
	URL   string
	Title string
}

type ConfirmDialogState struct {
	Title        string
	Message      string
	Detail       string
	ConfirmLabel string
	OnConfirm    func()
}

type FolderModalState struct {
	Open       bool
	RenamePath string // empty for create
	ParentPath string
	Draft      string
}

type AppModel struct {
	Scope  *core.Scope
	Store  *keptcore.Store
	WebDAV *keptcore.WebDAVClient
	Gist   *keptcore.GistClient

	// Persisted state
	Config   *core.Signal[keptcore.SyncConfig]
	Metadata *core.Signal[keptcore.LocalMetadata]
	Nodes    *core.Signal[[]keptcore.SyncNode]

	// Derived caches
	AllBookmarks *core.Signal[[]keptcore.BookmarkItem]
	Folders      *core.Signal[[]keptcore.FolderSummary]
	FolderPaths  *core.Signal[[]string]
	DuplicateMap *core.Signal[map[string]bool]

	// Navigation & selection
	Route      *core.Signal[MainRoute]
	Filter     *core.Signal[SidebarFilter]
	HostFilter *core.Signal[string] // all / domain / ip
	Search     *core.Signal[string]
	Sort       *core.Signal[SortMode]
	SelectedID *core.Signal[string]
	EditMode   *core.Signal[bool]
	Creating   *core.Signal[bool]
	CanBack    *core.Signal[bool]
	CanForward *core.Signal[bool]
	history    []SidebarFilter
	historyIdx int

	// Pane widths
	SidebarW *core.Signal[float32]
	ListW    *core.Signal[float32]

	// Editor draft signals (unused legacy fields removed — unified with Quick* modal signals)
	EditingID *core.Signal[string] // empty = create, non-empty = edit existing bookmark

	// Unified bookmark dialog (create / quick capture / edit)
	QuickOpen   *core.Signal[bool]
	QuickURL    *core.Signal[string]
	QuickTitle  *core.Signal[string]
	QuickFolder *core.Signal[string]
	QuickNote   *core.Signal[string]
	QuickBusy   *core.Signal[bool]

	// Built-in WebKit preview state
	PreviewModal *core.Signal[*PreviewTarget]
	InlineNavURL *core.Signal[string]
	InlineTitle  *core.Signal[string]
	InlineLoad   *core.Signal[bool]
	InlineBack   *core.Signal[bool]
	InlineFwd    *core.Signal[bool]
	ModalNavURL  *core.Signal[string]
	ModalTitle   *core.Signal[string]
	ModalLoad    *core.Signal[bool]
	ModalBack    *core.Signal[bool]
	ModalFwd     *core.Signal[bool]

	// Clipboard banner & monitoring
	BannerEntry      *core.Signal[*keptcore.ClipboardEntry]
	lastClipCount    int64
	clipAlertOpen    bool
	syncPending      bool
	clipStop         chan struct{}
	autoPushTimer    *time.Timer
	pullTimerStop    chan struct{}

	// Folder dialog
	FolderModal *core.Signal[FolderModalState]

	// Move bookmark dialog (replaces giant flat submenu)
	MoveTarget *core.Signal[*keptcore.BookmarkItem]
	MoveFolder *core.Signal[string]

	// Unified styled confirmation dialog (replaces mismatched OS ShowAlert)
	ConfirmState *core.Signal[*ConfirmDialogState]

	// Sync & Versions
	SyncState         *core.Signal[SyncStatus]
	SyncLabel         *core.Signal[string]
	TestOpStatus      *core.Signal[string] // "" | "busy" | "ok" | "error"
	PullOpStatus      *core.Signal[string] // "" | "busy" | "ok" | "error"
	PushOpStatus      *core.Signal[string] // "" | "busy" | "ok" | "error"
	VersionsOpStatus  *core.Signal[string] // "" | "busy" | "ok" | "error"
	SyncBadgeStatus   *core.Signal[string] // "" | "busy" | "ok" | "error" (auto-resets)
	LogStatusFilter   *core.Signal[string] // all / ok / error
	LogProviderFilter *core.Signal[string] // all / webdav / gist
	RemoteVersions  *core.Signal[[]keptcore.WebDavVersionEntry]
	VersionsBusy    *core.Signal[bool]
	DiffLabel       *core.Signal[string]
	DiffData        *core.Signal[*keptcore.BookmarkDiff]
	ExpandedFolders *core.Signal[map[string]bool]

	// Link checker state
	LinkCheckMode      *core.Signal[string] // domain / url
	LinkCheckBusy      *core.Signal[bool]
	LinkCheckDone      *core.Signal[int]
	LinkCheckTotal     *core.Signal[int]
	LinkCheckSkipLAN   *core.Signal[bool] // skips ALL IP literals (public + private + IPv6 + localhost)
	LinkCheckFilter    *core.Signal[string] // broken / warn / ok / skipped
	LinkCheckResults   *core.Signal[[]keptcore.LinkCheckResult]
	DomainCheckResults *core.Signal[[]keptcore.DomainCheckResult]
	linkCheckCancel    context.CancelFunc

	// Favicons (per-host signals so already-loaded icons never remount or flicker)
	Favicons     *FaviconStore
	FaviconTick  *core.Signal[int] // bumped only when global ShowFavicons / ClearCache changes
	favHostSigs  map[string]*core.Signal[int]

	// Toast & refs
	Toaster       *ui.Toaster
	SearchRef     core.Ref
	InlineWebRef  core.Ref
	ModalWebRef   core.Ref
	WindowScope   *core.Scope
	HotKeyScope   *core.Scope
	HotKeyHandle  *core.Signal[*core.HotKey]
	OnOpenWindow       func()
	OnToggleTray       func(bool)
	OnApplyDockMode    func(string)
	OnTrayStateChanged func()
}

func neverEqual[T any](_, _ T) bool { return false }

func NewAppModel(app *core.Scope, dataDir string) *AppModel {
	store := keptcore.NewStore(dataDir)
	cfg, _ := store.LoadConfig()
	meta, _ := store.LoadMetadata()
	if limit := meta.LocalSnapshotLimit(); len(meta.LocalSnapshots) > limit {
		meta.LocalSnapshots = meta.LocalSnapshots[:limit]
		_ = store.SaveMetadata(meta)
	}
	nodes, _ := store.LoadBookmarks()

	m := &AppModel{
		Scope:  app,
		Store:  store,
		WebDAV: keptcore.NewWebDAVClient(),
		Gist:   keptcore.NewGistClient(),

		Config:   core.NewSignalFunc(app, cfg, neverEqual[keptcore.SyncConfig]),
		Metadata: core.NewSignalFunc(app, meta, neverEqual[keptcore.LocalMetadata]),
		Nodes:    core.NewSignalFunc(app, nodes, neverEqual[[]keptcore.SyncNode]),

		AllBookmarks: core.NewSignalFunc(app, []keptcore.BookmarkItem{}, neverEqual[[]keptcore.BookmarkItem]),
		Folders:      core.NewSignalFunc(app, []keptcore.FolderSummary{}, neverEqual[[]keptcore.FolderSummary]),
		FolderPaths:  core.NewSignalFunc(app, []string{}, neverEqual[[]string]),
		DuplicateMap: core.NewSignalFunc(app, map[string]bool{}, neverEqual[map[string]bool]),

		Route:      core.NewSignal(app, RouteBookmarks),
		Filter:     core.NewSignal(app, SidebarFilter{Kind: FilterAll}),
		HostFilter: core.NewSignal(app, "all"),
		Search:     core.NewSignal(app, ""),
		Sort:       core.NewSignal(app, SortNameAsc),
		SelectedID: core.NewSignal(app, ""),
		EditMode:   core.NewSignal(app, false),
		Creating:   core.NewSignal(app, false),
		CanBack:    core.NewSignal(app, false),
		CanForward: core.NewSignal(app, false),
		history:    []SidebarFilter{{Kind: FilterAll}},
		historyIdx: 0,

		SidebarW: core.NewSignal(app, meta.SidebarWidth),
		ListW:    core.NewSignal(app, meta.ListWidth),

		EditingID:   core.NewSignal(app, ""),
		QuickOpen:   core.NewSignal(app, false),
		QuickURL:    core.NewSignal(app, ""),
		QuickTitle:  core.NewSignal(app, ""),
		QuickFolder: core.NewSignal(app, ""),
		QuickNote:   core.NewSignal(app, ""),
		QuickBusy:   core.NewSignal(app, false),

		PreviewModal: core.NewSignal[*PreviewTarget](app, nil),
		InlineNavURL: core.NewSignal(app, ""),
		InlineTitle:  core.NewSignal(app, ""),
		InlineLoad:   core.NewSignal(app, false),
		InlineBack:   core.NewSignal(app, false),
		InlineFwd:    core.NewSignal(app, false),
		ModalNavURL:  core.NewSignal(app, ""),
		ModalTitle:   core.NewSignal(app, ""),
		ModalLoad:    core.NewSignal(app, false),
		ModalBack:    core.NewSignal(app, false),
		ModalFwd:     core.NewSignal(app, false),

		BannerEntry: core.NewSignal[*keptcore.ClipboardEntry](app, nil),
		FolderModal: core.NewSignal(app, FolderModalState{}),
		MoveTarget:   core.NewSignal[*keptcore.BookmarkItem](app, nil),
		MoveFolder:   core.NewSignal(app, ""),
		ConfirmState: core.NewSignal[*ConfirmDialogState](app, nil),

		SyncState:         core.NewSignal(app, SyncIdle),
		SyncLabel:         core.NewSignal(app, ""),
		TestOpStatus:      core.NewSignal(app, ""),
		PullOpStatus:      core.NewSignal(app, ""),
		PushOpStatus:      core.NewSignal(app, ""),
		VersionsOpStatus:  core.NewSignal(app, ""),
		SyncBadgeStatus:   core.NewSignal(app, ""),
		LogStatusFilter:   core.NewSignal(app, "all"),
		LogProviderFilter: core.NewSignal(app, "all"),
		RemoteVersions:  core.NewSignalFunc(app, []keptcore.WebDavVersionEntry{}, neverEqual[[]keptcore.WebDavVersionEntry]),
		VersionsBusy:    core.NewSignal(app, false),
		DiffLabel:       core.NewSignal(app, ""),
		DiffData:        core.NewSignal[*keptcore.BookmarkDiff](app, nil),
		ExpandedFolders: core.NewSignalFunc(app, map[string]bool{}, neverEqual[map[string]bool]),

		LinkCheckMode:      core.NewSignal(app, "domain"),
		LinkCheckBusy:      core.NewSignal(app, false),
		LinkCheckDone:      core.NewSignal(app, 0),
		LinkCheckTotal:     core.NewSignal(app, 0),
		LinkCheckSkipLAN:   core.NewSignal(app, true),
		LinkCheckFilter:    core.NewSignal(app, "broken"),
		LinkCheckResults:   core.NewSignalFunc(app, []keptcore.LinkCheckResult{}, neverEqual[[]keptcore.LinkCheckResult]),
		DomainCheckResults: core.NewSignalFunc(app, []keptcore.DomainCheckResult{}, neverEqual[[]keptcore.DomainCheckResult]),

		FaviconTick:  core.NewSignal(app, 0),
		favHostSigs:  map[string]*core.Signal[int]{},
		Toaster:      ui.NewToaster(app),
		HotKeyHandle: core.NewSignal[*core.HotKey](app, nil),
	}

	m.Favicons = NewFaviconStore(filepath.Join(dataDir, "favicons"), func(hostKey string) {
		app.Post(func() {
			if sig, ok := m.favHostSigs[hostKey]; ok {
				sig.Set(sig.Get() + 1)
			}
		})
	})
	m.Favicons.SetEnabled(meta.ShowFavicons)

	m.RebuildIndex()
	m.lastClipCount = -1
	m.startClipboardWatcher()
	m.restartScheduledPull()
	app.Cleanup(func() {
		m.stopClipboardWatcher()
		m.stopScheduledPull()
		if m.linkCheckCancel != nil {
			m.linkCheckCancel()
		}
		if m.autoPushTimer != nil {
			m.autoPushTimer.Stop()
		}
	})
	return m
}

func (m *AppModel) ApplyAppearance(cx *core.Scope) {
	switch m.Metadata.Get().Appearance {
	case "light":
		cx.SetAppearance(core.AppearanceLight)
	case "dark":
		cx.SetAppearance(core.AppearanceDark)
	default:
		cx.SetAppearance(core.AppearanceSystem)
	}
}

func (m *AppModel) RegisterGlobalShortcut() {
	if m.HotKeyScope != nil {
		m.HotKeyScope.Dispose()
		m.HotKeyScope = nil
		m.HotKeyHandle.Set(nil)
	}
	meta := m.Metadata.Get()
	if !meta.GlobalHotkeyEnabled || strings.TrimSpace(meta.GlobalShortcut) == "" {
		return
	}
	var child *core.Scope
	m.Scope.Run(func() { child = m.Scope.Child() })
	m.HotKeyScope = child
	child.Run(func() {
		h := desktop.RegisterHotKey(child, meta.GlobalShortcut, func() {
			if m.OnOpenWindow != nil {
				m.OnOpenWindow()
			}
			m.OpenQuickCaptureFromClipboard()
		})
		m.HotKeyHandle.Set(h)
	})
}

func (m *AppModel) RebuildIndex() {
	nodes := m.Nodes.Get()
	items := keptcore.FlattenBookmarks(nodes)
	folders := keptcore.BuildFolderSummaries(nodes)
	paths := keptcore.FlattenFolderPaths(nodes)
	dups := keptcore.DuplicateURLKeys(nodes)

	m.AllBookmarks.Set(items)
	m.Folders.Set(folders)
	m.FolderPaths.Set(paths)
	m.DuplicateMap.Set(dups)

	expanded := m.ExpandedFolders.Get()
	if len(expanded) == 0 && len(folders) > 0 {
		next := map[string]bool{}
		for _, f := range folders {
			next[f.Path] = true
		}
		m.ExpandedFolders.Set(next)
	}

	sel := m.SelectedID.Get()
	if sel != "" {
		found := false
		for _, b := range items {
			if b.ID == sel {
				found = true
				break
			}
		}
		if !found {
			m.SelectedID.Set("")
		}
	}
}

func (m *AppModel) PersistNodes() {
	if err := m.Store.SaveBookmarks(m.Nodes.Get()); err != nil {
		m.ToastError("保存书签失败", err.Error())
	}
}

func (m *AppModel) PersistConfig() {
	if err := m.Store.SaveConfig(m.Config.Get()); err != nil {
		m.ToastError("保存配置失败", err.Error())
		return
	}
	m.restartScheduledPull()
}

func (m *AppModel) PersistMetadata() {
	if err := m.Store.SaveMetadata(m.Metadata.Get()); err != nil {
		m.ToastError("保存状态失败", err.Error())
	}
}

func (m *AppModel) UpdateMetadata(fn func(keptcore.LocalMetadata) keptcore.LocalMetadata) {
	m.Metadata.Set(fn(m.Metadata.Get()))
	m.PersistMetadata()
}

func (m *AppModel) PersistPaneWidths() {
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.SidebarWidth = m.SidebarW.Get()
		p.ListWidth = m.ListW.Get()
		return p
	})
}

func (m *AppModel) ToastInfo(title, detail string) {
	m.Toaster.Show(ui.ToastContent{Title: title, Description: detail, Type: ui.ToastInfo})
}

func (m *AppModel) ToastSuccess(title, detail string) {
	m.Toaster.Show(ui.ToastContent{Title: title, Description: detail, Type: ui.ToastSuccess})
}

func (m *AppModel) ToastError(title, detail string) {
	m.Toaster.Show(ui.ToastContent{Title: title, Description: detail, Type: ui.ToastError})
}

func (m *AppModel) ToastUndo(title, detail, actionLabel string, fn func()) {
	m.Toaster.Show(ui.ToastContent{
		Title:       title,
		Description: detail,
		Type:        ui.ToastSuccess,
		Action:      actionLabel,
		OnAction:    fn,
	})
}

// MARK: - Navigation & Filtering

func (m *AppModel) SetFilter(f SidebarFilter) {
	m.Route.Set(RouteBookmarks)
	m.EditMode.Set(false)
	m.Creating.Set(false)
	m.Filter.Set(f)

	if m.historyIdx < len(m.history)-1 {
		m.history = m.history[:m.historyIdx+1]
	}
	m.history = append(m.history, f)
	m.historyIdx = len(m.history) - 1
	m.CanBack.Set(m.historyIdx > 0)
	m.CanForward.Set(false)

	filtered := m.FilteredBookmarks()
	if len(filtered) > 0 {
		m.SelectedID.Set(filtered[0].ID)
	} else {
		m.SelectedID.Set("")
	}
}

func (m *AppModel) GoBack() {
	if m.historyIdx <= 0 {
		return
	}
	m.historyIdx--
	m.Route.Set(RouteBookmarks)
	m.Filter.Set(m.history[m.historyIdx])
	m.CanBack.Set(m.historyIdx > 0)
	m.CanForward.Set(m.historyIdx < len(m.history)-1)
}

func (m *AppModel) GoForward() {
	if m.historyIdx >= len(m.history)-1 {
		return
	}
	m.historyIdx++
	m.Route.Set(RouteBookmarks)
	m.Filter.Set(m.history[m.historyIdx])
	m.CanBack.Set(m.historyIdx > 0)
	m.CanForward.Set(m.historyIdx < len(m.history)-1)
}

func (m *AppModel) CurrentTitle() string {
	switch m.Route.Get() {
	case RouteVersions:
		return "版本历史"
	case RouteLogs:
		return "同步日志"
	case RouteSettings:
		return "设置"
	}
	f := m.Filter.Get()
	switch f.Kind {
	case FilterInbox:
		return "剪贴板收件箱"
	case FilterRecent:
		return "最近添加"
	case FilterDuplicates:
		return "重复与整理"
	case FilterFolder:
		parts := keptcore.SplitFolderPath(f.FolderPath)
		if len(parts) > 0 {
			return parts[len(parts)-1]
		}
		return f.FolderPath
	default:
		return "全部书签"
	}
}

func (m *AppModel) VisibleCount() int {
	return len(m.AllBookmarks.Get())
}

func (m *AppModel) RecentCount() int {
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	added := m.Metadata.Get().AddedAt
	n := 0
	for _, b := range m.AllBookmarks.Get() {
		if t, ok := added[b.URL]; ok && t.After(cutoff) {
			n++
		}
	}
	return n
}

func (m *AppModel) DuplicatesCount() int {
	dups := m.DuplicateMap.Get()
	n := 0
	for _, b := range m.AllBookmarks.Get() {
		if dups[keptcore.CanonicalURLKey(b.URL)] {
			n++
		}
	}
	return n
}

func (m *AppModel) InboxEntries() []keptcore.ClipboardEntry {
	var out []keptcore.ClipboardEntry
	for _, e := range m.Metadata.Get().ClipboardInbox {
		if !e.Dismissed {
			out = append(out, e)
		}
	}
	return out
}

func (m *AppModel) FilteredBookmarks() []keptcore.BookmarkItem {
	all := m.AllBookmarks.Get()
	meta := m.Metadata.Get()
	dups := m.DuplicateMap.Get()
	f := m.Filter.Get()

	var list []keptcore.BookmarkItem
	switch f.Kind {
	case FilterAll:
		list = append(list, all...)
	case FilterRecent:
		cutoff := time.Now().Add(-7 * 24 * time.Hour)
		for _, b := range all {
			if t, ok := meta.AddedAt[b.URL]; ok && t.After(cutoff) {
				list = append(list, b)
			}
		}
	case FilterDuplicates:
		for _, b := range all {
			if dups[keptcore.CanonicalURLKey(b.URL)] {
				list = append(list, b)
			}
		}
	case FilterFolder:
		for _, b := range all {
			if b.FolderPath == f.FolderPath || strings.HasPrefix(b.FolderPath, f.FolderPath+" / ") {
				list = append(list, b)
			}
		}
	default:
		return nil
	}

	if hf := m.HostFilter.Get(); hf != "all" {
		filtered := make([]keptcore.BookmarkItem, 0, len(list))
		for _, b := range list {
			isIP := keptcore.IsIPAddressURL(b.URL)
			if (hf == "ip" && isIP) || (hf == "domain" && !isIP) {
				filtered = append(filtered, b)
			}
		}
		list = filtered
	}

	q := strings.ToLower(strings.TrimSpace(m.Search.Get()))
	if q != "" {
		filtered := list[:0]
		for _, b := range list {
			note := strings.ToLower(meta.Notes[b.URL])
			if strings.Contains(strings.ToLower(b.Title), q) ||
				strings.Contains(strings.ToLower(b.URL), q) ||
				strings.Contains(strings.ToLower(b.FolderPath), q) ||
				strings.Contains(note, q) {
				filtered = append(filtered, b)
			}
		}
		list = filtered
	}

	switch m.Sort.Get() {
	case SortNameDesc:
		sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Title) > strings.ToLower(list[j].Title) })
	case SortRecent:
		sort.Slice(list, func(i, j int) bool { return meta.AddedAt[list[i].URL].After(meta.AddedAt[list[j].URL]) })
	case SortHost:
		sort.Slice(list, func(i, j int) bool {
			hi, hj := list[i].Host(), list[j].Host()
			if hi == hj {
				return strings.ToLower(list[i].Title) < strings.ToLower(list[j].Title)
			}
			return hi < hj
		})
	default:
		sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Title) < strings.ToLower(list[j].Title) })
	}
	return list
}

func (m *AppModel) ActiveBookmark() *keptcore.BookmarkItem {
	id := m.SelectedID.Get()
	if id == "" {
		return nil
	}
	for _, b := range m.AllBookmarks.Get() {
		if b.ID == id {
			cp := b
			return &cp
		}
	}
	return nil
}

// MARK: - Bookmark CRUD

func (m *AppModel) StartCreate() {
	m.EditingID.Set("")
	m.Creating.Set(true)
	m.EditMode.Set(false)
	m.QuickURL.Set("")
	m.QuickTitle.Set("")
	m.QuickNote.Set("")
	f := m.Filter.Get()
	if f.Kind == FilterFolder {
		m.QuickFolder.Set(f.FolderPath)
	} else {
		m.QuickFolder.Set(keptcore.DefaultFolderPath(m.Nodes.Get()))
	}
	m.QuickBusy.Set(false)
	m.QuickOpen.Set(true)
}

func (m *AppModel) StartEdit(b keptcore.BookmarkItem) {
	meta := m.Metadata.Get()
	m.SelectedID.Set(b.ID)
	m.EditingID.Set(b.ID)
	m.Creating.Set(false)
	m.EditMode.Set(false)
	m.QuickURL.Set(b.URL)
	m.QuickTitle.Set(b.Title)
	m.QuickFolder.Set(b.FolderPath)
	m.QuickNote.Set(meta.Notes[b.URL])
	m.QuickBusy.Set(false)
	m.QuickOpen.Set(true)
}

func (m *AppModel) SaveDraft() {
	editID := m.EditingID.Get()
	if editID == "" {
		m.AddBookmark(m.QuickTitle.Get(), m.QuickURL.Get(), m.QuickFolder.Get(), m.QuickNote.Get())
		m.QuickOpen.Set(false)
		return
	}
	var oldURL string
	for _, b := range m.AllBookmarks.Get() {
		if b.ID == editID {
			oldURL = b.URL
			break
		}
	}
	if oldURL == "" {
		return
	}
	norm, ok := keptcore.NormalizeHTTPURL(m.QuickURL.Get())
	if !ok {
		m.ToastError("链接无效", "请输入有效的 http:// 或 https:// 地址")
		return
	}
	folder := m.QuickFolder.Get()
	nodes := keptcore.CloneNodes(m.Nodes.Get())
	if folder != "" {
		keptcore.EnsureFolder(&nodes, folder)
	}
	keptcore.UpdateBookmark(&nodes, editID, m.QuickTitle.Get(), norm, folder)
	m.Nodes.Set(nodes)
	m.PersistNodes()
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if folder != "" {
			p.RecentFolders = prependRecentFolder(p.RecentFolders, folder, 6)
		}
		if oldURL != norm {
			delete(p.Notes, oldURL)
			if t, ok := p.AddedAt[oldURL]; ok {
				p.AddedAt[norm] = t
				delete(p.AddedAt, oldURL)
			}
			if p.DeletedURLs == nil {
				p.DeletedURLs = map[string]time.Time{}
			}
			p.DeletedURLs[keptcore.CanonicalURLKey(oldURL)] = time.Now()
		}
		if p.DeletedURLs != nil {
			delete(p.DeletedURLs, keptcore.CanonicalURLKey(norm))
		}
		if note := strings.TrimSpace(m.QuickNote.Get()); note != "" {
			p.Notes[norm] = note
		} else {
			delete(p.Notes, norm)
		}
		return p
	})
	m.EditingID.Set("")
	m.QuickOpen.Set(false)
	m.EditMode.Set(false)
	m.Creating.Set(false)
	m.RebuildIndex()
	m.scheduleAutoPush()
	m.ToastSuccess("书签已更新", norm)
}

func (m *AppModel) AddBookmark(title, rawURL, folderPath string, note string) {
	norm, ok := keptcore.NormalizeHTTPURL(rawURL)
	if !ok {
		m.ToastError("链接无效", "请输入有效的 http:// 或 https:// 地址")
		return
	}
	prev := keptcore.CloneNodes(m.Nodes.Get())
	next := keptcore.CloneNodes(prev)
	if folderPath != "" {
		keptcore.EnsureFolder(&next, folderPath)
	}
	added := keptcore.AddBookmark(&next, title, norm, folderPath)
	m.Nodes.Set(next)
	m.PersistNodes()

	key := keptcore.CanonicalURLKey(norm)
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.AddedAt[norm] = time.Now()
		if p.DeletedURLs != nil {
			delete(p.DeletedURLs, key)
		}
		if folderPath != "" {
			p.RecentFolders = prependRecentFolder(p.RecentFolders, folderPath, 6)
		}
		if n := strings.TrimSpace(note); n != "" {
			p.Notes[norm] = n
		}
		filtered := p.ClipboardInbox[:0]
		for _, e := range p.ClipboardInbox {
			if keptcore.CanonicalURLKey(e.URL) != key {
				filtered = append(filtered, e)
			}
		}
		p.ClipboardInbox = filtered
		return p
	})
	if b := m.BannerEntry.Get(); b != nil && keptcore.CanonicalURLKey(b.URL) == key {
		m.BannerEntry.Set(nil)
	}

	m.RebuildIndex()
	m.SelectedID.Set(added.ID)
	m.EditMode.Set(false)
	m.Creating.Set(false)
	m.scheduleAutoPush()

	m.ToastUndo("已收藏到「"+added.DisplayFolder()+"」", added.Title, "撤销", func() {
		m.Nodes.Set(prev)
		m.PersistNodes()
		m.RebuildIndex()
		m.ToastInfo("已撤销收藏", added.Title)
	})
}

func (m *AppModel) ConfirmDanger(title, message, confirmLabel string, onConfirm func()) {
	mainMsg := message
	detail := ""
	if idx := strings.Index(message, "\n"); idx >= 0 {
		mainMsg = message[:idx]
		detail = strings.TrimSpace(message[idx+1:])
	}
	if m.WindowScope != nil && m.WindowScope.Env().OS() == core.OSIOS {
		msg := mainMsg
		if detail != "" {
			msg = mainMsg + "\n" + detail
		}
		m.WindowScope.ShowAlert(core.AlertConfig{
			Title:   title,
			Message: msg,
			Sheet:   true,
			Actions: []core.AlertAction{
				{Label: confirmLabel, Role: core.AlertDestructive},
				{Label: "取消", Role: core.AlertCancel},
			},
		}, func(idx int) {
			if idx == 0 && onConfirm != nil {
				onConfirm()
			}
		})
		return
	}
	m.ConfirmState.Set(&ConfirmDialogState{
		Title:        title,
		Message:      mainMsg,
		Detail:       detail,
		ConfirmLabel: confirmLabel,
		OnConfirm:    onConfirm,
	})
}

func (m *AppModel) DeleteBookmark(b keptcore.BookmarkItem) {
	m.ConfirmDanger(
		"删除书签",
		fmt.Sprintf("确定删除「%s」？\n%s", b.Title, b.URL),
		"删除",
		func() { m.deleteBookmarkNow(b) },
	)
}

func (m *AppModel) recordDeletedURLs(urls ...string) {
	if len(urls) == 0 {
		return
	}
	now := time.Now()
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if p.DeletedURLs == nil {
			p.DeletedURLs = map[string]time.Time{}
		}
		for _, u := range urls {
			if k := keptcore.CanonicalURLKey(u); k != "" {
				p.DeletedURLs[k] = now
			}
		}
		return p
	})
}

func (m *AppModel) clearDeletedURLs(urls ...string) {
	if len(urls) == 0 {
		return
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if p.DeletedURLs == nil {
			return p
		}
		for _, u := range urls {
			delete(p.DeletedURLs, keptcore.CanonicalURLKey(u))
		}
		return p
	})
}

func (m *AppModel) recordDeletedFolders(paths ...string) {
	if len(paths) == 0 {
		return
	}
	now := time.Now()
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if p.DeletedFolders == nil {
			p.DeletedFolders = map[string]time.Time{}
		}
		for _, path := range paths {
			if clean := strings.TrimSpace(path); clean != "" {
				p.DeletedFolders[clean] = now
			}
		}
		return p
	})
}

func (m *AppModel) clearDeletedFolders(paths ...string) {
	if len(paths) == 0 {
		return
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if p.DeletedFolders == nil {
			return p
		}
		for _, path := range paths {
			delete(p.DeletedFolders, strings.TrimSpace(path))
		}
		return p
	})
}

func (m *AppModel) deleteBookmarkNow(b keptcore.BookmarkItem) {
	prev := keptcore.CloneNodes(m.Nodes.Get())
	next := keptcore.CloneNodes(prev)
	keptcore.RemoveBookmark(&next, b.ID)
	m.recordDeletedURLs(b.URL)
	m.Nodes.Set(next)
	m.PersistNodes()
	m.RebuildIndex()
	m.scheduleAutoPush()
	if items := m.FilteredBookmarks(); len(items) > 0 {
		m.SelectedID.Set(items[0].ID)
	}
	m.ToastUndo("已删除书签", b.Title, "撤销", func() {
		m.clearDeletedURLs(b.URL)
		m.Nodes.Set(prev)
		m.PersistNodes()
		m.RebuildIndex()
		m.SelectedID.Set(b.ID)
		m.scheduleAutoPush()
	})
}

func (m *AppModel) OpenMoveDialog(b keptcore.BookmarkItem) {
	cp := b
	m.MoveFolder.Set(b.FolderPath)
	m.MoveTarget.Set(&cp)
}

func (m *AppModel) MoveBookmark(id, folderPath string) {
	next := keptcore.CloneNodes(m.Nodes.Get())
	if !keptcore.MoveBookmark(&next, id, folderPath) {
		return
	}
	m.Nodes.Set(next)
	m.PersistNodes()
	m.RebuildIndex()
	m.scheduleAutoPush()
	label := folderPath
	if label == "" {
		label = "根目录"
	}
	m.ToastSuccess("已移动书签", "目标："+label)
}

func prependRecentFolder(existing []string, path string, max int) []string {
	out := []string{path}
	for _, p := range existing {
		if p != path {
			out = append(out, p)
		}
		if len(out) >= max {
			break
		}
	}
	return out
}

func (m *AppModel) SubmitFolderModal() {
	st := m.FolderModal.Get()
	name := strings.TrimSpace(st.Draft)
	if name == "" {
		return
	}
	next := keptcore.CloneNodes(m.Nodes.Get())
	if st.RenamePath != "" {
		if keptcore.RenameFolder(&next, st.RenamePath, name) {
			m.Nodes.Set(next)
			m.PersistNodes()
			m.RebuildIndex()
			m.scheduleAutoPush()
			m.ToastSuccess("文件夹已重命名", name)
		}
	} else {
		path := name
		if st.ParentPath != "" {
			path = st.ParentPath + " / " + name
		}
		keptcore.EnsureFolder(&next, path)
		m.clearDeletedFolders(path)
		if st.ParentPath != "" {
			exp := map[string]bool{}
			for k, v := range m.ExpandedFolders.Get() {
				exp[k] = v
			}
			exp[st.ParentPath] = true
			m.ExpandedFolders.Set(exp)
		}
		m.Nodes.Set(next)
		m.PersistNodes()
		m.RebuildIndex()
		m.scheduleAutoPush()
		m.ToastSuccess("已创建文件夹", path)
	}
	m.FolderModal.Set(FolderModalState{})
}

func (m *AppModel) DeleteFolder(path string) {
	m.ConfirmDanger(
		"删除文件夹",
		fmt.Sprintf("确定删除「%s」及其中的全部子目录和书签？", path),
		"删除文件夹",
		func() {
			prev := keptcore.CloneNodes(m.Nodes.Get())
			next := keptcore.CloneNodes(prev)
			if !keptcore.DeleteFolder(&next, path) {
				return
			}
			m.recordDeletedFolders(path)
			m.Nodes.Set(next)
			m.PersistNodes()
			m.RebuildIndex()
			if f := m.Filter.Get(); f.Kind == FilterFolder && strings.HasPrefix(f.FolderPath, path) {
				m.SetFilter(SidebarFilter{Kind: FilterAll})
			}
			m.scheduleAutoPush()
			m.ToastUndo("已删除文件夹", path, "撤销", func() {
				m.clearDeletedFolders(path)
				m.Nodes.Set(prev)
				m.PersistNodes()
				m.RebuildIndex()
				m.scheduleAutoPush()
			})
		},
	)
}

// MARK: - Clipboard Watcher & Quick Capture

func (m *AppModel) startClipboardWatcher() {
	m.stopClipboardWatcher()
	if m.Scope.Env().OS() == core.OSIOS {
		// iOS checks clipboard from mobileShellView's Lifecycle effect (cold start + resume).
		return
	}
	if !m.Metadata.Get().ClipboardMonitorEnabled {
		return
	}
	ch := make(chan struct{})
	m.clipStop = ch
	go func() {
		ticker := time.NewTicker(1200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ch:
				return
			case <-ticker.C:
				m.Scope.Post(func() {
					m.Scope.ClipboardChangeCount(func(count int64) {
						if count == -1 {
							return
						}
						if m.lastClipCount == -1 {
							m.lastClipCount = count
							return
						}
						if count == m.lastClipCount {
							return
						}
						m.lastClipCount = count
						m.Scope.ReadClipboard(func(text string) {
							if u, ok := keptcore.ExtractURL(text); ok {
								m.handleDetectedClipboardURL(u, false)
							}
						})
					})
				})
			}
		}
	}()
}

func (m *AppModel) stopClipboardWatcher() {
	if m.clipStop != nil {
		close(m.clipStop)
		m.clipStop = nil
	}
}

func (m *AppModel) SetClipboardMonitor(on bool) {
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.ClipboardMonitorEnabled = on
		return p
	})
	if on {
		m.startClipboardWatcher()
	} else {
		m.stopClipboardWatcher()
	}
}

func (m *AppModel) checkClipboardOnceIOS(manual bool) {
	if m.clipAlertOpen {
		return
	}
	m.Scope.ReadClipboard(func(text string) {
		if m.clipAlertOpen {
			return
		}
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			if manual {
				m.ToastInfo("未读取到剪贴板内容", "剪贴板为空，或 iOS 未允许本次粘贴")
			}
			return
		}
		u, ok := keptcore.ExtractURL(trimmed)
		if !ok {
			if manual {
				preview := trimmed
				if len([]rune(preview)) > 48 {
					preview = string([]rune(preview)[:48]) + "…"
				}
				m.ToastInfo("剪贴板不是网页链接", preview)
			}
			return
		}
		meta := m.Metadata.Get()
		key := keptcore.CanonicalURLKey(u)
		// Single source of truth: any link already sitting in ClipboardInbox (ignored or pending)
		// persists across app restarts and will not re-pop until deleted or bookmarked.
		if !manual {
			for _, e := range meta.ClipboardInbox {
				if !e.Dismissed && keptcore.CanonicalURLKey(e.URL) == key {
					return
				}
			}
			if meta.IgnoreExistingClipboardURLs && keptcore.ExistingURLKeys(m.Nodes.Get())[key] {
				return
			}
		}
		m.handleDetectedClipboardURL(u, manual)
		if m.WindowScope != nil {
			title := keptcore.FallbackTitle(u)
			m.clipAlertOpen = true
			m.WindowScope.ShowAlert(core.AlertConfig{
				Title:   "检测到剪贴板链接",
				Message: u,
				Actions: []core.AlertAction{
					{Label: "忽略", Role: core.AlertCancel},
					{Label: "预览并收藏"},
				},
			}, func(idx int) {
				m.clipAlertOpen = false
				if idx == 1 {
					m.OpenQuickPreview(u, title)
				}
			})
		}
	})
}

func (m *AppModel) ReadClipboardNow() {
	if m.Scope.Env().OS() == core.OSIOS {
		m.checkClipboardOnceIOS(true)
		return
	}
	m.Scope.ReadClipboard(func(text string) {
		u, ok := keptcore.ExtractURL(text)
		if !ok {
			m.ToastInfo("未检测到链接", "剪贴板中没有有效的 http/https 链接")
			return
		}
		m.handleDetectedClipboardURL(u, true)
		m.ToastSuccess("已读取剪贴板链接", u)
	})
}

func (m *AppModel) handleDetectedClipboardURL(rawURL string, force bool) {
	meta := m.Metadata.Get()
	key := keptcore.CanonicalURLKey(rawURL)
	if !force && meta.IgnoreExistingClipboardURLs && keptcore.ExistingURLKeys(m.Nodes.Get())[key] {
		return
	}
	for _, e := range meta.ClipboardInbox {
		if !e.Dismissed && keptcore.CanonicalURLKey(e.URL) == key && !force {
			return
		}
	}
	entry := keptcore.ClipboardEntry{
		URL:        rawURL,
		Title:      keptcore.FallbackTitle(rawURL),
		CapturedAt: time.Now(),
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		next := []keptcore.ClipboardEntry{entry}
		for _, e := range p.ClipboardInbox {
			if keptcore.CanonicalURLKey(e.URL) != key {
				next = append(next, e)
			}
		}
		if len(next) > 50 {
			next = next[:50]
		}
		p.ClipboardInbox = next
		return p
	})
	m.BannerEntry.Set(&entry)
	if m.Scope.Env().OS() != core.OSIOS {
		if m.EffectiveDockMode() == "tray" {
			// Low-interruption menu-bar-only UX: no popup, no toast, no focus steal.
			// Just update the tray dot badge and hover tooltip.
			if m.OnTrayStateChanged != nil {
				m.OnTrayStateChanged()
			}
		} else {
			m.ToastUndo("检测到剪贴板新链接", entry.Title, "预览并收藏", func() {
				m.OpenQuickPreview(entry.URL, entry.Title)
			})
		}
	}

	if meta.AutoFetchTitle {
		go func(target string) {
			title := keptcore.FetchTitle(context.Background(), target)
			if title == "" {
				return
			}
			m.Scope.Post(func() {
				m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
					for i := range p.ClipboardInbox {
						if keptcore.CanonicalURLKey(p.ClipboardInbox[i].URL) == key {
							p.ClipboardInbox[i].Title = title
						}
					}
					return p
				})
				if b := m.BannerEntry.Get(); b != nil && keptcore.CanonicalURLKey(b.URL) == key {
					cp := *b
					cp.Title = title
					m.BannerEntry.Set(&cp)
				}
				if m.OnTrayStateChanged != nil {
					m.OnTrayStateChanged()
				}
			})
		}(rawURL)
	}
}

func (m *AppModel) EffectiveDockMode() string {
	if m.Metadata.Get().DockMode == "tray" {
		return "tray"
	}
	return "dock"
}

func (m *AppModel) SetDockMode(mode string) {
	if mode != "tray" {
		mode = "dock"
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.DockMode = mode
		p.ShowTrayIcon = mode == "tray"
		return p
	})
	if m.OnApplyDockMode != nil {
		m.OnApplyDockMode(mode)
	}
}

func (m *AppModel) ClearClipboardBanner() {
	m.BannerEntry.Set(nil)
	if m.OnTrayStateChanged != nil {
		m.OnTrayStateChanged()
	}
}

func (m *AppModel) QuickSaveClipboardEntry(entry keptcore.ClipboardEntry) {
	folder := keptcore.DefaultFolderPath(m.Nodes.Get())
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		title = keptcore.FallbackTitle(entry.URL)
	}
	nodes := keptcore.CloneNodes(m.Nodes.Get())
	keptcore.AddBookmark(&nodes, folder, title, entry.URL)
	m.Nodes.Set(nodes)
	m.PersistNodes()
	m.RebuildIndex()
	m.DismissInboxEntry(entry.URL)
	m.ClearClipboardBanner()
	m.scheduleAutoPush()
}

func (m *AppModel) DismissInboxEntry(rawURL string) {
	key := keptcore.CanonicalURLKey(rawURL)
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		for i := range p.ClipboardInbox {
			if keptcore.CanonicalURLKey(p.ClipboardInbox[i].URL) == key {
				p.ClipboardInbox[i].Dismissed = true
			}
		}
		return p
	})
	if b := m.BannerEntry.Get(); b != nil && keptcore.CanonicalURLKey(b.URL) == key {
		m.BannerEntry.Set(nil)
	}
	if m.OnTrayStateChanged != nil {
		m.OnTrayStateChanged()
	}
}

func (m *AppModel) ClearInbox() {
	if len(m.InboxEntries()) == 0 {
		return
	}
	m.ConfirmDanger(
		"清空剪贴板收件箱",
		fmt.Sprintf("确定清空全部 %d 条待处理链接？", len(m.InboxEntries())),
		"清空",
		func() {
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				p.ClipboardInbox = []keptcore.ClipboardEntry{}
				return p
			})
			m.BannerEntry.Set(nil)
			m.ToastInfo("已清空剪贴板收件箱", "")
		},
	)
}

func (m *AppModel) OpenQuickCaptureFromClipboard() {
	m.Scope.ReadClipboard(func(text string) {
		if u, ok := keptcore.ExtractURL(text); ok {
			m.OpenQuickPreview(u, "")
			return
		}
		if entries := m.InboxEntries(); len(entries) > 0 {
			m.OpenQuickPreview(entries[0].URL, entries[0].Title)
			return
		}
		m.OpenQuickCapture("", "")
	})
}

func (m *AppModel) SwitchProvider(p keptcore.SyncProvider) {
	cfg := m.Config.Get()
	if cfg.SyncProvider == p {
		return
	}
	cfg.SyncProvider = p
	m.Config.Set(cfg)
	m.PersistConfig()
	m.ToastInfo("已切换主同步方式", p.DisplayName())
	if m.Route.Get() == RouteVersions {
		m.RefreshRemoteVersions()
	}
}

func (m *AppModel) FaviconHostSignal(rawURL string) *core.Signal[int] {
	_, host, _ := faviconHostKey(rawURL)
	if host == "" {
		return m.FaviconTick
	}
	if sig, ok := m.favHostSigs[host]; ok {
		return sig
	}
	sig := core.NewSignal(m.Scope, 0)
	m.favHostSigs[host] = sig
	return sig
}

func (m *AppModel) SetShowFavicons(on bool) {
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.ShowFavicons = on
		return p
	})
	if m.Favicons != nil {
		m.Favicons.SetEnabled(on)
	}
	m.FaviconTick.Set(m.FaviconTick.Get() + 1)
}

func (m *AppModel) DedupeGroup(group keptcore.DuplicateGroup) {
	if len(group.Items) <= 1 {
		return
	}
	m.ConfirmDanger(
		"清理重复书签",
		fmt.Sprintf("将保留 1 条，删除其余 %d 条重复项：\n%s", len(group.Items)-1, group.Key),
		"保留 1 条并清理",
		func() {
			prev := keptcore.CloneNodes(m.Nodes.Get())
			next := keptcore.CloneNodes(prev)
			removed := 0
			for _, item := range group.Items[1:] {
				if keptcore.RemoveBookmark(&next, item.ID) {
					removed++
				}
			}
			if removed == 0 {
				return
			}
			m.Nodes.Set(next)
			m.PersistNodes()
			m.RebuildIndex()
			m.scheduleAutoPush()
			m.ToastUndo("已清理重复项", fmt.Sprintf("保留 1 条，移除 %d 条", removed), "撤销", func() {
				m.Nodes.Set(prev)
				m.PersistNodes()
				m.RebuildIndex()
			})
		},
	)
}

func (m *AppModel) CleanAllTrackingParams() {
	targets := keptcore.FindTrackingBookmarks(m.Nodes.Get())
	if len(targets) == 0 {
		return
	}
	prev := keptcore.CloneNodes(m.Nodes.Get())
	next := keptcore.CloneNodes(prev)
	changed := 0
	for _, b := range targets {
		cleaned, ok := keptcore.CleanURLTrackingParams(b.URL)
		if !ok {
			continue
		}
		if keptcore.UpdateBookmark(&next, b.ID, b.Title, cleaned, b.FolderPath) {
			changed++
		}
	}
	if changed == 0 {
		return
	}
	m.Nodes.Set(next)
	m.PersistNodes()
	m.RebuildIndex()
	m.scheduleAutoPush()
	m.ToastUndo("已清理追踪参数", fmt.Sprintf("已净化 %d 条链接（utm/spm 等）", changed), "撤销", func() {
		m.Nodes.Set(prev)
		m.PersistNodes()
		m.RebuildIndex()
	})
}

func (m *AppModel) DeleteAllEmptyFolders() {
	empties := keptcore.FindEmptyFolders(m.Nodes.Get())
	if len(empties) == 0 {
		return
	}
	m.ConfirmDanger(
		"删除空文件夹",
		fmt.Sprintf("确定删除以下 %d 个空目录？\n%s", len(empties), strings.Join(empties, "、")),
		"删除空目录",
		func() {
			prev := keptcore.CloneNodes(m.Nodes.Get())
			next := keptcore.CloneNodes(prev)
			removed := 0
			var removedPaths []string
			for _, p := range empties {
				if keptcore.DeleteFolder(&next, p) {
					removed++
					removedPaths = append(removedPaths, p)
				}
			}
			if removed == 0 {
				return
			}
			m.recordDeletedFolders(removedPaths...)
			m.Nodes.Set(next)
			m.PersistNodes()
			m.RebuildIndex()
			m.scheduleAutoPush()
			m.ToastUndo("已清理空文件夹", fmt.Sprintf("移除 %d 个空目录", removed), "撤销", func() {
				m.clearDeletedFolders(removedPaths...)
				m.Nodes.Set(prev)
				m.PersistNodes()
				m.RebuildIndex()
			})
		},
	)
}

// MARK: - Dead Link Checker

func (m *AppModel) StartLinkCheck() {
	if m.LinkCheckBusy.Get() {
		return
	}
	items := m.AllBookmarks.Get()
	if len(items) == 0 {
		m.ToastInfo("暂无可检测书签", "")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.linkCheckCancel = cancel
	mode := m.LinkCheckMode.Get()
	skipIP := m.LinkCheckSkipLAN.Get()
	opts := keptcore.DefaultLinkCheckOptions()
	opts.SkipIPAddresses = skipIP

	m.LinkCheckBusy.Set(true)
	m.LinkCheckDone.Set(0)
	m.LinkCheckTotal.Set(len(items))
	m.LinkCheckFilter.Set("broken")
	if mode == "domain" {
		m.DomainCheckResults.Set([]keptcore.DomainCheckResult{})
		go func() {
			var buffered []keptcore.DomainCheckResult
			lastPush := time.Now()
			res := keptcore.CheckDomains(ctx, items, opts, func(done, total int, r keptcore.DomainCheckResult) {
				buffered = append(buffered, r)
				if done == total || time.Since(lastPush) >= 150*time.Millisecond {
					snap := make([]keptcore.DomainCheckResult, len(buffered))
					copy(snap, buffered)
					lastPush = time.Now()
					m.Scope.Post(func() {
						m.LinkCheckTotal.Set(total)
						m.LinkCheckDone.Set(done)
						m.DomainCheckResults.Set(snap)
					})
				}
			})
			m.Scope.Post(func() {
				m.LinkCheckBusy.Set(false)
				m.linkCheckCancel = nil
				m.LinkCheckDone.Set(len(res))
				m.LinkCheckTotal.Set(len(res))
				m.DomainCheckResults.Set(res)
				broken, warn, affected := 0, 0, 0
				for _, r := range res {
					switch r.Status {
					case keptcore.LinkBroken:
						broken++
						affected += r.BookmarkCount()
					case keptcore.LinkWarn:
						warn++
					}
				}
				if ctx.Err() != nil {
					m.ToastInfo("已停止域名检测", fmt.Sprintf("已完成 %d 个域名", len(res)))
				} else if broken == 0 {
					m.ToastSuccess("域名检测完成", fmt.Sprintf("未发现失效域名（%d 个需确认）", warn))
				} else {
					m.ToastError("域名检测完成", fmt.Sprintf("发现 %d 个失效域名（涉及 %d 条书签）", broken, affected))
				}
			})
		}()
		return
	}

	m.LinkCheckResults.Set([]keptcore.LinkCheckResult{})
	go func() {
		var buffered []keptcore.LinkCheckResult
		lastPush := time.Now()
		res := keptcore.CheckBookmarks(ctx, items, opts, func(done, total int, r keptcore.LinkCheckResult) {
			buffered = append(buffered, r)
			if done == total || time.Since(lastPush) >= 180*time.Millisecond {
				snap := make([]keptcore.LinkCheckResult, len(buffered))
				copy(snap, buffered)
				lastPush = time.Now()
				m.Scope.Post(func() {
					m.LinkCheckDone.Set(done)
					m.LinkCheckResults.Set(snap)
				})
			}
		})
		m.Scope.Post(func() {
			m.LinkCheckBusy.Set(false)
			m.linkCheckCancel = nil
			m.LinkCheckDone.Set(len(res))
			m.LinkCheckResults.Set(res)
			broken, warn := 0, 0
			for _, r := range res {
				switch r.Status {
				case keptcore.LinkBroken:
					broken++
				case keptcore.LinkWarn:
					warn++
				}
			}
			if ctx.Err() != nil {
				m.ToastInfo("已停止检测", fmt.Sprintf("已完成 %d / %d", len(res), len(items)))
			} else if broken == 0 {
				m.ToastSuccess("检测完成", fmt.Sprintf("未发现明确失效链接（%d 条需人工确认）", warn))
			} else {
				m.ToastError("检测完成", fmt.Sprintf("发现 %d 条失效链接，%d 条需人工确认", broken, warn))
			}
		})
	}()
}

func (m *AppModel) DismissDomainCheckResult(domain string) {
	cur := m.DomainCheckResults.Get()
	next := make([]keptcore.DomainCheckResult, 0, len(cur))
	for _, r := range cur {
		if r.Domain != domain {
			next = append(next, r)
		}
	}
	m.DomainCheckResults.Set(next)
}

func (m *AppModel) RevealBookmarkInFolder(b keptcore.BookmarkItem) {
	// Expand all ancestor folders so the bookmark's folder is visible in the sidebar.
	parts := keptcore.SplitFolderPath(b.FolderPath)
	if len(parts) > 0 {
		next := map[string]bool{}
		for k, v := range m.ExpandedFolders.Get() {
			next[k] = v
		}
		cur := ""
		for _, p := range parts {
			if cur == "" {
				cur = p
			} else {
				cur = cur + " / " + p
			}
			next[cur] = true
		}
		m.ExpandedFolders.Set(next)
		m.Filter.Set(SidebarFilter{Kind: FilterFolder, FolderPath: b.FolderPath})
	} else {
		m.Filter.Set(SidebarFilter{Kind: FilterAll})
	}
	m.Route.Set(RouteBookmarks)
	m.Search.Set("")
	m.SelectedID.Set(b.ID)
	m.ToastInfo("已定位到书签", b.DisplayFolder())
}

func (m *AppModel) FilterByDomain(domain string) {
	m.HostFilter.Set("domain")
	m.Search.Set(domain)
	m.SetFilter(SidebarFilter{Kind: FilterAll})
}

func (m *AppModel) DeleteDomainBookmarks(res keptcore.DomainCheckResult) {
	if len(res.Items) == 0 {
		return
	}
	m.ConfirmDanger(
		"删除域名下的全部书签",
		fmt.Sprintf("确定删除 %s 下的全部 %d 条书签？（删除前会自动创建本地备份）", res.Domain, len(res.Items)),
		fmt.Sprintf("删除 %d 条", len(res.Items)),
		func() {
			m.CreateLocalSnapshot("删除失效域名「"+res.Domain+"」前备份", true)
			prev := keptcore.CloneNodes(m.Nodes.Get())
			next := keptcore.CloneNodes(prev)
			removed := 0
			var removedURLs []string
			for _, item := range res.Items {
				if keptcore.RemoveBookmark(&next, item.ID) {
					removed++
					removedURLs = append(removedURLs, item.URL)
				}
			}
			if removed == 0 {
				return
			}
			m.recordDeletedURLs(removedURLs...)
			m.Nodes.Set(next)
			m.PersistNodes()
			m.RebuildIndex()
			m.DismissDomainCheckResult(res.Domain)
			m.scheduleAutoPush()
			m.ToastUndo("已删除域名下书签", fmt.Sprintf("%s（移除 %d 条）", res.Domain, removed), "撤销", func() {
				m.clearDeletedURLs(removedURLs...)
				m.Nodes.Set(prev)
				m.PersistNodes()
				m.RebuildIndex()
				m.scheduleAutoPush()
			})
		},
	)
}

func (m *AppModel) MoveDomainBookmarksToReview(res keptcore.DomainCheckResult) {
	if len(res.Items) == 0 {
		return
	}
	targetFolder := "书签栏 / 待核查"
	if def := keptcore.DefaultFolderPath(m.Nodes.Get()); def != "" && !strings.Contains(def, "待核查") {
		targetFolder = strings.Split(def, " / ")[0] + " / 待核查"
	}
	m.CreateLocalSnapshot("移入待核查前自动备份", true)
	prev := keptcore.CloneNodes(m.Nodes.Get())
	next := keptcore.CloneNodes(prev)
	keptcore.EnsureFolder(&next, targetFolder)
	moved := 0
	for _, item := range res.Items {
		if keptcore.MoveBookmark(&next, item.ID, targetFolder) {
			moved++
		}
	}
	if moved == 0 {
		return
	}
	m.Nodes.Set(next)
	m.PersistNodes()
	m.RebuildIndex()
	m.scheduleAutoPush()
	m.ToastUndo("已移至「"+targetFolder+"」", fmt.Sprintf("%s（移动 %d 条）", res.Domain, moved), "撤销", func() {
		m.Nodes.Set(prev)
		m.PersistNodes()
		m.RebuildIndex()
	})
}

func (m *AppModel) StopLinkCheck() {
	if m.linkCheckCancel != nil {
		m.linkCheckCancel()
		m.linkCheckCancel = nil
	}
}

func (m *AppModel) DismissLinkCheckResult(bookmarkID string) {
	cur := m.LinkCheckResults.Get()
	next := make([]keptcore.LinkCheckResult, 0, len(cur))
	for _, r := range cur {
		if r.Item.ID != bookmarkID {
			next = append(next, r)
		}
	}
	m.LinkCheckResults.Set(next)
}

func (m *AppModel) DeleteCheckedBookmark(b keptcore.BookmarkItem) {
	m.ConfirmDanger(
		"删除失效书签",
		fmt.Sprintf("确定删除「%s」？\n%s", b.Title, b.URL),
		"删除",
		func() {
			m.deleteBookmarkNow(b)
			m.DismissLinkCheckResult(b.ID)
		},
	)
}

func (m *AppModel) DeleteAllBrokenLinks() {
	var broken []keptcore.BookmarkItem
	for _, r := range m.LinkCheckResults.Get() {
		if r.Status == keptcore.LinkBroken {
			broken = append(broken, r.Item)
		}
	}
	if len(broken) == 0 {
		return
	}
	m.ConfirmDanger(
		"清理全部失效链接",
		fmt.Sprintf("确定删除全部 %d 条确认失效的书签？（执行前会自动创建本地备份）", len(broken)),
		fmt.Sprintf("清理 %d 条", len(broken)),
		func() {
			m.CreateLocalSnapshot("清理失效链接前自动备份", true)
			prev := keptcore.CloneNodes(m.Nodes.Get())
			next := keptcore.CloneNodes(prev)
			removedIDs := map[string]bool{}
			for _, b := range broken {
				if keptcore.RemoveBookmark(&next, b.ID) {
					removedIDs[b.ID] = true
				}
			}
			if len(removedIDs) == 0 {
				return
			}
			m.Nodes.Set(next)
			m.PersistNodes()
			m.RebuildIndex()
			m.scheduleAutoPush()

			filtered := make([]keptcore.LinkCheckResult, 0)
			for _, r := range m.LinkCheckResults.Get() {
				if !removedIDs[r.Item.ID] {
					filtered = append(filtered, r)
				}
			}
			m.LinkCheckResults.Set(filtered)
			m.ToastUndo("已清理失效链接", fmt.Sprintf("移除 %d 条（已自动备份）", len(removedIDs)), "撤销", func() {
				m.Nodes.Set(prev)
				m.PersistNodes()
				m.RebuildIndex()
			})
		},
	)
}

func (m *AppModel) MoveAllBrokenLinksToReview() {
	var broken []keptcore.BookmarkItem
	for _, r := range m.LinkCheckResults.Get() {
		if r.Status == keptcore.LinkBroken {
			broken = append(broken, r.Item)
		}
	}
	if len(broken) == 0 {
		return
	}
	targetFolder := "书签栏 / 待核查"
	if def := keptcore.DefaultFolderPath(m.Nodes.Get()); def != "" && !strings.Contains(def, "待核查") {
		targetFolder = strings.Split(def, " / ")[0] + " / 待核查"
	}
	m.CreateLocalSnapshot("移入待核查前自动备份", true)
	prev := keptcore.CloneNodes(m.Nodes.Get())
	next := keptcore.CloneNodes(prev)
	keptcore.EnsureFolder(&next, targetFolder)
	moved := 0
	for _, b := range broken {
		if keptcore.MoveBookmark(&next, b.ID, targetFolder) {
			moved++
		}
	}
	if moved == 0 {
		return
	}
	m.Nodes.Set(next)
	m.PersistNodes()
	m.RebuildIndex()
	m.scheduleAutoPush()
	m.ToastUndo("已移至「"+targetFolder+"」", fmt.Sprintf("共移动 %d 条失效链接", moved), "撤销", func() {
		m.Nodes.Set(prev)
		m.PersistNodes()
		m.RebuildIndex()
	})
}

func (m *AppModel) OpenQuickCapture(rawURL, title string) {
	m.EditingID.Set("")
	m.QuickNote.Set("")
	m.QuickURL.Set(rawURL)
	if strings.TrimSpace(title) != "" {
		m.QuickTitle.Set(title)
	} else if rawURL != "" {
		m.QuickTitle.Set(keptcore.FallbackTitle(rawURL))
	} else {
		m.QuickTitle.Set("")
	}
	m.QuickFolder.Set(keptcore.SuggestFolder(rawURL, m.Nodes.Get()))
	m.QuickOpen.Set(true)

	if rawURL != "" && strings.TrimSpace(title) == "" && m.Metadata.Get().AutoFetchTitle {
		m.QuickBusy.Set(true)
		go func(target string) {
			fetched := keptcore.FetchTitle(context.Background(), target)
			m.Scope.Post(func() {
				m.QuickBusy.Set(false)
				if fetched != "" && m.QuickURL.Get() == target {
					m.QuickTitle.Set(fetched)
				}
			})
		}(rawURL)
	}
}

func (m *AppModel) OpenQuickPreview(rawURL, title string) {
	m.ModalNavURL.Set(rawURL)
	m.ModalTitle.Set(title)
	m.ModalLoad.Set(true)
	m.ModalBack.Set(false)
	m.ModalFwd.Set(false)
	// Also prefill the integrated quick-save dock inside the preview modal!
	m.QuickURL.Set(rawURL)
	if strings.TrimSpace(title) != "" {
		m.QuickTitle.Set(title)
	} else {
		m.QuickTitle.Set(keptcore.FallbackTitle(rawURL))
	}
	m.QuickFolder.Set(keptcore.SuggestFolder(rawURL, m.Nodes.Get()))
	m.PreviewModal.Set(&PreviewTarget{URL: rawURL, Title: title})
}

// MARK: - Sync & Versions

func (m *AppModel) restartScheduledPull() {
	m.stopScheduledPull()
	mins := m.Config.Get().SyncIntervalMinutes
	if mins <= 0 || !m.Config.Get().IsConfigured() {
		return
	}
	ch := make(chan struct{})
	m.pullTimerStop = ch
	go func() {
		t := time.NewTicker(time.Duration(mins) * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ch:
				return
			case <-t.C:
				m.Scope.Post(func() { m.PullRemote(false, true) })
			}
		}
	}()
}

func (m *AppModel) stopScheduledPull() {
	if m.pullTimerStop != nil {
		close(m.pullTimerStop)
		m.pullTimerStop = nil
	}
}

func (m *AppModel) scheduleAutoPush() {
	if !m.Metadata.Get().AutoSyncOnChange || !m.Config.Get().IsConfigured() {
		return
	}
	if m.autoPushTimer != nil {
		m.autoPushTimer.Stop()
	}
	// Always pull & merge remote first before uploading to prevent overwriting other devices.
	m.autoPushTimer = time.AfterFunc(2500*time.Millisecond, func() {
		m.Scope.Post(func() { m.SyncPullThenPush(true) })
	})
}

// SyncPullThenPush pulls remote bookmarks, merges with local, and only pushes if the merged tree
// differs from remote (safe on cold start, foreground resume, and after every local edit).
// recordNewlySyncedBookmarks records AddedAt for bookmarks that arrived from remote
// during an incremental sync (skipped when local was empty so an initial full pull doesn't
// flood "最近添加" with every historical bookmark).
func (m *AppModel) recordNewlySyncedBookmarks(prevNodes, nextNodes []keptcore.SyncNode) {
	if len(prevNodes) == 0 {
		return
	}
	prevKeys := keptcore.ExistingURLKeys(prevNodes)
	now := time.Now()
	var added []string
	for _, b := range keptcore.FlattenBookmarks(nextNodes) {
		k := keptcore.CanonicalURLKey(b.URL)
		if !prevKeys[k] {
			added = append(added, b.URL)
		}
	}
	if len(added) == 0 {
		return
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if p.AddedAt == nil {
			p.AddedAt = map[string]time.Time{}
		}
		for _, u := range added {
			if _, exists := p.AddedAt[u]; !exists {
				p.AddedAt[u] = now
			}
		}
		return p
	})
}

func (m *AppModel) flashStatus(sig *core.Signal[string], status string) {
	sig.Set(status)
	if status == "ok" || status == "error" {
		time.AfterFunc(2400*time.Millisecond, func() {
			m.Scope.Post(func() {
				if sig.Get() == status {
					sig.Set("")
				}
			})
		})
	}
}

func (m *AppModel) SyncPullThenPush(silent bool) {
	cfg := m.Config.Get()
	if !cfg.IsConfigured() {
		return
	}
	if m.SyncState.Get() == SyncBusy {
		m.syncPending = true
		return
	}
	localSnapshot := keptcore.CloneNodes(m.Nodes.Get())
	metaSnap := m.Metadata.Get()
	delURLs := metaSnap.DeletedURLs
	delFolders := metaSnap.DeletedFolders
	lastSyncedHash := metaSnap.LastSyncedHash
	m.SyncState.Set(SyncBusy)
	m.SyncLabel.Set("正在同步…")
	m.PullOpStatus.Set("busy")
	m.SyncBadgeStatus.Set("busy")

	go func() {
		ctx := context.Background()
		var remotePayload keptcore.BookmarkPayload
		var err error
		if cfg.SyncProvider == keptcore.ProviderWebDAV {
			remotePayload, err = m.WebDAV.PullBookmarks(ctx, cfg, keptcore.WebDAVBookmarksPath)
		} else {
			remotePayload, err = m.Gist.PullBookmarks(ctx, cfg)
		}
		if err != nil {
			m.Scope.Post(func() {
				m.SyncState.Set(SyncError)
				m.SyncLabel.Set("同步失败")
				m.PullOpStatus.Set("error")
				m.flashStatus(m.SyncBadgeStatus, "error")
				m.appendLog(cfg.SyncProvider, "sync", "error", err.Error())
				if !silent {
					m.ToastError("同步失败", err.Error())
				}
				if m.syncPending {
					m.syncPending = false
					m.SyncPullThenPush(true)
				}
			})
			return
		}

		remoteHash, errR := keptcore.ComputeContentHash(remotePayload.Bookmarks)
		localHash, errL := keptcore.ComputeContentHash(localSnapshot)

		var merged []keptcore.SyncNode
		if errR == nil && errL == nil && remoteHash == localHash {
			merged = localSnapshot
		} else if lastSyncedHash != "" && errL == nil && localHash == lastSyncedHash {
			// Only remote changed since last sync: accept remote directly so stale
			// local folders/bookmarks cannot resurrect deleted remote items.
			merged = keptcore.CloneNodes(remotePayload.Bookmarks)
		} else {
			merged = keptcore.FilterTombstones(keptcore.MergeNodeLists(localSnapshot, remotePayload.Bookmarks), delURLs, delFolders)
		}

		mergedHash, errM := keptcore.ComputeContentHash(merged)
		changedVsRemote := errR != nil || errM != nil || remoteHash != mergedHash
		changedVsLocal := errL != nil || errM != nil || localHash != mergedHash

		var summary string
		pushed := false
		if changedVsRemote {
			if cfg.SyncProvider == keptcore.ProviderWebDAV {
				var res keptcore.PushResult
				res, err = m.WebDAV.PushBookmarksWithLimit(ctx, cfg, merged, false, metaSnap.RemoteVersionLimit())
				if err == nil {
					if res.Skipped {
						summary = "内容无变更，已跳过上传"
					} else if res.Version != nil {
						pushed = true
						summary = fmt.Sprintf("同步成功（%d 条 · 版本 #%d）", res.Count, res.Version.DisplaySeq())
					} else {
						pushed = true
						summary = fmt.Sprintf("同步成功（%d 条）", res.Count)
					}
				}
			} else {
				var count int
				count, err = m.Gist.PushBookmarks(ctx, cfg, merged)
				if err == nil {
					pushed = true
					summary = fmt.Sprintf("同步成功（%d 条）", count)
				}
			}
		} else {
			summary = fmt.Sprintf("已是最新（%d 条）", keptcore.CountBookmarks(merged))
		}

		m.Scope.Post(func() {
			if err != nil {
				m.SyncState.Set(SyncError)
				m.SyncLabel.Set("推送失败")
				m.PullOpStatus.Set("ok")
				m.PushOpStatus.Set("error")
				m.flashStatus(m.SyncBadgeStatus, "error")
				m.appendLog(cfg.SyncProvider, "sync", "error", err.Error())
				if !silent {
					m.ToastError("推送失败", err.Error())
				}
				return
			}
			if changedVsLocal {
				m.recordNewlySyncedBookmarks(localSnapshot, merged)
				m.Nodes.Set(merged)
				m.PersistNodes()
				m.RebuildIndex()
			}
			now := time.Now()
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				p.LastSyncDate = &now
				p.LastSyncSummary = summary
				if errM == nil && mergedHash != "" {
					p.LastSyncedHash = mergedHash
				}
				return p
			})
			if pushed || changedVsLocal {
				m.appendLog(cfg.SyncProvider, "sync", "ok", summary)
			}
			m.SyncState.Set(SyncIdle)
			m.SyncLabel.Set("")
			m.PullOpStatus.Set("ok")
			m.flashStatus(m.SyncBadgeStatus, "ok")
			if pushed {
				m.PushOpStatus.Set("ok")
			}
			if !silent {
				m.ToastSuccess("同步完成", summary)
			}
			if cfg.SyncProvider == keptcore.ProviderWebDAV {
				m.RefreshRemoteVersions()
			}
			if pushed && cfg.AdvancedConcurrentSync {
				m.runConcurrentBackup(cfg, merged)
			}
			if m.syncPending {
				m.syncPending = false
				m.SyncPullThenPush(true)
			}
		})
	}()
}

func (m *AppModel) ImportConfigFromPath(path string) {
	cfg, err := m.Store.ImportConfigFile(path)
	if err != nil {
		m.ToastError("导入配置失败", err.Error())
		return
	}
	m.Config.Set(cfg)
	m.restartScheduledPull()
	m.ToastSuccess("已导入配置", cfg.SyncProvider.DisplayName())
}

func (m *AppModel) DownloadsConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Downloads", "bookmark-sync-config.json")
}

func (m *AppModel) TestConnection() {
	cfg := m.Config.Get()
	if !cfg.IsConfigured() {
		m.ToastError("尚未配置同步", "请先导入 bookmark-sync-config.json 或填写地址")
		return
	}
	m.SyncState.Set(SyncBusy)
	m.SyncLabel.Set("正在测试连接…")
	m.TestOpStatus.Set("busy")
	go func() {
		ctx := context.Background()
		var msg string
		var err error
		if cfg.SyncProvider == keptcore.ProviderWebDAV {
			var exists bool
			exists, err = m.WebDAV.TestConnection(ctx, cfg)
			if exists {
				msg = "WebDAV 连接成功，已发现远端书签"
			} else {
				msg = "WebDAV 可达，远端尚未上传书签"
			}
		} else {
			var payload keptcore.BookmarkPayload
			payload, err = m.Gist.PullBookmarks(ctx, cfg)
			msg = fmt.Sprintf("Gist 连接成功（%d 条书签）", keptcore.CountBookmarks(payload.Bookmarks))
		}
		m.Scope.Post(func() {
			if err != nil {
				m.SyncState.Set(SyncError)
				m.SyncLabel.Set("连接失败")
				m.TestOpStatus.Set("error")
				m.ToastError("连接失败", err.Error())
				return
			}
			m.SyncState.Set(SyncIdle)
			m.SyncLabel.Set("")
			m.TestOpStatus.Set("ok")
			m.ToastSuccess("连接正常", msg)
		})
	}()
}

func (m *AppModel) PullRemote(overwrite, silent bool) {
	cfg := m.Config.Get()
	if !cfg.IsConfigured() {
		if !silent {
			m.ToastError("尚未配置同步", "请先在设置中导入配置")
		}
		return
	}
	m.SyncState.Set(SyncBusy)
	m.SyncLabel.Set("正在拉取…")
	m.PullOpStatus.Set("busy")
	go func() {
		ctx := context.Background()
		var payload keptcore.BookmarkPayload
		var err error
		if cfg.SyncProvider == keptcore.ProviderWebDAV {
			payload, err = m.WebDAV.PullBookmarks(ctx, cfg, keptcore.WebDAVBookmarksPath)
		} else {
			payload, err = m.Gist.PullBookmarks(ctx, cfg)
		}
		m.Scope.Post(func() {
			if err != nil {
				m.SyncState.Set(SyncError)
				m.SyncLabel.Set("同步失败")
				m.PullOpStatus.Set("error")
				m.flashStatus(m.SyncBadgeStatus, "error")
				m.appendLog(cfg.SyncProvider, "pull", "error", err.Error())
				if !silent {
					m.ToastError("拉取失败", err.Error())
				}
				return
			}
			cur := m.Nodes.Get()
			metaSnap := m.Metadata.Get()
			var next []keptcore.SyncNode
			if overwrite {
				next = payload.Bookmarks
				m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
					p.DeletedURLs = nil
					p.DeletedFolders = nil
					return p
				})
			} else if localHash, errL := keptcore.ComputeContentHash(cur); metaSnap.LastSyncedHash != "" && errL == nil && localHash == metaSnap.LastSyncedHash {
				next = keptcore.CloneNodes(payload.Bookmarks)
			} else {
				next = keptcore.FilterTombstones(keptcore.MergeNodeLists(cur, payload.Bookmarks), metaSnap.DeletedURLs, metaSnap.DeletedFolders)
			}
			changed := !nodesContentEqual(cur, next)
			if changed && len(cur) > 0 {
				label := "拉取合并前备份"
				if overwrite {
					label = "远端覆盖前备份"
				}
				m.CreateLocalSnapshot(label, true)
			}
			if changed {
				m.recordNewlySyncedBookmarks(cur, next)
				m.Nodes.Set(next)
				m.PersistNodes()
				m.RebuildIndex()
			}

			total := keptcore.CountBookmarks(next)
			summary := fmt.Sprintf("拉取成功，共 %d 条书签", total)
			now := time.Now()
			syncedHash, _ := keptcore.ComputeContentHash(next)
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				p.LastSyncDate = &now
				p.LastSyncSummary = summary
				if syncedHash != "" {
					p.LastSyncedHash = syncedHash
				}
				return p
			})
			mode := "pull"
			if overwrite {
				mode = "pull-overwrite"
			}
			if changed {
				m.appendLog(cfg.SyncProvider, mode, "ok", summary)
			}
			m.SyncState.Set(SyncIdle)
			m.SyncLabel.Set("")
			m.PullOpStatus.Set("ok")
			m.flashStatus(m.SyncBadgeStatus, "ok")
			if !silent {
				m.ToastSuccess("同步完成", summary)
			}
			if cfg.SyncProvider == keptcore.ProviderWebDAV {
				m.RefreshRemoteVersions()
			}
		})
	}()
}

func (m *AppModel) PushRemote(force bool) {
	cfg := m.Config.Get()
	if !cfg.IsConfigured() {
		m.ToastError("尚未配置同步", "请先在设置中导入配置")
		return
	}
	nodes := keptcore.CloneNodes(m.Nodes.Get())
	metaSnap := m.Metadata.Get()
	delURLs := metaSnap.DeletedURLs
	delFolders := metaSnap.DeletedFolders
	m.SyncState.Set(SyncBusy)
	m.SyncLabel.Set("正在推送…")
	maxRemote := metaSnap.RemoteVersionLimit()
	m.PushOpStatus.Set("busy")
	go func() {
		ctx := context.Background()
		var summary string
		var err error
		if !force {
			// Pull & merge remote before uploading to avoid overwriting other devices' changes.
			var remotePayload keptcore.BookmarkPayload
			if cfg.SyncProvider == keptcore.ProviderWebDAV {
				remotePayload, err = m.WebDAV.PullBookmarks(ctx, cfg, keptcore.WebDAVBookmarksPath)
			} else {
				remotePayload, err = m.Gist.PullBookmarks(ctx, cfg)
			}
			if err == nil {
				nodes = keptcore.FilterTombstones(keptcore.MergeNodeLists(nodes, remotePayload.Bookmarks), delURLs, delFolders)
			}
		}
		if cfg.SyncProvider == keptcore.ProviderWebDAV {
			var res keptcore.PushResult
			res, err = m.WebDAV.PushBookmarksWithLimit(ctx, cfg, nodes, force, maxRemote)
			if err == nil {
				if res.Skipped {
					summary = "内容无变更，已跳过上传"
				} else if res.Version != nil {
					summary = fmt.Sprintf("推送成功（%d 条 · 版本 #%d）", res.Count, res.Version.DisplaySeq())
				} else {
					summary = fmt.Sprintf("推送成功（%d 条）", res.Count)
				}
			}
		} else {
			var count int
			count, err = m.Gist.PushBookmarks(ctx, cfg, nodes)
			summary = fmt.Sprintf("已推送 %d 条书签至 Gist", count)
		}
		m.Scope.Post(func() {
			if err != nil {
				m.SyncState.Set(SyncError)
				m.SyncLabel.Set("推送失败")
				m.PushOpStatus.Set("error")
				m.appendLog(cfg.SyncProvider, "push", "error", err.Error())
				m.ToastError("推送失败", err.Error())
				return
			}
			m.Nodes.Set(nodes)
			m.PersistNodes()
			m.RebuildIndex()
			now := time.Now()
			syncedHash, _ := keptcore.ComputeContentHash(nodes)
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				p.LastSyncDate = &now
				p.LastSyncSummary = summary
				if syncedHash != "" {
					p.LastSyncedHash = syncedHash
				}
				return p
			})
			if !strings.Contains(summary, "已跳过") && !strings.Contains(summary, "无变更") {
				m.appendLog(cfg.SyncProvider, "push", "ok", summary)
			}
			m.SyncState.Set(SyncIdle)
			m.SyncLabel.Set("")
			m.PushOpStatus.Set("ok")
			m.ToastSuccess("推送完成", summary)
			if m.Route.Get() == RouteVersions && cfg.SyncProvider == keptcore.ProviderWebDAV {
				m.RefreshRemoteVersions()
			}
			if cfg.AdvancedConcurrentSync {
				m.runConcurrentBackup(cfg, nodes)
			}
		})
	}()
}

// runConcurrentBackup mirrors pushed bookmarks to the standby provider (GistBookmarkSync advancedConcurrentSync).
func (m *AppModel) runConcurrentBackup(primaryCfg keptcore.SyncConfig, nodes []keptcore.SyncNode) {
	standby := keptcore.ProviderGist
	if primaryCfg.SyncProvider == keptcore.ProviderGist {
		standby = keptcore.ProviderWebDAV
	}
	standbyCfg := primaryCfg
	standbyCfg.SyncProvider = standby
	if !standbyCfg.IsConfigured() {
		return
	}
	go func() {
		ctx := context.Background()
		var summary string
		var err error
		if standby == keptcore.ProviderWebDAV {
			var res keptcore.PushResult
			res, err = m.WebDAV.PushBookmarks(ctx, standbyCfg, nodes, false)
			if err == nil {
				if res.Skipped {
					summary = "随行同步跳过（备用 WebDAV 无变更）"
				} else {
					summary = fmt.Sprintf("随行同步成功（%d 条 → WebDAV）", res.Count)
				}
			}
		} else {
			var count int
			count, err = m.Gist.PushBookmarks(ctx, standbyCfg, nodes)
			summary = fmt.Sprintf("随行同步成功（%d 条 → Gist）", count)
		}
		m.Scope.Post(func() {
			if err != nil {
				m.appendLog(standby, "concurrent-sync", "error", "随行同步失败："+err.Error())
				return
			}
			m.appendLog(standby, "concurrent-sync", "ok", summary)
		})
	}()
}

func nodesContentEqual(a, b []keptcore.SyncNode) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	ha, errA := keptcore.ComputeContentHash(a)
	hb, errB := keptcore.ComputeContentHash(b)
	if errA != nil || errB != nil {
		return false
	}
	return ha == hb
}

func (m *AppModel) CreateLocalSnapshot(label string, silent bool) {
	nodes := keptcore.CloneNodes(m.Nodes.Get())
	if silent {
		existing := m.Metadata.Get().LocalSnapshots
		if len(existing) > 0 && nodesContentEqual(existing[0].Nodes, nodes) {
			return
		}
	}
	snap := keptcore.LocalSnapshot{
		ID:        keptcore.NewID(),
		Label:     label,
		CreatedAt: time.Now(),
		Count:     keptcore.CountBookmarks(nodes),
		Nodes:     nodes,
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		if silent && len(p.LocalSnapshots) > 0 && nodesContentEqual(p.LocalSnapshots[0].Nodes, nodes) {
			return p
		}
		p.LocalSnapshots = append([]keptcore.LocalSnapshot{snap}, p.LocalSnapshots...)
		limit := p.LocalSnapshotLimit()
		if len(p.LocalSnapshots) > limit {
			p.LocalSnapshots = p.LocalSnapshots[:limit]
		}
		return p
	})
	if !silent {
		m.ToastSuccess("已创建本地快照", label)
	}
}

func (m *AppModel) SetMaxLocalSnapshots(n int) {
	if n < 1 {
		n = 1
	}
	if n > 100 {
		n = 100
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.MaxLocalSnapshots = n
		if len(p.LocalSnapshots) > n {
			p.LocalSnapshots = p.LocalSnapshots[:n]
		}
		return p
	})
}

func (m *AppModel) SetMaxRemoteVersions(n int) {
	if n < 1 {
		n = 1
	}
	if n > 100 {
		n = 100
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.MaxRemoteVersions = n
		return p
	})
	cfg := m.Config.Get()
	if cfg.SyncProvider != keptcore.ProviderWebDAV || !cfg.IsConfigured() {
		return
	}
	m.VersionsBusy.Set(true)
	go func() {
		deleted, err := m.WebDAV.PruneVersions(context.Background(), cfg, n)
		m.Scope.Post(func() {
			m.VersionsBusy.Set(false)
			if err != nil {
				m.ToastError("清理多余远端版本失败", err.Error())
				return
			}
			m.RefreshRemoteVersions()
			if deleted > 0 {
				m.ToastInfo("已清理多余远端版本", fmt.Sprintf("删除了 %d 个旧版本", deleted))
			}
		})
	}()
}

func (m *AppModel) RestoreLocalSnapshot(snap keptcore.LocalSnapshot) {
	if !nodesContentEqual(m.Nodes.Get(), snap.Nodes) {
		m.CreateLocalSnapshot("恢复本地快照前备份", true)
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.DeletedURLs = nil
		p.DeletedFolders = nil
		return p
	})
	m.Nodes.Set(keptcore.CloneNodes(snap.Nodes))
	m.PersistNodes()
	m.RebuildIndex()
	m.appendLog(m.Config.Get().SyncProvider, "restore-local", "ok", "已恢复快照："+snap.Label)
	m.ToastSuccess("已恢复快照", snap.Label)
	if m.Config.Get().IsConfigured() {
		m.PushRemote(false)
	}
}

func (m *AppModel) DeleteLocalSnapshot(id string) {
	m.ConfirmDanger(
		"删除本地快照",
		"确定删除此本地安全快照？删除后无法恢复。",
		"删除快照",
		func() {
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				out := p.LocalSnapshots[:0]
				for _, s := range p.LocalSnapshots {
					if s.ID != id {
						out = append(out, s)
					}
				}
				p.LocalSnapshots = out
				return p
			})
		},
	)
}

func (m *AppModel) DeleteLocalSnapshots(ids []string, onDone func()) {
	if len(ids) == 0 {
		return
	}
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
	}
	count := len(drop)
	title := "删除选中快照"
	msg := fmt.Sprintf("确定删除选中的 %d 个本地安全快照？此操作不可撤销。", count)
	if count == len(m.Metadata.Get().LocalSnapshots) {
		title = "清空本地快照"
		msg = fmt.Sprintf("确定清空全部 %d 个本地安全快照？此操作不可撤销。", count)
	}
	m.ConfirmDanger(
		title,
		msg,
		fmt.Sprintf("删除 (%d)", count),
		func() {
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				out := make([]keptcore.LocalSnapshot, 0, len(p.LocalSnapshots))
				for _, s := range p.LocalSnapshots {
					if !drop[s.ID] {
						out = append(out, s)
					}
				}
				p.LocalSnapshots = out
				return p
			})
			m.ToastInfo("已删除本地快照", fmt.Sprintf("共删除 %d 个快照", count))
			if onDone != nil {
				onDone()
			}
		},
	)
}

func (m *AppModel) ShowDiff(label string, target []keptcore.SyncNode) {
	d := keptcore.Diff(m.Nodes.Get(), target)
	m.DiffLabel.Set(label)
	m.DiffData.Set(&d)
}

func (m *AppModel) RefreshRemoteVersions() {
	cfg := m.Config.Get()
	if cfg.SyncProvider != keptcore.ProviderWebDAV || !cfg.IsConfigured() {
		m.RemoteVersions.Set([]keptcore.WebDavVersionEntry{})
		return
	}
	m.VersionsBusy.Set(true)
	m.VersionsOpStatus.Set("busy")
	go func() {
		list, err := m.WebDAV.ListVersions(context.Background(), cfg)
		m.Scope.Post(func() {
			m.VersionsBusy.Set(false)
			if err != nil {
				m.flashStatus(m.VersionsOpStatus, "error")
				m.ToastError("读取版本列表失败", err.Error())
				return
			}
			limit := m.Metadata.Get().RemoteVersionLimit()
			if len(list) > limit {
				m.RemoteVersions.Set(list[:limit])
				go func(cfg keptcore.SyncConfig, keep int) {
					_, _ = m.WebDAV.PruneVersions(context.Background(), cfg, keep)
				}(cfg, limit)
			} else {
				m.RemoteVersions.Set(list)
			}
			m.flashStatus(m.VersionsOpStatus, "ok")
		})
	}()
}

func (m *AppModel) InspectRemoteVersion(entry keptcore.WebDavVersionEntry) {
	cfg := m.Config.Get()
	m.VersionsBusy.Set(true)
	go func() {
		payload, err := m.WebDAV.PullBookmarks(context.Background(), cfg, keptcore.WebDAVVersionFilePath(entry.File))
		m.Scope.Post(func() {
			m.VersionsBusy.Set(false)
			if err != nil {
				m.ToastError("下载版本失败", err.Error())
				return
			}
			m.ShowDiff(fmt.Sprintf("远端版本 #%d (%s)", entry.DisplaySeq(), entry.File), payload.Bookmarks)
		})
	}()
}

func (m *AppModel) RestoreRemoteVersion(entry keptcore.WebDavVersionEntry) {
	cfg := m.Config.Get()
	m.VersionsBusy.Set(true)
	go func() {
		payload, err := m.WebDAV.PullBookmarks(context.Background(), cfg, keptcore.WebDAVVersionFilePath(entry.File))
		m.Scope.Post(func() {
			m.VersionsBusy.Set(false)
			if err != nil {
				m.ToastError("恢复版本失败", err.Error())
				return
			}
			if !nodesContentEqual(m.Nodes.Get(), payload.Bookmarks) {
				m.CreateLocalSnapshot(fmt.Sprintf("恢复远端 #%d 前备份", entry.DisplaySeq()), true)
			}
			m.ShowDiff(fmt.Sprintf("远端版本 #%d (%s)", entry.DisplaySeq(), entry.File), payload.Bookmarks)
			m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
				p.DeletedURLs = nil
				p.DeletedFolders = nil
				return p
			})
			m.Nodes.Set(payload.Bookmarks)
			m.PersistNodes()
			m.RebuildIndex()
			m.appendLog(keptcore.ProviderWebDAV, "restore", "ok", fmt.Sprintf("已恢复远端版本 #%d", entry.DisplaySeq()))
			m.ToastSuccess("恢复成功", fmt.Sprintf("已恢复到远端版本 #%d", entry.DisplaySeq()))
			if m.Config.Get().IsConfigured() {
				m.PushRemote(false)
			}
		})
	}()
}

func (m *AppModel) DeleteRemoteVersion(entry keptcore.WebDavVersionEntry) {
	m.ConfirmDanger(
		"删除远端版本",
		fmt.Sprintf("确定删除 WebDAV 远端版本 #%d（%s）？此操作不可撤销。", entry.DisplaySeq(), entry.File),
		"永久删除",
		func() {
			cfg := m.Config.Get()
			go func() {
				err := m.WebDAV.DeleteVersion(context.Background(), cfg, entry.File)
				m.Scope.Post(func() {
					if err != nil {
						m.ToastError("删除版本失败", err.Error())
						return
					}
					m.RefreshRemoteVersions()
					m.ToastInfo("已删除远端版本", fmt.Sprintf("#%d", entry.DisplaySeq()))
				})
			}()
		},
	)
}

func (m *AppModel) DeleteRemoteVersions(files []string, onDone func()) {
	cfg := m.Config.Get()
	if cfg.SyncProvider != keptcore.ProviderWebDAV || len(files) == 0 {
		return
	}
	seen := make(map[string]bool, len(files))
	unique := make([]string, 0, len(files))
	for _, f := range files {
		if f != "" && !seen[f] {
			seen[f] = true
			unique = append(unique, f)
		}
	}
	if len(unique) == 0 {
		return
	}
	title := "删除选中版本"
	msg := fmt.Sprintf("确定永久删除选中的 %d 个 WebDAV 远端版本？此操作不可撤销。", len(unique))
	if len(unique) == len(m.RemoteVersions.Get()) {
		title = "清空远端版本"
		msg = fmt.Sprintf("确定永久删除全部 %d 个 WebDAV 远端版本？此操作不可撤销。", len(unique))
	}
	m.ConfirmDanger(
		title,
		msg,
		fmt.Sprintf("删除 (%d)", len(unique)),
		func() {
			m.VersionsBusy.Set(true)
			m.VersionsOpStatus.Set("busy")
			go func() {
				deleted, err := m.WebDAV.DeleteVersions(context.Background(), cfg, unique)
				m.Scope.Post(func() {
					m.VersionsBusy.Set(false)
					if err != nil {
						m.flashStatus(m.VersionsOpStatus, "error")
						if deleted > 0 {
							m.RefreshRemoteVersions()
							m.ToastError("部分远端版本删除失败", fmt.Sprintf("已删除 %d/%d：%s", deleted, len(unique), err.Error()))
						} else {
							m.ToastError("删除远端版本失败", err.Error())
						}
						return
					}
					m.RefreshRemoteVersions()
					m.ToastInfo("已删除远端版本", fmt.Sprintf("共删除 %d 个版本", deleted))
					if onDone != nil {
						onDone()
					}
				})
			}()
		},
	)
}

func (m *AppModel) VisibleSyncLogs() []keptcore.SyncLogEntry {
	all := m.Metadata.Get().SyncLogs
	out := make([]keptcore.SyncLogEntry, 0, len(all))
	for _, l := range all {
		if l.Status == "ok" && (strings.Contains(l.Summary, "已是最新") || strings.Contains(l.Summary, "无变更") || strings.Contains(l.Summary, "已跳过")) {
			continue
		}
		out = append(out, l)
	}
	return out
}

func (m *AppModel) appendLog(provider keptcore.SyncProvider, mode, status, summary string) {
	entry := keptcore.SyncLogEntry{
		ID:       keptcore.NewID(),
		Time:     time.Now(),
		Provider: provider,
		Mode:     mode,
		Status:   status,
		Summary:  summary,
	}
	m.UpdateMetadata(func(p keptcore.LocalMetadata) keptcore.LocalMetadata {
		p.SyncLogs = append([]keptcore.SyncLogEntry{entry}, p.SyncLogs...)
		if len(p.SyncLogs) > 100 {
			p.SyncLogs = p.SyncLogs[:100]
		}
		return p
	})
}

func (m *AppModel) SyncFooterText() string {
	switch m.SyncState.Get() {
	case SyncBusy:
		if lbl := m.SyncLabel.Get(); lbl != "" {
			return lbl
		}
		return "正在同步…"
	case SyncError:
		return "同步异常，点击查看"
	}
	if !m.Config.Get().IsConfigured() {
		return "未配置同步 · 仅本地"
	}
	ts := m.Metadata.Get().LastSyncDate
	if ts == nil {
		return "已配置 · 待同步"
	}
	d := time.Since(*ts)
	switch {
	case d < time.Minute:
		return "刚刚同步"
	case d < time.Hour:
		return fmt.Sprintf("已同步 %d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("已同步 %d 小时前", int(d.Hours()))
	default:
		return "同步于 " + ts.Local().Format("01-02 15:04")
	}
}
