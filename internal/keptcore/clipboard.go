package keptcore

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	urlTokenRe  = regexp.MustCompile(`https?://[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`)
	htmlTitleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	spacesRe    = regexp.MustCompile(`\s+`)
)

func NormalizeHTTPURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Host == "" {
		return "", false
	}
	return u.String(), true
}

// ExtractURL pulls a valid http/https URL from clipboard text (direct URL or inside shared text).
func ExtractURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 4096 {
		return "", false
	}
	if !strings.ContainsAny(trimmed, " \t\r\n") {
		return NormalizeHTTPURL(trimmed)
	}
	match := urlTokenRe.FindString(trimmed)
	if match == "" {
		return "", false
	}
	match = strings.TrimRight(match, ".,;:!?)]}，。；：！？】》」")
	return NormalizeHTTPURL(match)
}

func FallbackTitle(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return rawURL
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return host
	}
	segs := strings.Split(path, "/")
	last := segs[len(segs)-1]
	if last == "" {
		return host
	}
	return last + " · " + host
}

func ExtractHTMLTitle(body string) string {
	m := htmlTitleRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	t := html.UnescapeString(m[1])
	t = strings.TrimSpace(spacesRe.ReplaceAllString(t, " "))
	if len([]rune(t)) > 160 {
		t = string([]rune(t)[:160])
	}
	return t
}

func FetchTitle(ctx context.Context, rawURL string) string {
	norm, ok := NormalizeHTTPURL(rawURL)
	if !ok {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, norm, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Kept/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return ""
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); ct != "" && !strings.Contains(ct, "html") {
		return ""
	}
	buf, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return ""
	}
	return ExtractHTMLTitle(string(buf))
}
