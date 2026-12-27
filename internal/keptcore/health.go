package keptcore

import (
	"net"
	"net/url"
	"sort"
	"strings"
)

// CleanURLTrackingParams strips common marketing/tracking query parameters (utm_*, spm, fbclid, gclid, etc.).
func CleanURLTrackingParams(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.RawQuery == "" {
		return raw, false
	}
	q := u.Query()
	changed := false
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || lk == "spm" || lk == "fbclid" || lk == "gclid" || lk == "yclid" || lk == "igshid" {
			delete(q, k)
			changed = true
		}
	}
	if !changed {
		return raw, false
	}
	u.RawQuery = q.Encode()
	return u.String(), true
}

// FindTrackingBookmarks returns bookmarks whose URLs carry removable tracking parameters.
func FindTrackingBookmarks(nodes []SyncNode) []BookmarkItem {
	var out []BookmarkItem
	for _, b := range FlattenBookmarks(nodes) {
		if _, changed := CleanURLTrackingParams(b.URL); changed {
			out = append(out, b)
		}
	}
	return out
}

// FindEmptyFolders returns folder paths that contain zero bookmarks and zero child folders.
func FindEmptyFolders(nodes []SyncNode) []string {
	var out []string
	var walk func([]SyncNode, []string)
	walk = func(list []SyncNode, prefix []string) {
		for _, n := range list {
			if !n.IsFolder() {
				continue
			}
			title := strings.TrimSpace(n.Title)
			if title == "" {
				continue
			}
			next := append(append([]string(nil), prefix...), title)
			if len(n.Children) == 0 {
				out = append(out, strings.Join(next, " / "))
			} else {
				walk(n.Children, next)
			}
		}
	}
	walk(nodes, nil)
	return out
}

// DuplicateGroup groups bookmarks sharing the same canonical URL.
type DuplicateGroup struct {
	Key   string
	Items []BookmarkItem
}

func BuildDuplicateGroups(nodes []SyncNode) []DuplicateGroup {
	byKey := map[string][]BookmarkItem{}
	for _, b := range FlattenBookmarks(nodes) {
		k := CanonicalURLKey(b.URL)
		byKey[k] = append(byKey[k], b)
	}
	var groups []DuplicateGroup
	for k, items := range byKey {
		if len(items) > 1 {
			groups = append(groups, DuplicateGroup{Key: k, Items: items})
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		if len(groups[i].Items) != len(groups[j].Items) {
			return len(groups[i].Items) > len(groups[j].Items)
		}
		return groups[i].Key < groups[j].Key
	})
	return groups
}

// HostCount summarizes a host's bookmark frequency.
type HostCount struct {
	Host  string
	Count int
}

// FindUnhiddenPrivateHosts finds private/LAN IP hosts that appear in bookmarks but are not in hiddenHosts.
func FindUnhiddenPrivateHosts(nodes []SyncNode, cfg SyncConfig) []HostCount {
	counts := map[string]int{}
	for _, b := range FlattenBookmarks(nodes) {
		if cfg.IsHiddenURL(b.URL) {
			continue
		}
		h := b.Host()
		ip := net.ParseIP(h)
		if ip != nil && (ip.IsPrivate() || ip.IsLoopback()) {
			counts[h]++
		}
	}
	var out []HostCount
	for h, c := range counts {
		out = append(out, HostCount{Host: h, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Host < out[j].Host
	})
	return out
}

// FindLongTitleBookmarks returns bookmarks whose titles exceed maxRunes characters.
func FindLongTitleBookmarks(nodes []SyncNode, maxRunes int) []BookmarkItem {
	if maxRunes <= 0 {
		maxRunes = 50
	}
	var out []BookmarkItem
	for _, b := range FlattenBookmarks(nodes) {
		if len([]rune(b.Title)) > maxRunes {
			out = append(out, b)
		}
	}
	return out
}

// DisplaySubtitle formats a smarter subtitle (e.g. "github.com · owner/repo" for GitHub URLs).
func (b BookmarkItem) DisplaySubtitle() string {
	u, err := url.Parse(b.URL)
	if err != nil {
		return b.URL
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return b.URL
	}
	if host == "github.com" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return "github.com · " + parts[0] + "/" + parts[1]
		}
	}
	if u.Port() != "" {
		return host + ":" + u.Port()
	}
	return host
}
