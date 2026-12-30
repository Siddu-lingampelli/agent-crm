package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseFeedRefreshETagAndSemver(t *testing.T) {
	calls := 0
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"tag_name":"v0.2.0","name":"TORQ CRM v0.2.0","body":"### Added\n- Auto update\n### Fixed\n- Status badge","html_url":"https://github.com/Siddu-lingampelli/agent-crm/releases/tag/v0.2.0","draft":false,"prerelease":false,"published_at":"2026-12-30T10:00:00Z"},
			{"tag_name":"v0.3.0-draft","name":"Draft","body":"ignore","html_url":"https://github.com/x/y","draft":true,"prerelease":false,"published_at":"2026-12-30T11:00:00Z"}
		]`))
	}))
	defer gh.Close()

	clPath := filepath.Join(t.TempDir(), "CHANGELOG.md")
	_ = os.WriteFile(clPath, []byte("# Changelog\n\n## [Unreleased]\n\n### Added\n- Pending item\n\n[Unreleased]: https://example.com\n"), 0o600)

	feed := NewReleaseFeed("Siddu-lingampelli/agent-crm", "", "0.1.0", clPath, nil)
	feed.baseURL = gh.URL

	if err := feed.Refresh(context.Background(), true); err != nil {
		t.Fatalf("refresh 1: %v", err)
	}
	snap := feed.Snapshot()
	if !snap.UpdateAvailable || snap.LatestRelease == nil || snap.LatestRelease.TagName != "v0.2.0" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if len(snap.Releases) != 1 || len(snap.LatestRelease.Sections) != 2 {
		t.Fatalf("draft not filtered or sections missing: %+v", snap.Releases)
	}
	if len(snap.Changelog) != 1 || snap.Changelog[0].Version != "Unreleased" {
		t.Fatalf("unexpected changelog parse: %+v", snap.Changelog)
	}

	// Non-forced refresh uses cache.
	if err := feed.Refresh(context.Background(), false); err != nil {
		t.Fatalf("cached refresh: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected cache hit (1 call), got %d", calls)
	}

	// Forced refresh sends If-None-Match and accepts 304.
	if err := feed.Refresh(context.Background(), true); err != nil {
		t.Fatalf("etag refresh: %v", err)
	}
	if calls != 2 || feed.Snapshot().LatestRelease.TagName != "v0.2.0" {
		t.Fatalf("expected ETag 304 preserving data, calls=%d", calls)
	}
}

func TestIsNewerSemver(t *testing.T) {
	cases := []struct {
		cand, cur string
		want      bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"v0.1.0", "0.1.0", false},
		{"v0.1.0", "v0.1.0-rc.1", true},
		{"v0.1.0-rc.1", "0.1.0", false},
		{"dev", "0.1.0", false},
		{"v1.0.0", "v0.9.9", true},
	}
	for _, tc := range cases {
		if got := isNewerSemver(tc.cand, tc.cur); got != tc.want {
			t.Fatalf("isNewerSemver(%q, %q) = %v, want %v", tc.cand, tc.cur, got, tc.want)
		}
	}
}
