package keptcore

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type LinkHealthStatus string

const (
	LinkOK      LinkHealthStatus = "ok"
	LinkWarn    LinkHealthStatus = "warn"    // 401/403/429/503 — auth or anti-bot, verify manually
	LinkBroken  LinkHealthStatus = "broken"  // 404/410/500+/DNS/conn refused/timeout
	LinkSkipped LinkHealthStatus = "skipped" // IP literal host or non-http
)

type LinkCheckResult struct {
	Item       BookmarkItem
	Status     LinkHealthStatus
	HTTPCode   int
	Reason     string
	DurationMS int64
	FinalURL   string
}

// DomainCheckResult aggregates all bookmarks belonging to a single domain and probes it once.
type DomainCheckResult struct {
	Domain     string
	ProbeURL   string
	Status     LinkHealthStatus
	HTTPCode   int
	Reason     string
	DurationMS int64
	Items      []BookmarkItem
}

func (d DomainCheckResult) BookmarkCount() int { return len(d.Items) }

type LinkCheckOptions struct {
	Concurrency     int
	Timeout         time.Duration
	SkipIPAddresses bool // Skips ALL IP literals (private, loopback, link-local, AND public IPs)
	IgnoreTLS       bool
}

func DefaultLinkCheckOptions() LinkCheckOptions {
	return LinkCheckOptions{
		Concurrency:     10,
		Timeout:         8 * time.Second,
		SkipIPAddresses: true,
		IgnoreTLS:       false,
	}
}

// IsIPAddressHost reports whether host is an IPv4/IPv6 literal or localhost.
func IsIPAddressHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	if h == "" {
		return false
	}
	if h == "localhost" {
		return true
	}
	return net.ParseIP(h) != nil
}

// IsIPAddressURL reports whether rawURL points to an IP literal host (public or private) or localhost.
func IsIPAddressURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return IsIPAddressHost(u.Hostname())
}

func newProbeClient(opts LinkCheckOptions) (*http.Client, *http.Transport) {
	transport := &http.Transport{
		MaxIdleConns:        opts.Concurrency * 2,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     15 * time.Second,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: opts.IgnoreTLS},
		DialContext: (&net.Dialer{
			Timeout: opts.Timeout,
		}).DialContext,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   opts.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("重定向次数过多")
			}
			return nil
		},
	}
	return client, transport
}

// CheckBookmarks checks all given bookmarks concurrently using HEAD with automatic GET fallback.
func CheckBookmarks(
	ctx context.Context,
	items []BookmarkItem,
	opts LinkCheckOptions,
	onProgress func(done, total int, res LinkCheckResult),
) []LinkCheckResult {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 10
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 8 * time.Second
	}

	client, transport := newProbeClient(opts)
	defer transport.CloseIdleConnections()

	total := len(items)
	if total == 0 {
		return nil
	}

	jobs := make(chan BookmarkItem, total)
	results := make(chan LinkCheckResult, total)

	var wg sync.WaitGroup
	workers := opts.Concurrency
	if workers > total {
		workers = total
	}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				if ctx.Err() != nil {
					return
				}
				results <- checkOneURL(ctx, client, item, opts)
			}
		}()
	}

	for _, item := range items {
		jobs <- item
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	var out []LinkCheckResult
	done := 0
	for res := range results {
		done++
		out = append(out, res)
		if onProgress != nil {
			onProgress(done, total, res)
		}
	}
	return out
}

// CheckDomains groups bookmarks by domain and probes each unique domain once (skips IP hosts when SkipIPAddresses is true).
func CheckDomains(
	ctx context.Context,
	items []BookmarkItem,
	opts LinkCheckOptions,
	onProgress func(done, total int, res DomainCheckResult),
) []DomainCheckResult {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 10
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 8 * time.Second
	}

	type group struct {
		domain string
		scheme string
		port   string
		items  []BookmarkItem
	}
	byDomain := map[string]*group{}
	for _, item := range items {
		u, err := url.Parse(strings.TrimSpace(item.URL))
		if err != nil {
			continue
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme != "http" && scheme != "https" {
			continue
		}
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if host == "" {
			continue
		}
		g, ok := byDomain[host]
		if !ok {
			g = &group{domain: host, scheme: scheme, port: u.Port()}
			byDomain[host] = g
		}
		// Prefer https when probing a domain that has both http and https bookmarks.
		if scheme == "https" {
			g.scheme = "https"
		}
		g.items = append(g.items, item)
	}

	groups := make([]*group, 0, len(byDomain))
	for _, g := range byDomain {
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if len(groups[i].items) != len(groups[j].items) {
			return len(groups[i].items) > len(groups[j].items)
		}
		return groups[i].domain < groups[j].domain
	})

	total := len(groups)
	if total == 0 {
		return nil
	}

	client, transport := newProbeClient(opts)
	defer transport.CloseIdleConnections()

	jobs := make(chan *group, total)
	results := make(chan DomainCheckResult, total)

	var wg sync.WaitGroup
	workers := opts.Concurrency
	if workers > total {
		workers = total
	}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for g := range jobs {
				if ctx.Err() != nil {
					return
				}
				results <- checkOneDomain(ctx, client, g.domain, g.scheme, g.port, g.items, opts)
			}
		}()
	}

	for _, g := range groups {
		jobs <- g
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	var out []DomainCheckResult
	done := 0
	for res := range results {
		done++
		out = append(out, res)
		if onProgress != nil {
			onProgress(done, total, res)
		}
	}
	return out
}

func checkOneURL(ctx context.Context, client *http.Client, item BookmarkItem, opts LinkCheckOptions) LinkCheckResult {
	start := time.Now()
	norm, ok := NormalizeHTTPURL(item.URL)
	if !ok {
		return LinkCheckResult{Item: item, Status: LinkSkipped, Reason: "非 HTTP(S) 链接"}
	}
	if opts.SkipIPAddresses && IsIPAddressURL(norm) {
		return LinkCheckResult{Item: item, Status: LinkSkipped, Reason: "IP 地址已跳过（仅检测域名）"}
	}

	code, finalURL, err := probeWithFallback(ctx, client, norm)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		if ctx.Err() != nil {
			return LinkCheckResult{Item: item, Status: LinkSkipped, Reason: "已取消"}
		}
		return LinkCheckResult{
			Item:       item,
			Status:     classifyNetErrorStatus(err),
			Reason:     friendlyNetError(err),
			DurationMS: elapsed,
		}
	}

	status, reason := classifyHTTPStatus(code)
	return LinkCheckResult{
		Item:       item,
		Status:     status,
		HTTPCode:   code,
		Reason:     reason,
		DurationMS: elapsed,
		FinalURL:   finalURL,
	}
}

func checkOneDomain(
	ctx context.Context,
	client *http.Client,
	domain, scheme, port string,
	items []BookmarkItem,
	opts LinkCheckOptions,
) DomainCheckResult {
	start := time.Now()
	hostWithPort := domain
	if port != "" && port != "80" && port != "443" {
		hostWithPort = domain + ":" + port
	}
	probeURL := scheme + "://" + hostWithPort + "/"
	if opts.SkipIPAddresses && IsIPAddressHost(domain) {
		return DomainCheckResult{
			Domain:   domain,
			ProbeURL: probeURL,
			Status:   LinkSkipped,
			Reason:   "IP 地址已跳过（仅检测域名）",
			Items:    items,
		}
	}

	code, _, err := probeWithFallback(ctx, client, probeURL)
	// If HTTPS root failed on a domain, try HTTP root as a fallback before giving up.
	if err != nil && scheme == "https" && ctx.Err() == nil {
		altURL := "http://" + hostWithPort + "/"
		if altCode, _, altErr := probeWithFallback(ctx, client, altURL); altErr == nil {
			code, err = altCode, nil
			probeURL = altURL
		}
	}
	// Many API/docs subdomains return 404/403/5xx on "/" while actual bookmarked paths work.
	if len(items) > 0 && ctx.Err() == nil && (err != nil || code == 404 || code == 410 || code >= 400) {
		if sampleURL, ok := NormalizeHTTPURL(items[0].URL); ok && sampleURL != probeURL {
			if sCode, _, sErr := probeWithFallback(ctx, client, sampleURL); sErr == nil {
				if err != nil || (sCode >= 200 && sCode < 400) || (code == 404 || code == 410) {
					code, err = sCode, nil
					probeURL = sampleURL
				}
			}
		}
	}

	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		if ctx.Err() != nil {
			return DomainCheckResult{Domain: domain, ProbeURL: probeURL, Status: LinkSkipped, Reason: "已取消", Items: items}
		}
		return DomainCheckResult{
			Domain:     domain,
			ProbeURL:   probeURL,
			Status:     classifyNetErrorStatus(err),
			Reason:     friendlyNetError(err),
			DurationMS: elapsed,
			Items:      items,
		}
	}

	status, reason := classifyHTTPStatus(code)
	return DomainCheckResult{
		Domain:     domain,
		ProbeURL:   probeURL,
		Status:     status,
		HTTPCode:   code,
		Reason:     reason,
		DurationMS: elapsed,
		Items:      items,
	}
}

func isRetryableProbeFailure(code int, err error) bool {
	if code == 502 || code == 503 || code == 504 {
		return true
	}
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "EOF") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "TLS handshake timeout")
}

func probeWithFallback(ctx context.Context, client *http.Client, target string) (int, string, error) {
	// Prefer GET (reading only 1KB) over HEAD: many WAFs/CDNs reject HEAD with 403/405.
	code, finalURL, err := doProbe(ctx, client, http.MethodGet, target)
	if isRetryableProbeFailure(code, err) && ctx.Err() == nil {
		select {
		case <-time.After(350 * time.Millisecond):
			code, finalURL, err = doProbe(ctx, client, http.MethodGet, target)
		case <-ctx.Done():
			return code, finalURL, ctx.Err()
		}
	}
	if (err != nil || code == 405) && ctx.Err() == nil {
		if hCode, hFinal, hErr := doProbe(ctx, client, http.MethodHead, target); hErr == nil {
			return hCode, hFinal, nil
		}
	}
	return code, finalURL, err
}

func doProbe(ctx context.Context, client *http.Client, method, target string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.CopyN(io.Discard, resp.Body, 1024)
	finalURL := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return resp.StatusCode, finalURL, nil
}

func classifyHTTPStatus(code int) (LinkHealthStatus, string) {
	switch {
	case code >= 200 && code < 400:
		return LinkOK, fmt.Sprintf("HTTP %d", code)
	case code == 401:
		return LinkWarn, "需要登录 (401)"
	case code == 403:
		return LinkWarn, "拒绝访问/反爬 (403)"
	case code == 429:
		return LinkWarn, "请求频率受限 (429)"
	case code == 451:
		return LinkWarn, "受限访问 (451)"
	case code == 999:
		return LinkWarn, "站点反爬拦截 (999)"
	case code == 404:
		return LinkBroken, "页面不存在 (404)"
	case code == 410:
		return LinkBroken, "页面已永久删除 (410)"
	case code == 502, code == 503, code == 504:
		return LinkWarn, fmt.Sprintf("服务临时不可用 (%d)", code)
	case code >= 520 && code <= 526:
		return LinkWarn, fmt.Sprintf("Cloudflare/源站拦截 (%d)", code)
	case code >= 500:
		return LinkWarn, fmt.Sprintf("服务端异常 (%d)", code)
	default:
		return LinkWarn, fmt.Sprintf("HTTP %d", code)
	}
}

func classifyNetErrorStatus(err error) LinkHealthStatus {
	msg := err.Error()
	if strings.Contains(msg, "no such host") {
		return LinkBroken
	}
	// Timeouts, resets, EOF, and TLS certificate errors may be transient,
	// intranet, or proxy-related — keep as warning to prevent accidental deletion.
	return LinkWarn
}

func friendlyNetError(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "连接超时"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "no such host"):
		return "域名无法解析"
	case strings.Contains(msg, "connection refused"):
		return "连接被拒绝"
	case strings.Contains(msg, "x509:") || strings.Contains(msg, "tls:"):
		return "TLS 证书异常"
	case strings.Contains(msg, "EOF"):
		return "连接意外中断"
	default:
		return msg
	}
}
