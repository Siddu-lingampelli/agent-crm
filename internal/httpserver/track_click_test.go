package httpserver

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"crm.local/internal/repository"
	"crm.local/internal/service/mail"

	_ "modernc.org/sqlite"
)

// openMailService builds a mail service over a temp DB carrying the tracking
// tables from migrations 00012 and 00015.
func openMailService(t *testing.T) *mail.Service {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS workspaces (id TEXT PRIMARY KEY); INSERT INTO workspaces (id) VALUES ('ws1');`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS emails (id TEXT PRIMARY KEY);`); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{
		"../../db/migrations/00012_mail_connections_inbox_tracking.sql",
		"../../db/migrations/00015_tracking_click_targets.sql",
	} {
		raw, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		up := raw
		if i := bytes.Index(up, []byte("-- +goose Down")); i >= 0 {
			up = up[:i]
		}
		for _, s := range strings.Split(string(up), ";\n") {
			if strings.TrimSpace(s) == "" {
				continue
			}
			if _, err := db.Exec(s); err != nil {
				t.Fatalf("exec %s statement: %v", filepath.Base(m), err)
			}
		}
	}
	t.Cleanup(func() { _ = db.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return mail.New(
		repository.NewMailRepository(db),
		repository.NewContactRepository(db),
		repository.NewLeadRepository(db),
		mail.Config{TrackingBaseURL: "http://crm.test"},
		logger,
	)
}

// TestTrackingClickEndpointBlocksUnlistedTarget is the regression test for the
// open-redirect finding: /t/c/{token} must only redirect to URLs that were
// links in the tracked email.
func TestTrackingClickEndpointBlocksUnlistedTarget(t *testing.T) {
	svc := openMailService(t)
	h := NewMailHandler(svc)

	ctx := context.Background()
	tok, err := svc.EnsureTracking(ctx, "ws1", "em1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAllowedClickTargets(ctx, "em1", []string{"https://example.com/pricing"}); err != nil {
		t.Fatal(err)
	}

	// Route through a real ServeMux so r.PathValue("token") is populated,
	// which httptest.NewRequest does not do on its own.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t/c/{token}", h.TrackClick)

	for _, tc := range []struct {
		name   string
		target string
		want   int
	}{
		{"allowed link redirects", "https://example.com/pricing", http.StatusFound},
		{"phishing link refused", "https://evil.example.com/login", http.StatusBadRequest},
		{"javascript scheme refused", "javascript:alert(1)", http.StatusBadRequest},
		{"protocol relative refused", "//evil.example.com", http.StatusBadRequest},
		{"empty target refused", "", http.StatusBadRequest},
		{"unknown token refused", "https://example.com/pricing", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reqToken := tok
			if tc.name == "unknown token refused" {
				reqToken = "this-token-does-not-exist"
			}
			req := httptest.NewRequest(http.MethodGet, "/t/c/"+reqToken+"?u="+url.QueryEscape(tc.target), nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("target %q: got HTTP %d, want %d", tc.target, rec.Code, tc.want)
			}
			if tc.want == http.StatusFound {
				if got := rec.Header().Get("Location"); got != tc.target {
					t.Fatalf("redirected to %q, want %q", got, tc.target)
				}
			}
		})
	}
}
