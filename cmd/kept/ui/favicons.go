package ui

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	faviconTimeout     = 4 * time.Second
	faviconMaxBytes    = 128 << 10
	faviconWorkers     = 4
	faviconQueueSize   = 512
	faviconMemEntries  = 256
	faviconNegativeTTL = 30 * time.Minute
)

func isFaviconImage(b []byte) bool {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")),
		bytes.HasPrefix(b, []byte("\xff\xd8\xff")),
		bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")),
		bytes.HasPrefix(b, []byte("\x00\x00\x01\x00")),
		len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return true
	}
	return false
}

func faviconHostKey(rawURL string) (scheme, host string, isPrivate bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", false
	}
	scheme = strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", false
	}
	host = strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return "", "", false
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsPrivate() || ip.IsLoopback()) {
		isPrivate = true
	}
	if u.Port() != "" {
		return scheme, host + ":" + u.Port(), isPrivate
	}
	return scheme, host, isPrivate
}

type favEntry struct {
	key  string
	data []byte
}

type favJob struct {
	scheme    string
	host      string
	key       string
	isPrivate bool
}

// FaviconStore fetches and caches website favicons (in-memory LRU + disk cache) off the UI thread.
type FaviconStore struct {
	cacheDir string
	client   *http.Client
	enabled  atomic.Bool

	mu       sync.Mutex
	lru      *list.List
	entries  map[string]*list.Element
	failed   map[string]time.Time
	inflight map[string]bool
	jobs     chan favJob
	once     sync.Once
	onLoaded func(key string)
}

func NewFaviconStore(cacheDir string, onLoaded func(key string)) *FaviconStore {
	s := &FaviconStore{
		cacheDir: cacheDir,
		client: &http.Client{
			Timeout: faviconTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				return nil
			},
		},
		lru:      list.New(),
		entries:  map[string]*list.Element{},
		failed:   map[string]time.Time{},
		inflight: map[string]bool{},
		jobs:     make(chan favJob, faviconQueueSize),
		onLoaded: onLoaded,
	}
	s.enabled.Store(true)
	if cacheDir != "" {
		_ = os.MkdirAll(cacheDir, 0o700)
	}
	return s
}

func (s *FaviconStore) SetEnabled(on bool) {
	s.enabled.Store(on)
}

func (s *FaviconStore) ClearCache() {
	s.mu.Lock()
	s.lru.Init()
	s.entries = map[string]*list.Element{}
	s.failed = map[string]time.Time{}
	s.mu.Unlock()
	if s.cacheDir != "" {
		entries, _ := os.ReadDir(s.cacheDir)
		for _, e := range entries {
			_ = os.Remove(filepath.Join(s.cacheDir, e.Name()))
		}
	}
}

// Lookup returns cached icon bytes if ready; otherwise queues background fetch and returns nil.
func (s *FaviconStore) Lookup(rawURL string) []byte {
	if s == nil || !s.enabled.Load() {
		return nil
	}
	scheme, host, isPrivate := faviconHostKey(rawURL)
	if host == "" {
		return nil
	}
	key := host

	s.mu.Lock()
	if el, ok := s.entries[key]; ok {
		s.lru.MoveToFront(el)
		data := el.Value.(*favEntry).data
		s.mu.Unlock()
		return data
	}
	if until, bad := s.failed[key]; bad && time.Now().Before(until) {
		s.mu.Unlock()
		return nil
	}
	if s.inflight[key] {
		s.mu.Unlock()
		return nil
	}
	s.inflight[key] = true
	s.mu.Unlock()

	// Check disk synchronously only if small/cached? Better do it in worker so UI stays 0ms!
	s.startWorkers()
	select {
	case s.jobs <- favJob{scheme: scheme, host: host, key: key, isPrivate: isPrivate}:
	default:
		s.mu.Lock()
		delete(s.inflight, key)
		s.mu.Unlock()
	}
	return nil
}

func (s *FaviconStore) startWorkers() {
	s.once.Do(func() {
		for range faviconWorkers {
			go s.worker()
		}
	})
}

func (s *FaviconStore) worker() {
	for job := range s.jobs {
		data := s.loadFromDisk(job.key)
		if data == nil {
			data = s.fetchRemote(job)
			if data != nil {
				s.saveToDisk(job.key, data)
			}
		}

		s.mu.Lock()
		delete(s.inflight, job.key)
		if data != nil {
			s.putMemLocked(job.key, data)
			delete(s.failed, job.key)
		} else {
			s.failed[job.key] = time.Now().Add(faviconNegativeTTL)
		}
		s.mu.Unlock()

		if data != nil && s.onLoaded != nil {
			s.onLoaded(job.key)
		}
	}
}

func (s *FaviconStore) putMemLocked(key string, data []byte) {
	if el, ok := s.entries[key]; ok {
		el.Value.(*favEntry).data = data
		s.lru.MoveToFront(el)
		return
	}
	el := s.lru.PushFront(&favEntry{key: key, data: data})
	s.entries[key] = el
	for s.lru.Len() > faviconMemEntries {
		back := s.lru.Back()
		if back == nil {
			break
		}
		s.lru.Remove(back)
		delete(s.entries, back.Value.(*favEntry).key)
	}
}

func (s *FaviconStore) diskPath(key string) string {
	if s.cacheDir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.cacheDir, hex.EncodeToString(sum[:])+".ico")
}

func (s *FaviconStore) loadFromDisk(key string) []byte {
	p := s.diskPath(key)
	if p == "" {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 || len(data) > faviconMaxBytes || !isFaviconImage(data) {
		return nil
	}
	return data
}

func (s *FaviconStore) saveToDisk(key string, data []byte) {
	p := s.diskPath(key)
	if p == "" {
		return
	}
	_ = os.WriteFile(p, data, 0o600)
}

func (s *FaviconStore) fetchRemote(job favJob) []byte {
	candidates := []string{
		job.scheme + "://" + job.host + "/favicon.ico",
	}
	if !job.isPrivate {
		hostOnly := job.host
		if idx := strings.Index(hostOnly, ":"); idx > 0 {
			hostOnly = hostOnly[:idx]
		}
		candidates = append(candidates,
			"https://icons.duckduckgo.com/ip3/"+url.PathEscape(hostOnly)+".ico",
			"https://www.google.com/s2/favicons?domain="+url.QueryEscape(hostOnly)+"&sz=64",
		)
	}
	for _, target := range candidates {
		req, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 Kept/1.0")
		resp, err := s.client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, faviconMaxBytes+1))
		_ = resp.Body.Close()
		if err == nil && len(data) > 0 && len(data) <= faviconMaxBytes && isFaviconImage(data) {
			return data
		}
	}
	return nil
}
