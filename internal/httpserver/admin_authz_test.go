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
	return NewAdminHandler(database, nil, nil), database
}

// authedRequest issues a request carrying the supplied authorization context.
func authedRequest(method, target string, actor permissions.AuthContext) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	return req.WithContext(auth.WithAuth(req.Context(), actor))
}

// sessionWithoutScopes is an ordinary authenticated session. Before the fix this
// was enough to reach every /api/v1/admin/* route.
func sessionWithoutScopes() permissions.AuthContext {
	return permissions.AuthContext{ActorType: "user", ActorID: "attacker", WorkspaceID: adminTestWorkspace}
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

// TestAdminEndpointsRequireAScope walks every registered admin endpoint and
// asserts that a scope-less session is refused with 403. This is the regression
// test for the finding where the guard was only actor.ActorType != "user".
func TestAdminEndpointsRequireAScope(t *testing.T) {
	h, _ := adminTestHandler(t)
	for _, r := range adminRoutes() {
		t.Run(r.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.handleFunc(h).ServeHTTP(rec, authedRequest(r.method, r.path, sessionWithoutScopes()))
			if rec.Code != http.StatusForbidden {
				t.Fatalf("scope-less session reached %s: got %d, want 403 (body: %s)", r.path, rec.Code, rec.Body.String())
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
