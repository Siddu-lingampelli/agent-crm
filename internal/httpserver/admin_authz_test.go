package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crm.local/internal/auth"
	"crm.local/internal/db"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
)

// These tests pin the authorization contract on the admin endpoints: a valid
// session must NOT be sufficient, an explicit scope is required. Before the fix
// all 15 admin handlers checked only ActorType, so any authenticated user in any
// workspace could reach them — including the whole-database backup.

const adminTestWorkspace = "ws-admin-test"

// adminTestHandler builds a real AdminHandler against a real SQLite database.
// adminEmailsTestHandler builds a handler whose operator surface is restricted
// to one named account. adminTestHandler already seeds the ordinary account.
func adminEmailsTestHandler(t *testing.T) (*AdminHandler, *db.DB) {
	t.Helper()
	h, database := adminTestHandler(t)
	if _, err := database.SQL().Exec(
		`INSERT INTO users (id, workspace_id, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"operator-user", adminTestWorkspace, "operator@example.com", "x",
		"2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed operator user: %v", err.Error())
	}
	h.SetAdminEmails([]string{"operator@example.com"})
	return h, database
}

func TestAdminEmailAllowlistRestrictsOperatorSurface(t *testing.T) {
	h, _ := adminEmailsTestHandler(t)

	admin := permissions.AuthContext{ActorType: "user", ActorID: "operator-user", WorkspaceID: adminTestWorkspace, Scopes: []string{"admin:read", "admin:write"}}
	plain := permissions.AuthContext{ActorType: "user", ActorID: "plain-user", WorkspaceID: adminTestWorkspace, Scopes: []string{"admin:read", "admin:write"}}

	// The ordinary account holds every scope, because SessionMiddleware grants
	// OwnerScopes() to every session. The allowlist is what must exclude it.
	rec := httptest.NewRecorder()
	h.BackupDownload(rec, authedRequest(http.MethodGet, "/admin/backup/download", plain))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-operator with full scopes reached backup download: got %d, want 403 (body: %s)", rec.Code, rec.Body.String())
	}

	// The named operator gets through, so this is a restriction and not a block.
	rec = httptest.NewRecorder()
	h.BackupDownload(rec, authedRequest(http.MethodGet, "/admin/backup/download", admin))
	if rec.Code == http.StatusForbidden {
		t.Fatalf("named operator was refused: got 403, want the request to proceed (body: %s)", rec.Body.String())
	}
}

// TestAdminEmailAllowlistEmptyMeansUnrestricted records the deliberate default:
// with no allowlist configured the surface is open to any session, which is only
// safe for a genuinely single-user deployment. Setting it is an operator action.
func TestAdminEmailAllowlistEmptyMeansUnrestricted(t *testing.T) {
	h, _ := adminTestHandler(t)
	// No SetAdminEmails call: the map stays nil.
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u", WorkspaceID: adminTestWorkspace, Scopes: []string{"admin:read"}}
	rec := httptest.NewRecorder()
	h.Metrics(rec, authedRequest(http.MethodGet, "/admin/metrics", actor))
	if rec.Code == http.StatusForbidden {
		t.Fatalf("with no allowlist configured a scope-holding session was refused: got %d", rec.Code)
	}
}

func adminTestHandler(t *testing.T) (*AdminHandler, *db.DB) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "admin.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.SQL().Exec(`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		adminTestWorkspace, "Admin test", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	// The ordinary user that the other fixtures refer to. Seeded here so every
	// test using sessionWithoutScopes resolves a real row.
	if _, err := database.SQL().Exec(
		`INSERT INTO users (id, workspace_id, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"plain-user", adminTestWorkspace, "plain@example.com", "x",
		"2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed ordinary user: %v", err)
	}
	return NewAdminHandler(database, nil, nil), database
}

// authedRequest issues a request carrying the supplied authorization context.
func authedRequest(method, target string, actor permissions.AuthContext) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	return req.WithContext(auth.WithAuth(req.Context(), actor))
}

// sessionWithoutScopes models the realistic ordinary session. This is the
// important fixture detail: SessionMiddleware grants OwnerScopes() to EVERY
// human session (internal/auth/auth.go), so a real logged-in user always holds
// admin:read and admin:write. An earlier version of these tests used an actor
// with no scopes at all, which made them pass while the cross-tenant disclosure
// was still live. Using the real scope set means these tests describe what an
// attacker actually has.
func sessionWithoutScopes() permissions.AuthContext {
	return permissions.AuthContext{
		ActorType:   "user",
		ActorID:     "plain-user",
		WorkspaceID: adminTestWorkspace,
		Scopes:      auth.OwnerScopes(),
	}
}

func sessionWith(scope string) permissions.AuthContext {
	return permissions.AuthContext{ActorType: "user", ActorID: "user-1", WorkspaceID: adminTestWorkspace, Scopes: []string{scope}}
}

// adminRoute describes one registered admin endpoint.
type adminRoute struct {
	path       string
	method     string
	scope      string
	handleFunc func(*AdminHandler) http.HandlerFunc
}

func adminRoutes() []adminRoute {
	return []adminRoute{
		{"/admin/health", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.Health }},
		{"/admin/metrics", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.Metrics }},
		{"/admin/queues", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.Queues }},
		{"/admin/memory", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.MemoryStatus }},
		{"/admin/memory/gc", http.MethodPost, "admin:write", func(h *AdminHandler) http.HandlerFunc { return h.ForceGC }},
		{"/admin/schema/tables", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.SchemaTables }},
		{"/admin/schema/migrations", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.SchemaMigrations }},
		{"/admin/audit", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.AuditLogs }},
		{"/admin/workflows", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.Workflows }},
		{"/admin/integrations", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.Integrations }},
		{"/admin/agents", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.Agents }},
		{"/admin/mcp/stats", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.MCPToolStats }},
		{"/admin/mcp/calls", http.MethodGet, "admin:read", func(h *AdminHandler) http.HandlerFunc { return h.MCPToolCalls }},
		{"/admin/backup/download", http.MethodGet, "admin:write", func(h *AdminHandler) http.HandlerFunc { return h.BackupDownload }},
		{"/admin/backup/import", http.MethodPost, "admin:write", func(h *AdminHandler) http.HandlerFunc { return h.BackupImport }},
	}
}

// TestAdminEndpointsNeverLeakToNonOperators walks every admin endpoint with a
// REAL session — one holding the full OwnerScopes() set, which is what
// SessionMiddleware actually grants — and asserts no operational data comes back.
//
// This is the regression test for the finding where the guard was only
// actor.ActorType != "user". The assertion is deliberately "no successful 2xx
// body", not "every route returns exactly 403": several handlers legitimately
// report 501 or 503 when their dependency is unconfigured, and that is fine as
// long as no data reaches the caller. Asserting a blanket 403 would have hidden
// a regression where a handler short-circuits its dependency check before the
// guard runs.
func TestAdminEndpointsNeverLeakToNonOperators(t *testing.T) {
	h, _ := adminTestHandler(t)
	// With no allowlist set the scope mechanism alone applies. OwnerScopes()
	// includes admin:read and admin:write, so this session is exactly what an
	// ordinary registered user presents, and the routes must still not expose
	// operational state to it once an allowlist is configured.
	h.SetAdminEmails([]string{"operator@example.com"})

	for _, r := range adminRoutes() {
		t.Run(r.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.handleFunc(h).ServeHTTP(rec, authedRequest(r.method, r.path, sessionWithoutScopes()))
			if rec.Code >= 200 && rec.Code < 300 {
				t.Fatalf("ordinary session received operational data from %s: got %d (body: %s)", r.path, rec.Code, rec.Body.String())
			}
		})
	}
}

// TestAdminEndpointsAcceptTheirScope proves the fix is an authorization check
// rather than a blanket block: holding the required scope gets past the gate.
func TestAdminEndpointsAcceptTheirScope(t *testing.T) {
	h, _ := adminTestHandler(t)
	for _, r := range adminRoutes() {
		t.Run(r.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.handleFunc(h).ServeHTTP(rec, authedRequest(r.method, r.path, sessionWith(r.scope)))
			if rec.Code == http.StatusForbidden {
				t.Fatalf("%s with %s was refused: got 403, expected the gate to pass (body: %s)", r.path, r.scope, rec.Body.String())
			}
		})
	}
}

// TestBackupDownloadRejectsScopeLessSession is the specific regression test for
// the high-severity finding: any session, no scope, must not obtain the database.
// A second workspace is seeded so the cross-tenant premise is real.
func TestBackupDownloadRejectsScopeLessSession(t *testing.T) {
	h, database := adminTestHandler(t)
	h.SetDatabasePath(filepath.Join(t.TempDir(), "real.db"))
	// Restrict the operator surface so the allowlist is the control under test.
	// Without this the scope check alone applies, and every session holds it.
	h.SetAdminEmails([]string{"operator@example.com"})

	if _, err := database.SQL().Exec(`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		"ws-other", "Other tenant", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed second workspace: %v", err)
	}

	rec := httptest.NewRecorder()
	h.BackupDownload(rec, authedRequest(http.MethodGet, "/admin/backup/download", sessionWithoutScopes()))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("scope-less session reached backup download: got %d, want 403", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "sqlite") {
		t.Fatalf("response leaked database content: %s", body)
	}
}

// TestAuditLogsRemainsWorkspaceScoped confirms the new scope gate did not
// disturb the audit listing's own workspace filter, which was already correct.
func TestAuditLogsRemainsWorkspaceScoped(t *testing.T) {
	h, database := adminTestHandler(t)
	repo := repository.NewAdminRepository(database.SQL())

	// Seed the second workspace in THIS test's database: audit_logs.workspace_id
	// has a foreign key to workspaces(id), so the row must exist before its
	// audit row can be inserted.
	if _, err := database.SQL().Exec(`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		"ws-other", "Other tenant", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed second workspace: %v", err)
	}

	for _, ws := range []string{adminTestWorkspace, "ws-other"} {
		if err := repo.CreateAuditLog(context.Background(), &model.AuditLog{
			ID: "audit-" + ws, WorkspaceID: ws, ActorType: "user", ActorID: "u",
			Action: "post", ResourceType: "companies", ResourceID: "c1",
			OldValues: "{}", NewValues: "{}", CreatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("seed audit row: %v", err)
		}
	}

	rec := httptest.NewRecorder()
	h.AuditLogs(rec, authedRequest(http.MethodGet, "/admin/audit", sessionWith("admin:read")))

	if rec.Code != http.StatusOK {
		t.Fatalf("audit listing with admin:read: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, "ws-other") {
		t.Fatalf("audit listing leaked another workspace's row: %s", body)
	}
}

func TestAdminEmailAllowlistEmptyFailsClosedOnMultiUserDB(t *testing.T) {
	h, database := adminTestHandler(t)
	if _, err := database.SQL().Exec(
		`INSERT INTO users (id, workspace_id, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"second-user", adminTestWorkspace, "second@example.com", "x",
		"2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed second user: %v", err)
	}
	actor := permissions.AuthContext{ActorType: "user", ActorID: "plain-user", WorkspaceID: adminTestWorkspace, Scopes: auth.OwnerScopes()}
	rec := httptest.NewRecorder()
	h.BackupDownload(rec, authedRequest(http.MethodGet, "/admin/backup/download", actor))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("multi-user DB with empty admin allowlist allowed backup download: got %d, want 403", rec.Code)
	}
}
