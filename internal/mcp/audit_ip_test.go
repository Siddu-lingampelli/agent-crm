package mcp

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"crm.local/internal/auth"
	"crm.local/internal/db"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/service/companies"
)

func openMCPAuditTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{
		Path:              filepath.Join(t.TempDir(), "mcp.db"),
		MaxOpenConns:      2,
		MaxIdleConns:      1,
		PRAGMAJournalMode: "WAL",
	}, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database.SQL()
}

func invokeMCPToolCall(t *testing.T, srv *Server, ctx context.Context, xff string) {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"companies.list","arguments":{}}}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	actor := permissions.AuthContext{ActorType: "agent", ActorID: "agent-1", WorkspaceID: "ws-1", Scopes: []string{"companies:read"}}
	req = req.WithContext(auth.WithAuth(ctx, actor))
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
}

func TestAuditIPIgnoresForgedHeaderWithAndWithoutPeer(t *testing.T) {
	sqlDB := openMCPAuditTestDB(t)
	oauthRepo := repository.NewOAuthRepository(sqlDB)
	companySvc := companies.New(repository.NewCompanyRepository(sqlDB), slog.New(slog.DiscardHandler))
	srv := NewServer(&CRMTools{companySvc: companySvc}, &Instrumentation{Repo: oauthRepo})
	t.Cleanup(srv.Shutdown)

	// Case 1: peer recorded -> socket peer wins over forged X-Forwarded-For.
	invokeMCPToolCall(t, srv, WithPeerIP(context.Background(), "198.51.100.44"), "203.0.113.99")
	// Case 2: peer absent -> forged X-Forwarded-For is still ignored (stored empty).
	invokeMCPToolCall(t, srv, context.Background(), "203.0.113.99")

	calls, err := oauthRepo.ListMCPToolCalls(context.Background(), "ws-1", 10)
	if err != nil {
		t.Fatalf("list tool calls: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("got %d tool calls, want 2", len(calls))
	}
	ips := map[string]int{}
	for _, c := range calls {
		ips[c.IPAddress]++
	}
	if ips["198.51.100.44"] != 1 || ips[""] != 1 {
		t.Fatalf("unexpected audit IPs: %+v (want 198.51.100.44 and empty, never forged 203.0.113.99)", ips)
	}
}
