package keptcore

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// NewID generates a compact random hex identifier for local UI tracking.
func NewID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// SyncNode matches GistBookmarkSync's recursive bookmark tree wire format.
// ID is local-only and omitted from JSON so exported payloads stay identical to the extension.
type SyncNode struct {
	ID       string     `json:"-"`
	Title    string     `json:"title"`
	URL      string     `json:"url,omitempty"`
	Children []SyncNode `json:"children,omitempty"`
}

func (n SyncNode) IsBookmark() bool { return n.URL != "" }
func (n SyncNode) IsFolder() bool   { return n.URL == "" }

// MarshalJSON guarantees folders always emit "children":[] (even empty) and bookmarks never emit children.
func (n SyncNode) MarshalJSON() ([]byte, error) {
	if n.URL != "" {
		return json.Marshal(struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		}{Title: n.Title, URL: n.URL})
	}
	children := n.Children
	if children == nil {
		children = []SyncNode{}
	}
	return json.Marshal(struct {
		Title    string     `json:"title"`
		Children []SyncNode `json:"children"`
	}{Title: n.Title, Children: children})
}

func (n *SyncNode) UnmarshalJSON(data []byte) error {
	var raw struct {
		Title    string     `json:"title"`
		URL      *string    `json:"url"`
		Children []SyncNode `json:"children"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	n.ID = NewID()
	if raw.URL != nil {
		n.URL = *raw.URL
		if strings.TrimSpace(raw.Title) != "" {
			n.Title = raw.Title
		} else {
			n.Title = *raw.URL
		}
		n.Children = nil
		return nil
	}
	n.URL = ""
	if strings.TrimSpace(raw.Title) != "" {
		n.Title = raw.Title
	} else {
		n.Title = "Untitled"
	}
	if raw.Children == nil {
		n.Children = []SyncNode{}
	} else {
		n.Children = raw.Children
	}
	return nil
}

// BookmarkPayload is the top-level JSON document synced to WebDAV / Gist.
type BookmarkPayload struct {
	Browser    string     `json:"browser,omitempty"`
	Version    string     `json:"version,omitempty"`
	CreateDate float64    `json:"createDate,omitempty"`
	Bookmarks  []SyncNode `json:"bookmarks"`
}

func (p *BookmarkPayload) UnmarshalJSON(data []byte) error {
	var raw struct {
		Browser    string          `json:"browser"`
		Version    json.RawMessage `json:"version"`
		CreateDate float64         `json:"createDate"`
		Bookmarks  []SyncNode      `json:"bookmarks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.Browser = raw.Browser
	p.CreateDate = raw.CreateDate
	p.Bookmarks = raw.Bookmarks
	if p.Bookmarks == nil {
		p.Bookmarks = []SyncNode{}
	}
	if len(raw.Version) > 0 {
		var s string
		if err := json.Unmarshal(raw.Version, &s); err == nil {
			p.Version = s
		} else {
			var i int
			if err := json.Unmarshal(raw.Version, &i); err == nil {
				p.Version = strconv.Itoa(i)
			} else {
				var f float64
				if err := json.Unmarshal(raw.Version, &f); err == nil {
					p.Version = strconv.FormatFloat(f, 'f', -1, 64)
				}
			}
		}
	}
	return nil
}

func NewBookmarkPayload(nodes []SyncNode) BookmarkPayload {
	return BookmarkPayload{
		Browser:    "Kept/1.0 (NSGo)",
		Version:    "1.0.0",
		CreateDate: float64(time.Now().UnixMilli()),
		Bookmarks:  nodes,
	}
}

// BookmarkItem is a flattened view of a bookmark for lists, search and detail views.
type BookmarkItem struct {
	ID               string
	Title            string
	URL              string
	FolderComponents []string
	FolderPath       string
}

func (b BookmarkItem) Host() string {
	u, err := url.Parse(b.URL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func (b BookmarkItem) DisplayFolder() string {
	if len(b.FolderComponents) == 0 {
		return "根目录"
	}
	return b.FolderComponents[len(b.FolderComponents)-1]
}

func (b BookmarkItem) Monogram() string {
	for _, r := range strings.TrimSpace(b.Title) {
		return strings.ToUpper(string(r))
	}
	for _, r := range b.Host() {
		return strings.ToUpper(string(r))
	}
	return "B"
}

// FolderSummary represents a folder node with recursive bookmark counts.
type FolderSummary struct {
	Path        string
	Components  []string
	Name        string
	Depth       int
	DirectCount int
	TotalCount  int
	Children    []FolderSummary
}

// WebDavVersionEntry matches GistBookmarkSync's versions/index.json entry.
type WebDavVersionEntry struct {
	File      string `json:"file"`
	Timestamp string `json:"timestamp"`
	Count     int    `json:"count,omitempty"`
	Seq       int    `json:"seq,omitempty"`
}

func (v WebDavVersionEntry) DisplaySeq() int {
	if v.Seq > 0 {
		return v.Seq
	}
	name := strings.TrimPrefix(v.File, "bookmark-")
	var digits strings.Builder
	for _, r := range name {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		} else {
			break
		}
	}
	if i, err := strconv.Atoi(digits.String()); err == nil {
		return i
	}
	return 0
}

func (v WebDavVersionEntry) ParsedTime() time.Time {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, v.Timestamp); err == nil {
			return t
		}
	}
	return time.Time{}
}

// LocalSnapshot is a local safety snapshot created before merge/restore or manually by user.
type LocalSnapshot struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	CreatedAt time.Time  `json:"createdAt"`
	Count     int        `json:"count"`
	Nodes     []SyncNode `json:"nodes"`
}

type MovedBookmark struct {
	Title      string
	URL        string
	FromFolder string
	ToFolder   string
}

type BookmarkDiff struct {
	Added   []BookmarkItem
	Removed []BookmarkItem
	Moved   []MovedBookmark
}

func (d BookmarkDiff) Empty() bool {
	return len(d.Added) == 0 && len(d.Removed) == 0 && len(d.Moved) == 0
}

func (d BookmarkDiff) Summary() string {
	if d.Empty() {
		return "与当前本地书签完全一致"
	}
	var parts []string
	if len(d.Added) > 0 {
		parts = append(parts, fmt.Sprintf("+%d 新增", len(d.Added)))
	}
	if len(d.Removed) > 0 {
		parts = append(parts, fmt.Sprintf("-%d 移除", len(d.Removed)))
	}
	if len(d.Moved) > 0 {
		parts = append(parts, fmt.Sprintf("↻%d 移动", len(d.Moved)))
	}
	return strings.Join(parts, " · ")
}

type SyncProvider string

const (
	ProviderWebDAV SyncProvider = "webdav"
	ProviderGist   SyncProvider = "gist"
)

func (p SyncProvider) DisplayName() string {
	if p == ProviderGist {
		return "GitHub Gist"
	}
	return "WebDAV"
}

// SyncConfig is 100% compatible with GistBookmarkSync's exported bookmark-sync-config.json.
type SyncConfig struct {
	SyncProvider            SyncProvider `json:"syncProvider"`
	GitHubToken             string       `json:"githubToken"`
	GistID                  string       `json:"gistId"`
	GistFileName            string       `json:"gistFileName"`
	WebDAVURL               string       `json:"webdavUrl"`
	WebDAVProtocol          string       `json:"webdavProtocol"`
	WebDAVUsername          string       `json:"webdavUsername"`
	WebDAVPassword          string       `json:"webdavPassword"`
	SyncIntervalMinutes     int          `json:"syncIntervalMinutes"`
	AdvancedBackupEnabled   bool         `json:"advancedBackupEnabled"`
	AdvancedConcurrentSync  bool         `json:"advancedConcurrentSync"`
	AdvancedBackupProvider  string       `json:"advancedBackupProvider"`
	AdvancedBackupStartHour int          `json:"advancedBackupStartHour"`
	AdvancedBackupEndHour   int          `json:"advancedBackupEndHour"`
	AdvancedBackupCount     int          `json:"advancedBackupCount"`
	HiddenHosts             []string     `json:"hiddenHosts"`
}

func DefaultSyncConfig() SyncConfig {
	return SyncConfig{
		SyncProvider:            ProviderWebDAV,
		GistFileName:            "bookmarks",
		WebDAVProtocol:          "https",
		AdvancedBackupStartHour: 9,
		AdvancedBackupEndHour:   18,
		AdvancedBackupCount:     3,
		HiddenHosts:             []string{},
	}
}

func (c SyncConfig) NormalizedWebDAVBaseURL() string {
	trimmed := strings.TrimSpace(c.WebDAVURL)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return strings.TrimRight(trimmed, "/")
	}
	scheme := "https"
	if strings.EqualFold(c.WebDAVProtocol, "http") {
		scheme = "http"
	}
	return scheme + "://" + strings.TrimRight(trimmed, "/")
}

func (c SyncConfig) IsConfigured() bool {
	if c.SyncProvider == ProviderGist {
		return strings.TrimSpace(c.GitHubToken) != "" &&
			strings.TrimSpace(c.GistID) != "" &&
			strings.TrimSpace(c.GistFileName) != ""
	}
	return c.NormalizedWebDAVBaseURL() != ""
}

func (c SyncConfig) IsHiddenURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	for _, entry := range c.HiddenHosts {
		p := strings.ToLower(strings.TrimSpace(entry))
		if p == "" {
			continue
		}
		if host == p || strings.HasSuffix(host, "."+p) {
			return true
		}
	}
	return false
}

type SyncLogEntry struct {
	ID       string       `json:"id"`
	Time     time.Time    `json:"time"`
	Provider SyncProvider `json:"provider"`
	Mode     string       `json:"mode"`
	Status   string       `json:"status"` // ok / error
	Summary  string       `json:"summary"`
}

type ClipboardEntry struct {
	URL        string    `json:"url"`
	Title      string    `json:"title"`
	CapturedAt time.Time `json:"capturedAt"`
	Dismissed  bool      `json:"dismissed"`
}

func (e ClipboardEntry) Host() string {
	u, err := url.Parse(e.URL)
	if err != nil || u.Hostname() == "" {
		return e.URL
	}
	return strings.ToLower(u.Hostname())
}

// LocalMetadata holds app-only metadata without polluting GistBookmarkSync payloads.
type LocalMetadata struct {
	Notes                       map[string]string    `json:"notes"`
	AddedAt                     map[string]time.Time `json:"addedAt"`
	DeletedURLs                 map[string]time.Time `json:"deletedUrls,omitempty"`
	DeletedFolders              map[string]time.Time `json:"deletedFolders,omitempty"`
	ClipboardInbox              []ClipboardEntry     `json:"clipboardInbox"`
	LocalSnapshots              []LocalSnapshot      `json:"localSnapshots"`
	SyncLogs                    []SyncLogEntry       `json:"syncLogs"`
	LastSyncDate                *time.Time           `json:"lastSyncDate,omitempty"`
	LastSyncSummary             string               `json:"lastSyncSummary"`
	LastSyncedHash              string               `json:"lastSyncedHash,omitempty"`
	Appearance                  string               `json:"appearance"` // system / light / dark
	ClipboardMonitorEnabled     bool                 `json:"clipboardMonitorEnabled"`
	IgnoreExistingClipboardURLs bool                 `json:"ignoreExistingClipboardURLs"`
	AutoFetchTitle              bool                 `json:"autoFetchTitle"`
	InlinePreviewExpanded       bool                 `json:"inlinePreviewExpanded"`
	ShowFavicons                bool                 `json:"showFavicons"`
	AutoSyncOnChange            bool                 `json:"autoSyncOnChange"`
	GlobalHotkeyEnabled         bool                 `json:"globalHotkeyEnabled"`
	GlobalShortcut              string               `json:"globalShortcut"`
	ShowTrayIcon                bool                 `json:"showTrayIcon"`
	DockMode                    string               `json:"dockMode,omitempty"` // "dock" (default) | "tray"
	MaxLocalSnapshots           int                  `json:"maxLocalSnapshots,omitempty"`
	MaxRemoteVersions           int                  `json:"maxRemoteVersions,omitempty"`
	RecentFolders               []string             `json:"recentFolders"`
	SidebarWidth                float32              `json:"sidebarWidth"`
	ListWidth                   float32              `json:"listWidth"`
}

func DefaultMetadata() LocalMetadata {
	return LocalMetadata{
		Notes:                       map[string]string{},
		AddedAt:                     map[string]time.Time{},
		ClipboardInbox:              []ClipboardEntry{},
		LocalSnapshots:              []LocalSnapshot{},
		SyncLogs:                    []SyncLogEntry{},
		LastSyncSummary:             "尚未同步",
		Appearance:                  "system",
		ClipboardMonitorEnabled:     true,
		IgnoreExistingClipboardURLs: true,
		AutoFetchTitle:              true,
		InlinePreviewExpanded:       false,
		ShowFavicons:                true,
		AutoSyncOnChange:            false,
		GlobalHotkeyEnabled:         true,
		GlobalShortcut:              "mod+shift+b",
		ShowTrayIcon:                true,
		MaxLocalSnapshots:           8,
		MaxRemoteVersions:           10,
		RecentFolders:               []string{},
		SidebarWidth:                232,
		ListWidth:                   308,
	}
}

func (m LocalMetadata) LocalSnapshotLimit() int {
	if m.MaxLocalSnapshots > 0 {
		return m.MaxLocalSnapshots
	}
	return 8
}

func (m LocalMetadata) RemoteVersionLimit() int {
	if m.MaxRemoteVersions > 0 {
		return m.MaxRemoteVersions
	}
	return 10
}
