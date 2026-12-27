package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"crm.local/internal/auth"
	"crm.local/internal/db"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
)

// testLogger discards audit-middleware log output so tests stay quiet.
var testLogger = slog.New(slog.DiscardHandler)

// auditFixture is a real database plus a real workspace row. audit_logs has a
// foreign key to workspaces, so an insert with a made-up workspace id fails
// silently through the middleware's error path and the row never appears.
type auditFixture struct {
	repo *repository.AdminRepository
	db   *db.DB
}

// auditTestServer wires the audit middleware to a real SQLite audit table so a
// write goes through the same insert path the application uses.
func auditTestServer(t *testing.T) (auditFixture, http.Handler) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "audit.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.SQL().Exec(`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		"ws-1", "Audit test", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	repo := repository.NewAdminRepository(database.SQL())

	// Both routes are write-shaped and return 201. The create route has no
	// {id} segment, so the middleware must read the id from the body.
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/deals/create", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"11111111-2222-3333-4444-555555555555","name":"created"}`))
	})
	mux.HandleFunc("/api/v1/deals/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return auditFixture{repo: repo, db: database}, AuditMiddleware(repo, testLogger)(mux)
}

// auditRows returns every persisted audit row, read straight from the table so
// the assertions never depend on the service layer's workspace filter.
func (f auditFixture) auditRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.SQL().QueryRow(`SELECT COUNT(*) FROM audit_logs`).Scan(&n); err != nil {
		t.Fatalf("count audit rows: %v", err)
	}
	return n
}

// auditRow returns the single persisted audit row, or fails when there is not
// exactly one.
func (f auditFixture) auditRow(t *testing.T) (action, resourceType, resourceID string) {
	t.Helper()
	if n := f.auditRows(t); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
	row := f.db.SQL().QueryRow(`SELECT action, resource_type, resource_id FROM audit_logs`)
	if err := row.Scan(&action, &resourceType, &resourceID); err != nil {
		t.Fatalf("scan audit row: %v", err)
	}
	return action, resourceType, resourceID
}

func auditRequest(method, path string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	return r.WithContext(auth.WithAuth(r.Context(), permissions.AuthContext{
		ActorType: "user", ActorID: "actor-1", WorkspaceID: "ws-1",
	}))
}

// TestAuditLogsRecordCreatedResourceID is the regression test for create events
// showing "post deals" with no resource. A create route has no path id, so the
// middleware previously stored an empty resource_id and every created record
// looked identical in the recent-activity panel.
func TestAuditLogsRecordCreatedResourceID(t *testing.T) {
	fixture, handler := auditTestServer(t)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, auditRequest(http.MethodPost, "/api/v1/deals/create"))
	if w.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, want 201: %s", w.Code, w.Body.String())
	}

	action, resource, id := fixture.auditRow(t)
	const wantID = "11111111-2222-3333-4444-555555555555"
	if id != wantID {
		t.Fatalf("resource_id = %q, want %q", id, wantID)
	}
	if action != "create" || resource != "deals" {
		t.Fatalf("action/resource = %q/%q, want create/deals", action, resource)
	}
}

// TestAuditLogsKeepPathIDForUpdates guards the other half of the path/body
// split: when the id is in the path it must win, and the body must never
// override it.
func TestAuditLogsKeepPathIDForUpdates(t *testing.T) {
	fixture, handler := auditTestServer(t)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, auditRequest(http.MethodDelete, "/api/v1/deals/deal-42"))
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want 204", w.Code)
	}

	_, _, id := fixture.auditRow(t)
	if id != "deal-42" {
		t.Fatalf("resource_id = %q, want deal-42", id)
	}
}

// TestAuditSkipsFailedCreates confirms a non-2xx create writes no audit row,
// which also means no id is extracted from an error envelope.
func TestAuditSkipsFailedCreates(t *testing.T) {
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "audit.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.SQL().Exec(`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		"ws-1", "Audit test", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	fixture := auditFixture{repo: repository.NewAdminRepository(database.SQL()), db: database}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/deals/create", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"id":"999"}}`))
	})
	AuditMiddleware(fixture.repo, testLogger)(mux).ServeHTTP(httptest.NewRecorder(), auditRequest(http.MethodPost, "/api/v1/deals/create"))

	if n := fixture.auditRows(t); n != 0 {
		t.Fatalf("audit rows = %d, want 0", n)
	}
}

// TestAuditSkipsUnauthenticated excludes requests with no verified actor, which
// must never produce an audit row.
func TestAuditSkipsUnauthenticated(t *testing.T) {
	fixture, handler := auditTestServer(t)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/deals/create", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/deals", nil))

	if n := fixture.auditRows(t); n != 0 {
		t.Fatalf("audit rows = %d, want 0 (no actor / GET must not be recorded)", n)
	}
}

// TestAuditResourceIDHandlesNestedAndUnknownBodies pins the extraction helper:
// a top-level id wins, a nested data.id is a fallback, and anything else yields
// no id rather than a wrong one.
func TestAuditResourceIDHandlesNestedAndUnknownBodies(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{"top level", `{"id":"abc","name":"n"}`, "abc"},
		{"nested data", `{"data":{"id":"def"}}`, "def"},
		{"top level beats nested", `{"id":"top","data":{"id":"nested"}}`, "top"},
		{"no id", `{"name":"only"}`, ""},
		{"empty body", ``, ""},
		{"not json", `plain text`, ""},
		{"null body", `null`, ""},
		{"empty id falls back", `{"id":"","data":{"id":"fallback"}}`, "fallback"},
		{"id array not string", `{"id":42}`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := auditResourceID([]byte(test.body)); got != test.want {
				t.Fatalf("auditResourceID(%s) = %q, want %q", test.body, got, test.want)
			}
		})
	}
}

// TestAuditResponseOnlyBuffersCreateBodies proves the response tee stays off for
// non-create writes, so no other response body is retained in memory.
func TestAuditResponseOnlyBuffersCreateBodies(t *testing.T) {
	tee := &auditResponse{ResponseWriter: httptest.NewRecorder(), captureBody: true}
	_, _ = tee.Write([]byte(`{"id":"x"}`))
	if string(tee.body) != `{"id":"x"}` {
		t.Fatalf("create body = %q, want captured", tee.body)
	}

	off := &auditResponse{ResponseWriter: httptest.NewRecorder()}
	_, _ = off.Write([]byte(`{"id":"x"}`))
	if off.body != nil {
		t.Fatalf("non-create body captured %q, want nothing", off.body)
	}
}

// TestAuditBodyCaptureLimitCapsBuffering guards the 64 KiB cap so a huge create
// response can never be held in full.
func TestAuditBodyCaptureLimitCapsBuffering(t *testing.T) {
	tee := &auditResponse{ResponseWriter: httptest.NewRecorder(), captureBody: true}
	_, _ = tee.Write([]byte(strings.Repeat("a", auditBodyCaptureLimit+1024)))
	if len(tee.body) != auditBodyCaptureLimit {
		t.Fatalf("captured %d bytes, want cap %d", len(tee.body), auditBodyCaptureLimit)
	}
}

// TestAuditMiddlewareIgnoresNonAPIPaths leaves requests outside /api/v1/
// untouched, so the middleware never wraps or delays them.
func TestAuditMiddlewareIgnoresNonAPIPaths(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) { called = true })

	// A nil repo proves the non-API path short-circuits before any audit write.
	handler := AuditMiddleware(nil, testLogger)(mux)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if !called {
		t.Fatal("non-API path was not forwarded to the next handler")
	}
}
