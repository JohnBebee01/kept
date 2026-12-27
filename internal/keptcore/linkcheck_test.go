package keptcore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckBookmarksAndIPFilter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
		case "/get-only":
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(http.StatusOK)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/forbidden":
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()

	items := []BookmarkItem{
		{ID: "1", Title: "OK", URL: srv.URL + "/ok"},
		{ID: "2", Title: "GET Only", URL: srv.URL + "/get-only"},
		{ID: "3", Title: "Missing", URL: srv.URL + "/missing"},
		{ID: "4", Title: "Forbidden", URL: srv.URL + "/forbidden"},
	}

	opts := LinkCheckOptions{
		Concurrency:     4,
		Timeout:         3 * time.Second,
		SkipIPAddresses: false,
	}
	results := CheckBookmarks(context.Background(), items, opts, nil)
	byID := map[string]LinkCheckResult{}
	for _, r := range results {
		byID[r.Item.ID] = r
	}
	if byID["1"].Status != LinkOK {
		t.Fatalf("expected /ok to be ok, got %+v", byID["1"])
	}
	if byID["2"].Status != LinkOK {
		t.Fatalf("expected /get-only HEAD->GET fallback to be ok, got %+v", byID["2"])
	}
	if byID["3"].Status != LinkBroken || byID["3"].HTTPCode != 404 {
		t.Fatalf("expected /missing to be broken 404, got %+v", byID["3"])
	}
	if byID["4"].Status != LinkWarn || byID["4"].HTTPCode != 403 {
		t.Fatalf("expected /forbidden to be warn 403, got %+v", byID["4"])
	}

	// Verify ALL IP literals (private, public, IPv6, localhost) are skipped by default.
	ipItems := []BookmarkItem{
		{ID: "lan", Title: "LAN", URL: "http://10.168.1.188:9000/"},
		{ID: "pub", Title: "PublicIP", URL: "http://183.6.105.52:8080/"},
		{ID: "v6", Title: "IPv6", URL: "http://[::1]:3000/"},
		{ID: "lh", Title: "Localhost", URL: "http://localhost:5173/"},
	}
	ipRes := CheckBookmarks(context.Background(), ipItems, DefaultLinkCheckOptions(), nil)
	for _, r := range ipRes {
		if r.Status != LinkSkipped {
			t.Fatalf("expected IP URL %s to be skipped, got %+v", r.Item.URL, r)
		}
	}
}

func TestCheckDomainsDeduplicatesAndSkipsIPs(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Disable SkipIPAddresses only to test httptest loopback domain grouping.
	items := []BookmarkItem{
		{ID: "1", Title: "A", URL: srv.URL + "/a"},
		{ID: "2", Title: "B", URL: srv.URL + "/b"},
		{ID: "3", Title: "C", URL: srv.URL + "/c"},
	}
	res := CheckDomains(context.Background(), items, LinkCheckOptions{
		Concurrency:     2,
		Timeout:         3 * time.Second,
		SkipIPAddresses: false,
	}, nil)
	if len(res) != 1 || res[0].BookmarkCount() != 3 || res[0].Status != LinkOK {
		t.Fatalf("unexpected domain result: %+v", res)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 probe for 3 URLs on same host, got %d", got)
	}

	// Default options must skip IP literals in domain mode too.
	ipOnly := []BookmarkItem{{ID: "ip1", Title: "PubIP", URL: "http://183.6.105.52/"}}
	skipped := CheckDomains(context.Background(), ipOnly, DefaultLinkCheckOptions(), nil)
	if len(skipped) != 1 || skipped[0].Status != LinkSkipped {
		t.Fatalf("expected domain check to skip IP host, got %+v", skipped)
	}
}
