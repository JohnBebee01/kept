package keptcore

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

var errWebDAVPrecondition = errors.New("WebDAV precondition failed (412)")

func randomHex4() string {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%04x", time.Now().UnixNano()&0xffff)
	}
	return hex.EncodeToString(b[:])
}

const (
	WebDAVBookmarksPath     = "gist-bookmark-sync/bookmarks.json"
	WebDAVVersionsIndexPath = "gist-bookmark-sync/versions/index.json"
)

func WebDAVVersionFilePath(fileName string) string {
	return "gist-bookmark-sync/versions/" + fileName
}

type WebDAVClient struct {
	HTTP *http.Client
}

func NewWebDAVClient() *WebDAVClient {
	return &WebDAVClient{HTTP: &http.Client{Timeout: 25 * time.Second}}
}

func (c *WebDAVClient) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 25 * time.Second}
}

func (c *WebDAVClient) buildURL(cfg SyncConfig, path string) (string, error) {
	base := cfg.NormalizedWebDAVBaseURL()
	if base == "" {
		return "", errors.New("请先配置 WebDAV 地址")
	}
	cleanPath := strings.TrimLeft(path, "/")
	if cleanPath == "" {
		return base, nil
	}
	return base + "/" + cleanPath, nil
}

func applyBasicAuth(req *http.Request, cfg SyncConfig) {
	if cfg.WebDAVUsername != "" || cfg.WebDAVPassword != "" {
		token := base64.StdEncoding.EncodeToString([]byte(cfg.WebDAVUsername + ":" + cfg.WebDAVPassword))
		req.Header.Set("Authorization", "Basic "+token)
	}
}

func mapWebDAVStatus(code int, action string) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == 401 || code == 403:
		return fmt.Errorf("WebDAV 认证失败（HTTP %d），请检查账号或密码", code)
	case code == 404:
		return fmt.Errorf("%s不存在（HTTP 404）", action)
	default:
		return fmt.Errorf("%s失败（HTTP %d）", action, code)
	}
}

func (c *WebDAVClient) TestConnection(ctx context.Context, cfg SyncConfig) (bool, error) {
	target, err := c.buildURL(cfg, WebDAVBookmarksPath)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false, err
	}
	applyBasicAuth(req, cfg)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return false, fmt.Errorf("WebDAV 连接失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 404 {
		return false, nil
	}
	if err := mapWebDAVStatus(resp.StatusCode, "WebDAV 连接校验"); err != nil {
		return false, err
	}
	return true, nil
}

func (c *WebDAVClient) EnsureDirectories(ctx context.Context, cfg SyncConfig, filePath string) error {
	trimmed := strings.Trim(filePath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) <= 1 {
		return nil
	}
	current := ""
	for _, seg := range parts[:len(parts)-1] {
		if current == "" {
			current = seg
		} else {
			current = current + "/" + seg
		}
		dirURL, err := c.buildURL(cfg, current+"/")
		if err != nil {
			return err
		}
		probe, err := http.NewRequestWithContext(ctx, "PROPFIND", dirURL, nil)
		if err != nil {
			return err
		}
		probe.Header.Set("Depth", "0")
		applyBasicAuth(probe, cfg)
		resp, err := c.httpClient().Do(probe)
		if err != nil {
			return fmt.Errorf("WebDAV 目录校验失败：%w", err)
		}
		code := resp.StatusCode
		_ = resp.Body.Close()
		if code == 401 || code == 403 {
			return mapWebDAVStatus(code, "WebDAV 目录校验")
		}
		if code == 404 {
			mk, err := http.NewRequestWithContext(ctx, "MKCOL", dirURL, nil)
			if err != nil {
				return err
			}
			applyBasicAuth(mk, cfg)
			mkResp, err := c.httpClient().Do(mk)
			if err != nil {
				return fmt.Errorf("创建 WebDAV 目录失败：%w", err)
			}
			mkCode := mkResp.StatusCode
			_ = mkResp.Body.Close()
			if mkCode != 405 && (mkCode < 200 || mkCode >= 300) {
				return mapWebDAVStatus(mkCode, "创建 WebDAV 目录 "+current)
			}
		}
	}
	return nil
}

func (c *WebDAVClient) PullBookmarks(ctx context.Context, cfg SyncConfig, path string) (BookmarkPayload, error) {
	payload, _, err := c.pullBookmarksWithETag(ctx, cfg, path)
	return payload, err
}

func (c *WebDAVClient) pullBookmarksWithETag(ctx context.Context, cfg SyncConfig, path string) (BookmarkPayload, string, error) {
	if path == "" {
		path = WebDAVBookmarksPath
	}
	target, err := c.buildURL(cfg, path)
	if err != nil {
		return BookmarkPayload{}, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return BookmarkPayload{}, "", err
	}
	applyBasicAuth(req, cfg)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return BookmarkPayload{}, "", fmt.Errorf("拉取 WebDAV 失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := mapWebDAVStatus(resp.StatusCode, "拉取 WebDAV 书签"); err != nil {
		return BookmarkPayload{}, "", err
	}
	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return BookmarkPayload{}, "", err
	}
	var payload BookmarkPayload
	if err := DecompressBytes(data, &payload); err != nil {
		return BookmarkPayload{}, "", err
	}
	EnsureNodeIDs(payload.Bookmarks)
	return payload, etag, nil
}

type PushResult struct {
	Skipped bool
	Count   int
	Version *WebDavVersionEntry
}

func (c *WebDAVClient) PushBookmarks(ctx context.Context, cfg SyncConfig, nodes []SyncNode, force bool) (PushResult, error) {
	return c.PushBookmarksWithLimit(ctx, cfg, nodes, force, 10)
}

func (c *WebDAVClient) PushBookmarksWithLimit(ctx context.Context, cfg SyncConfig, nodes []SyncNode, force bool, maxVersions int) (PushResult, error) {
	if maxVersions <= 0 {
		maxVersions = 10
	}
	if err := c.EnsureDirectories(ctx, cfg, WebDAVBookmarksPath); err != nil {
		return PushResult{}, err
	}
	localHash, err := ComputeContentHash(nodes)
	if err != nil {
		return PushResult{}, err
	}
	var ifMatch string
	if !force {
		if remote, etag, err := c.pullBookmarksWithETag(ctx, cfg, WebDAVBookmarksPath); err == nil {
			if remoteHash, err := ComputeContentHash(remote.Bookmarks); err == nil && remoteHash == localHash {
				return PushResult{Skipped: true, Count: CountBookmarks(nodes)}, nil
			}
			ifMatch = etag
		}
	}

	compressed, err := CompressPayload(NewBookmarkPayload(nodes))
	if err != nil {
		return PushResult{}, err
	}
	target, err := c.buildURL(cfg, WebDAVBookmarksPath)
	if err != nil {
		return PushResult{}, err
	}
	if err := c.putRaw(ctx, cfg, target, []byte(compressed), ifMatch, ""); err != nil {
		if errors.Is(err, errWebDAVPrecondition) && !force {
			// Remote changed between GET and PUT: re-check once and write against the latest ETag.
			if remote, etag, pullErr := c.pullBookmarksWithETag(ctx, cfg, WebDAVBookmarksPath); pullErr == nil {
				if remoteHash, hErr := ComputeContentHash(remote.Bookmarks); hErr == nil && remoteHash == localHash {
					return PushResult{Skipped: true, Count: CountBookmarks(nodes)}, nil
				}
				err = c.putRaw(ctx, cfg, target, []byte(compressed), etag, "")
			}
		}
		if err != nil {
			return PushResult{}, err
		}
	}

	count := CountBookmarks(nodes)
	entry, err := c.saveVersionSnapshot(ctx, cfg, compressed, count, maxVersions)
	if err != nil {
		return PushResult{}, err
	}
	return PushResult{Skipped: false, Count: count, Version: &entry}, nil
}

func (c *WebDAVClient) ListVersions(ctx context.Context, cfg SyncConfig) ([]WebDavVersionEntry, error) {
	entries, _, err := c.listVersionsWithETag(ctx, cfg)
	return entries, err
}

func (c *WebDAVClient) listVersionsWithETag(ctx context.Context, cfg SyncConfig) ([]WebDavVersionEntry, string, error) {
	target, err := c.buildURL(cfg, WebDAVVersionsIndexPath)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", err
	}
	applyBasicAuth(req, cfg)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("读取版本索引失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 404 {
		return []WebDavVersionEntry{}, "", nil
	}
	if err := mapWebDAVStatus(resp.StatusCode, "读取版本索引"); err != nil {
		return nil, "", err
	}
	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	var entries []WebDavVersionEntry
	if err := DecompressBytes(data, &entries); err != nil {
		return nil, "", err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ParsedTime().After(entries[j].ParsedTime())
	})
	return entries, etag, nil
}

func (c *WebDAVClient) DeleteVersion(ctx context.Context, cfg SyncConfig, fileName string) error {
	_, err := c.DeleteVersions(ctx, cfg, []string{fileName})
	return err
}

func (c *WebDAVClient) DeleteVersions(ctx context.Context, cfg SyncConfig, fileNames []string) (int, error) {
	if len(fileNames) == 0 {
		return 0, nil
	}
	removed := make(map[string]bool, len(fileNames))
	var firstErr error
	for _, fileName := range fileNames {
		if fileName == "" || removed[fileName] {
			continue
		}
		target, err := c.buildURL(cfg, WebDAVVersionFilePath(fileName))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		applyBasicAuth(req, cfg)
		resp, err := c.httpClient().Do(req)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		code := resp.StatusCode
		_ = resp.Body.Close()
		if code != 404 {
			if err := mapWebDAVStatus(code, "删除版本文件"); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
		}
		removed[fileName] = true
	}
	if len(removed) > 0 {
		for attempt := 0; attempt < 3; attempt++ {
			entries, etag, err := c.listVersionsWithETag(ctx, cfg)
			if err != nil {
				return len(removed), err
			}
			filtered := make([]WebDavVersionEntry, 0, len(entries))
			for _, e := range entries {
				if !removed[e.File] {
					filtered = append(filtered, e)
				}
			}
			err = c.saveVersionsIndex(ctx, cfg, filtered, etag, "")
			if errors.Is(err, errWebDAVPrecondition) && attempt < 2 {
				continue
			}
			if err != nil {
				return len(removed), err
			}
			break
		}
	}
	return len(removed), firstErr
}

func (c *WebDAVClient) PruneVersions(ctx context.Context, cfg SyncConfig, keep int) (int, error) {
	if keep <= 0 {
		keep = 10
	}
	entries, err := c.ListVersions(ctx, cfg)
	if err != nil {
		return 0, err
	}
	if len(entries) <= keep {
		return 0, nil
	}
	excess := make([]string, 0, len(entries)-keep)
	for _, e := range entries[keep:] {
		if e.File != "" {
			excess = append(excess, e.File)
		}
	}
	if len(excess) == 0 {
		return 0, nil
	}
	return c.DeleteVersions(ctx, cfg, excess)
}

func (c *WebDAVClient) saveVersionSnapshot(ctx context.Context, cfg SyncConfig, content string, count, maxVersions int) (WebDavVersionEntry, error) {
	if maxVersions <= 0 {
		maxVersions = 10
	}
	entries, etag, err := c.listVersionsWithETag(ctx, cfg)
	if err != nil {
		return WebDavVersionEntry{}, err
	}
	maxSeq := 0
	for _, e := range entries {
		if s := e.DisplaySeq(); s > maxSeq {
			maxSeq = s
		}
	}
	nextSeq := maxSeq + 1
	// Immutable unique filename prevents concurrent clients from overwriting each other's snapshot.
	fileName := fmt.Sprintf("bookmark-%d-%s.json", nextSeq, randomHex4())
	path := WebDAVVersionFilePath(fileName)
	if err := c.EnsureDirectories(ctx, cfg, path); err != nil {
		return WebDavVersionEntry{}, err
	}
	target, err := c.buildURL(cfg, path)
	if err != nil {
		return WebDavVersionEntry{}, err
	}
	if err := c.putRaw(ctx, cfg, target, []byte(strings.TrimSpace(content)+"\n"), "", ""); err != nil {
		return WebDavVersionEntry{}, err
	}
	entry := WebDavVersionEntry{
		File:      fileName,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Count:     count,
		Seq:       nextSeq,
	}
	var excess []string
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			entries, etag, err = c.listVersionsWithETag(ctx, cfg)
			if err != nil {
				return WebDavVersionEntry{}, err
			}
		}
		dedup := make([]WebDavVersionEntry, 0, len(entries)+1)
		dedup = append(dedup, entry)
		for _, e := range entries {
			if e.File != entry.File {
				dedup = append(dedup, e)
			}
		}
		excess = nil
		if len(dedup) > maxVersions {
			for _, old := range dedup[maxVersions:] {
				if old.File != "" {
					excess = append(excess, old.File)
				}
			}
			dedup = dedup[:maxVersions]
		}
		ifNoneMatch := ""
		if etag == "" {
			ifNoneMatch = "*"
		}
		err = c.saveVersionsIndex(ctx, cfg, dedup, etag, ifNoneMatch)
		if errors.Is(err, errWebDAVPrecondition) && attempt < 4 {
			continue
		}
		if err != nil {
			return WebDavVersionEntry{}, err
		}
		break
	}
	// Delete pruned remote version files so WebDAV storage stays clean.
	for _, f := range excess {
		if delTarget, bErr := c.buildURL(cfg, WebDAVVersionFilePath(f)); bErr == nil {
			if req, rErr := http.NewRequestWithContext(ctx, http.MethodDelete, delTarget, nil); rErr == nil {
				applyBasicAuth(req, cfg)
				if resp, dErr := c.httpClient().Do(req); dErr == nil {
					_ = resp.Body.Close()
				}
			}
		}
	}
	return entry, nil
}

func (c *WebDAVClient) saveVersionsIndex(ctx context.Context, cfg SyncConfig, entries []WebDavVersionEntry, ifMatch, ifNoneMatch string) error {
	if err := c.EnsureDirectories(ctx, cfg, WebDAVVersionsIndexPath); err != nil {
		return err
	}
	target, err := c.buildURL(cfg, WebDAVVersionsIndexPath)
	if err != nil {
		return err
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return c.putRaw(ctx, cfg, target, append(data, '\n'), ifMatch, ifNoneMatch)
}

func (c *WebDAVClient) putRaw(ctx context.Context, cfg SyncConfig, target string, body []byte, ifMatch, ifNoneMatch string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	applyBasicAuth(req, cfg)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("WebDAV 写入失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusPreconditionFailed {
		return errWebDAVPrecondition
	}
	return mapWebDAVStatus(resp.StatusCode, "WebDAV 写入")
}

// GistClient syncs bookmarks via GitHub Gist REST API.
type GistClient struct {
	HTTP *http.Client
}

func NewGistClient() *GistClient {
	return &GistClient{HTTP: &http.Client{Timeout: 25 * time.Second}}
}

func (c *GistClient) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 25 * time.Second}
}

func gistHeaders(req *http.Request, token string) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
}

func mapGistStatus(code int, action string) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == 401:
		return errors.New("GitHub Token 无效或已过期")
	case code == 403:
		return errors.New("GitHub API 访问受限或触发速率限制")
	case code == 404:
		return errors.New("未找到对应的 Gist 或无权访问")
	default:
		return fmt.Errorf("%s失败（HTTP %d）", action, code)
	}
}

func validateGistConfig(cfg SyncConfig) (token, gistID, fileName string, err error) {
	token = strings.TrimSpace(cfg.GitHubToken)
	gistID = strings.TrimSpace(cfg.GistID)
	fileName = strings.TrimSpace(cfg.GistFileName)
	if token == "" || gistID == "" || fileName == "" {
		return "", "", "", errors.New("请先配置 GitHub Token、Gist ID 和文件名")
	}
	return token, gistID, fileName, nil
}

func (c *GistClient) PullBookmarks(ctx context.Context, cfg SyncConfig) (BookmarkPayload, error) {
	token, gistID, fileName, err := validateGistConfig(cfg)
	if err != nil {
		return BookmarkPayload{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/gists/"+gistID, nil)
	if err != nil {
		return BookmarkPayload{}, err
	}
	gistHeaders(req, token)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return BookmarkPayload{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := mapGistStatus(resp.StatusCode, "读取 Gist"); err != nil {
		return BookmarkPayload{}, err
	}

	var gist struct {
		Files map[string]struct {
			Content   string `json:"content"`
			Truncated bool   `json:"truncated"`
			RawURL    string `json:"raw_url"`
		} `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gist); err != nil {
		return BookmarkPayload{}, err
	}
	file, ok := gist.Files[fileName]
	if !ok {
		return BookmarkPayload{}, fmt.Errorf("Gist 中未找到文件：%s", fileName)
	}
	content := file.Content
	if file.Truncated && file.RawURL != "" {
		rawReq, err := http.NewRequestWithContext(ctx, http.MethodGet, file.RawURL, nil)
		if err != nil {
			return BookmarkPayload{}, err
		}
		rawReq.Header.Set("Authorization", "token "+token)
		rawResp, err := c.httpClient().Do(rawReq)
		if err != nil {
			return BookmarkPayload{}, err
		}
		defer func() { _ = rawResp.Body.Close() }()
		if err := mapGistStatus(rawResp.StatusCode, "读取完整 Gist 内容"); err != nil {
			return BookmarkPayload{}, err
		}
		rawBytes, err := io.ReadAll(rawResp.Body)
		if err != nil {
			return BookmarkPayload{}, err
		}
		content = string(rawBytes)
	}
	var payload BookmarkPayload
	if err := DecompressText(content, &payload); err != nil {
		return BookmarkPayload{}, err
	}
	EnsureNodeIDs(payload.Bookmarks)
	return payload, nil
}

func (c *GistClient) PushBookmarks(ctx context.Context, cfg SyncConfig, nodes []SyncNode) (int, error) {
	token, gistID, fileName, err := validateGistConfig(cfg)
	if err != nil {
		return 0, err
	}
	compressed, err := CompressPayload(NewBookmarkPayload(nodes))
	if err != nil {
		return 0, err
	}
	body, err := json.Marshal(map[string]any{
		"files": map[string]any{
			fileName: map[string]string{"content": compressed},
		},
	})
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, "https://api.github.com/gists/"+gistID, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	gistHeaders(req, token)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := mapGistStatus(resp.StatusCode, "推送到 Gist"); err != nil {
		return 0, err
	}
	return CountBookmarks(nodes), nil
}
