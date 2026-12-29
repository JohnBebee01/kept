package keptcore

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCompressionRoundTripAndCompat(t *testing.T) {
	nodes := []SyncNode{
		{
			Title: "书签栏",
			Children: []SyncNode{
				{Title: "GoVault 原生客户端", URL: "https://github.com/txchen/govault"},
				{Title: "NSGo", URL: "https://github.com/nsgo-dev/nsgo"},
			},
		},
	}
	encoded, err := CompressPayload(NewBookmarkPayload(nodes))
	if err != nil {
		t.Fatalf("CompressPayload failed: %v", err)
	}
	if !strings.HasPrefix(encoded, "GZIP:") {
		t.Fatalf("expected GZIP: prefix, got %q", encoded[:10])
	}
	var decoded BookmarkPayload
	if err := DecompressText(encoded, &decoded); err != nil {
		t.Fatalf("DecompressText failed: %v", err)
	}
	if got := CountBookmarks(decoded.Bookmarks); got != 2 {
		t.Fatalf("want 2 bookmarks, got %d", got)
	}
	if decoded.Bookmarks[0].Children[0].Title != "GoVault 原生客户端" {
		t.Fatalf("UTF-8 mismatch: %q", decoded.Bookmarks[0].Children[0].Title)
	}

	plain := `{"browser":"Chrome","version":2,"createDate":1700000000,"bookmarks":[{"title":"Apple","url":"https://apple.com"}]}`
	var p1 BookmarkPayload
	if err := DecompressBytes([]byte(plain), &p1); err != nil {
		t.Fatalf("plain JSON decode failed: %v", err)
	}
	if p1.Version != "2" {
		t.Fatalf("expected version \"2\", got %q", p1.Version)
	}

	var rawBuf bytes.Buffer
	gw := gzip.NewWriter(&rawBuf)
	_, _ = gw.Write([]byte(plain))
	_ = gw.Close()
	var p2 BookmarkPayload
	if err := DecompressBytes(rawBuf.Bytes(), &p2); err != nil {
		t.Fatalf("raw gzip decode failed: %v", err)
	}
	if p2.Bookmarks[0].URL != "https://apple.com" {
		t.Fatalf("unexpected url: %q", p2.Bookmarks[0].URL)
	}
}

func TestTreeMergeDiffSuggestAndCRUD(t *testing.T) {
	local := []SyncNode{
		{
			ID:    "f1",
			Title: "书签栏",
			Children: []SyncNode{
				{
					ID:    "f2",
					Title: "开发",
					Children: []SyncNode{
						{ID: "b1", Title: "GitHub", URL: "https://github.com/txchen/govault"},
						{ID: "b2", Title: "NSGo", URL: "https://github.com/nsgo-dev/nsgo"},
					},
				},
			},
		},
	}
	remote := []SyncNode{
		{
			Title: "书签栏",
			Children: []SyncNode{
				{
					Title: "开发",
					Children: []SyncNode{
						{Title: "GitHub", URL: "https://github.com/txchen/govault"},
						{Title: "Swift", URL: "https://swift.org"},
					},
				},
				{Title: "Apple", URL: "https://apple.com"},
			},
		},
	}

	merged := MergeNodeLists(local, remote)
	if got := CountBookmarks(merged); got != 4 {
		t.Fatalf("want 4 merged bookmarks, got %d", got)
	}

	diff := Diff(local, remote)
	if len(diff.Added) != 2 || len(diff.Removed) != 1 {
		t.Fatalf("unexpected diff: added=%d removed=%d moved=%d", len(diff.Added), len(diff.Removed), len(diff.Moved))
	}

	if sug := SuggestFolder("https://github.com/apple/swift", local); sug != "书签栏 / 开发" {
		t.Fatalf("expected folder suggestion '书签栏 / 开发', got %q", sug)
	}

	added := AddBookmark(&local, "Go", "https://go.dev/", "书签栏 / 语言")
	if !MoveBookmark(&local, added.ID, "书签栏 / 工具") {
		t.Fatal("MoveBookmark failed")
	}
	if !RenameFolder(&local, "书签栏 / 工具", "工具箱") {
		t.Fatal("RenameFolder failed")
	}
	_ = AddBookmark(&local, "Go Dup", "https://go.dev", "书签栏")
	if !DuplicateURLKeys(local)["https://go.dev"] {
		t.Fatal("expected duplicate detection for https://go.dev")
	}
}

func TestClipboardAndTitle(t *testing.T) {
	if u, ok := ExtractURL("看看这个链接 https://github.com/nsgo-dev/nsgo，很好用"); !ok || u != "https://github.com/nsgo-dev/nsgo" {
		t.Fatalf("ExtractURL failed: %q %v", u, ok)
	}
	if _, ok := ExtractURL("普通文本无链接"); ok {
		t.Fatal("should reject plain text")
	}
	if _, ok := ExtractURL("ftp://example.com/a"); ok {
		t.Fatal("should reject ftp URL")
	}
	if got := ExtractHTMLTitle("<html><head><title>Go &amp; NSGo\n</title></head></html>"); got != "Go & NSGo" {
		t.Fatalf("unexpected title: %q", got)
	}
}

func TestConfigAndWebDAVSync(t *testing.T) {
	tmp := t.TempDir()
	store := NewStore(tmp)
	cfg := DefaultSyncConfig()
	cfg.WebDAVURL = "pan.example.invalid"
	cfg.HiddenHosts = []string{"192.168.1.10", "internal.example"}
	if err := store.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	info, err := os.Stat(store.ConfigPath())
	if err != nil {
		t.Fatalf("stat config failed: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 config perm, got %o", info.Mode().Perm())
	}
	if !cfg.IsHiddenURL("http://192.168.1.10:8080/admin") || !cfg.IsHiddenURL("https://sub.internal.example/x") {
		t.Fatal("hiddenHosts match failed")
	}
	if cfg.IsHiddenURL("https://github.com/txchen/govault") {
		t.Fatal("github.com should not be hidden")
	}

	// Verify real downloaded config schema without printing any secret.
	realPath := filepath.Join(os.Getenv("HOME"), "Downloads", "bookmark-sync-config.json")
	if _, err := os.Stat(realPath); err == nil {
		realCfg, err := NewStore(t.TempDir()).ImportConfigFile(realPath)
		if err != nil {
			t.Fatalf("real config import failed: %v", err)
		}
		if !realCfg.IsConfigured() {
			t.Fatal("real config should be configured")
		}
	}

	// Mock WebDAV server
	var mu sync.Mutex
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			files[r.URL.Path] = body
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			data, ok := files[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	wdCfg := DefaultSyncConfig()
	wdCfg.WebDAVURL = srv.URL
	wdCfg.WebDAVUsername = "u"
	wdCfg.WebDAVPassword = "p"
	client := NewWebDAVClient()
	nodes := []SyncNode{{Title: "书签栏", Children: []SyncNode{{Title: "NSGo", URL: "https://nsgo.dev"}}}}

	res1, err := client.PushBookmarks(context.Background(), wdCfg, nodes, false)
	if err != nil || res1.Skipped || res1.Version == nil || res1.Version.DisplaySeq() != 1 {
		t.Fatalf("first push unexpected: res=%+v err=%v", res1, err)
	}
	res2, err := client.PushBookmarks(context.Background(), wdCfg, nodes, false)
	if err != nil || !res2.Skipped {
		t.Fatalf("second identical push should be skipped: res=%+v err=%v", res2, err)
	}
	pulled, err := client.PullBookmarks(context.Background(), wdCfg, WebDAVBookmarksPath)
	if err != nil || CountBookmarks(pulled.Bookmarks) != 1 {
		t.Fatalf("pull failed: %v", err)
	}
	versions, err := client.ListVersions(context.Background(), wdCfg)
	if err != nil || len(versions) != 1 {
		t.Fatalf("expected 1 version, got %d (err=%v)", len(versions), err)
	}
	if err := client.DeleteVersion(context.Background(), wdCfg, versions[0].File); err != nil {
		t.Fatalf("delete version failed: %v", err)
	}
	versionsAfter, err := client.ListVersions(context.Background(), wdCfg)
	if err != nil || len(versionsAfter) != 0 {
		t.Fatalf("expected 0 versions after delete, got %d", len(versionsAfter))
	}
}

func TestHealthHelpers(t *testing.T) {
	cleaned, changed := CleanURLTrackingParams("https://example.com/post?id=42&utm_source=x&spm=a1")
	if !changed || cleaned != "https://example.com/post?id=42" {
		t.Fatalf("unexpected cleaned url: %q (changed=%v)", cleaned, changed)
	}
	sub := BookmarkItem{URL: "https://github.com/txchen/govault/releases"}.DisplaySubtitle()
	if sub != "github.com · txchen/govault" {
		t.Fatalf("unexpected github subtitle: %q", sub)
	}
	nodes := []SyncNode{
		{Title: "空目录", Children: []SyncNode{}},
		{Title: "书签栏", Children: []SyncNode{
			{ID: "1", Title: "A", URL: "https://dup.example/"},
			{ID: "2", Title: "B", URL: "https://dup.example"},
			{ID: "3", Title: "LAN", URL: "http://10.168.1.188:9000/"},
		}},
	}
	if len(FindEmptyFolders(nodes)) != 1 {
		t.Fatalf("expected 1 empty folder")
	}
	if len(BuildDuplicateGroups(nodes)) != 1 {
		t.Fatalf("expected 1 duplicate group")
	}
	if hosts := FindUnhiddenPrivateHosts(nodes, DefaultSyncConfig()); len(hosts) != 1 || hosts[0].Host != "10.168.1.188" {
		t.Fatalf("unexpected lan hosts: %+v", hosts)
	}
}

func TestWebDAVConcurrentETagAndImmutableVersions(t *testing.T) {
	type fileEntry struct {
		body []byte
		etag string
	}
	var mu sync.Mutex
	files := map[string]fileEntry{}
	etagSeq := 0
	nextETag := func() string {
		etagSeq++
		return fmt.Sprintf(`"v%d"`, etagSeq)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			mu.Lock()
			f, ok := files[p]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("ETag", f.etag)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(f.body)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			ifMatch := strings.TrimSpace(r.Header.Get("If-Match"))
			ifNoneMatch := strings.TrimSpace(r.Header.Get("If-None-Match"))
			mu.Lock()
			cur, exists := files[p]
			if ifNoneMatch == "*" && exists {
				mu.Unlock()
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			if ifMatch != "" && exists && cur.etag != ifMatch {
				mu.Unlock()
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			files[p] = fileEntry{body: body, etag: nextETag()}
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			mu.Lock()
			delete(files, p)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	client := NewWebDAVClient()
	cfg := SyncConfig{SyncProvider: ProviderWebDAV, WebDAVURL: srv.URL}
	ctx := context.Background()

	nodesA := []SyncNode{{ID: "a-1", Title: "Alpha", URL: "https://a.example"}}
	nodesB := []SyncNode{{ID: "b-1", Title: "Beta", URL: "https://b.example"}}
	nodesC := []SyncNode{{ID: "c-1", Title: "Gamma", URL: "https://c.example"}}

	// Simulate 3 clients (macOS, iOS, Chrome) pushing concurrently.
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for _, set := range [][]SyncNode{nodesA, nodesB, nodesC} {
		wg.Add(1)
		go func(n []SyncNode) {
			defer wg.Done()
			if _, err := client.PushBookmarks(ctx, cfg, n, true); err != nil {
				errs <- err
			}
		}(set)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent push failed: %v", err)
	}

	versions, err := client.ListVersions(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 3 {
		t.Fatalf("expected all 3 concurrent versions preserved in index.json, got %d: %+v", len(versions), versions)
	}
	seenFiles := map[string]bool{}
	for _, v := range versions {
		if seenFiles[v.File] {
			t.Fatalf("duplicate version filename: %s", v.File)
		}
		seenFiles[v.File] = true
		if v.DisplaySeq() <= 0 {
			t.Fatalf("invalid DisplaySeq for %s: %d", v.File, v.DisplaySeq())
		}
		// Ensure DisplaySeq ignores random hex digits in bookmark-N-xxxx.json.
		legacy := WebDavVersionEntry{File: "bookmark-4-a9f2.json"}
		if legacy.DisplaySeq() != 4 {
			t.Fatalf("DisplaySeq parsed wrong seq for bookmark-4-a9f2.json: %d", legacy.DisplaySeq())
		}
	}

	// Verify idempotent push skips when content matches semantically (different IDs).
	latest, err := client.PullBookmarks(ctx, cfg, WebDAVBookmarksPath)
	if err != nil {
		t.Fatal(err)
	}
	shuffled := CloneNodes(latest.Bookmarks)
	for i := range shuffled {
		shuffled[i].ID = "different-id-" + fmt.Sprint(i)
	}
	res, err := client.PushBookmarks(ctx, cfg, shuffled, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped {
		t.Fatalf("expected push to be skipped for semantically identical content")
	}

	// Verify bulk DeleteVersions works with ETag enabled.
	delCount, err := client.DeleteVersions(ctx, cfg, []string{versions[0].File, versions[1].File})
	if err != nil || delCount != 2 {
		t.Fatalf("DeleteVersions failed: deleted=%d err=%v", delCount, err)
	}
	remaining, err := client.ListVersions(ctx, cfg)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("expected 1 remaining version, got %d err=%v", len(remaining), err)
	}
}

func TestComputeContentHashIgnoresIDsAndOrder(t *testing.T) {
	a := []SyncNode{
		{ID: "id-1", Title: "Folder", Children: []SyncNode{
			{ID: "b-1", Title: "Alpha", URL: "https://a.example"},
			{ID: "b-2", Title: "Beta", URL: "https://b.example"},
		}},
		{ID: "id-empty", Title: "Empty", Children: nil},
	}
	b := []SyncNode{
		{ID: "other-empty", Title: "Empty", Children: []SyncNode{}},
		{ID: "other-folder", Title: "Folder", Children: []SyncNode{
			{ID: "x-2", Title: "Beta", URL: "https://b.example"},
			{ID: "x-1", Title: "Alpha", URL: "https://a.example"},
		}},
	}
	ha, err := ComputeContentHash(a)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := ComputeContentHash(b)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("expected identical canonical hash, got %s vs %s", ha, hb)
	}

	c := CloneNodes(b)
	c[1].Children[0].Title = "Beta Renamed"
	hc, err := ComputeContentHash(c)
	if err != nil {
		t.Fatal(err)
	}
	if hc == ha {
		t.Fatalf("expected different hash after title rename")
	}
}

func TestCheckDomainsFallbackToSampleURLAndClassify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path == "/docs/intro" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	items := []BookmarkItem{
		{ID: "1", Title: "Docs", URL: srv.URL + "/docs/intro"},
	}
	res := CheckDomains(context.Background(), items, LinkCheckOptions{
		SkipIPAddresses: false,
		Timeout:         3 * time.Second,
		Concurrency:     1,
	}, nil)
	if len(res) != 1 {
		t.Fatalf("expected 1 domain result, got %d", len(res))
	}
	if res[0].Status != LinkOK {
		t.Fatalf("expected LinkOK via sample URL fallback when / returns 404, got %v (%s)", res[0].Status, res[0].Reason)
	}

	if s, _ := classifyHTTPStatus(502); s != LinkWarn {
		t.Fatalf("expected 502 to be LinkWarn, got %v", s)
	}
	if s, _ := classifyHTTPStatus(522); s != LinkWarn {
		t.Fatalf("expected Cloudflare 522 to be LinkWarn, got %v", s)
	}
	if s, _ := classifyHTTPStatus(999); s != LinkWarn {
		t.Fatalf("expected 999 to be LinkWarn, got %v", s)
	}
	if s, _ := classifyHTTPStatus(404); s != LinkBroken {
		t.Fatalf("expected 404 to be LinkBroken, got %v", s)
	}
}

func TestFilterTombstones(t *testing.T) {
	now := time.Now()
	nodes := []SyncNode{
		{
			ID:    "f1",
			Title: "书签栏",
			Children: []SyncNode{
				{ID: "b1", Title: "Keep", URL: "https://keep.example.com"},
				{ID: "b2", Title: "Dead", URL: "https://dead.example.com/"},
				{
					ID:    "f2",
					Title: "Temp",
					Children: []SyncNode{
						{ID: "b3", Title: "InsideDeadFolder", URL: "https://inside.example.com"},
					},
				},
			},
		},
	}
	filtered := FilterTombstones(
		nodes,
		map[string]time.Time{CanonicalURLKey("https://dead.example.com"): now},
		map[string]time.Time{"书签栏 / Temp": now},
	)
	items := FlattenBookmarks(filtered)
	if len(items) != 1 || items[0].URL != "https://keep.example.com" {
		t.Fatalf("expected only keep.example.com, got %+v", items)
	}
}
