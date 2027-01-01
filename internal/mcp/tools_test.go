package mcp

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"crm.local/internal/auth"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/service/admin"
	"crm.local/internal/service/mail"
)

func TestAdminToolsRequireOperatorAllowlistAndFailClosedOnMultiUser(t *testing.T) {
	sqlDB := openMCPAuditTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := sqlDB.Exec(`INSERT INTO workspaces (id, name, created_at) VALUES ('ws-1', 'WS', ?)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO users (id, workspace_id, email, password_hash, created_at, updated_at) VALUES ('u1', 'ws-1', 'owner@example.com', 'x', ?, ?), ('u2', 'ws-1', 'member@example.com', 'x', ?, ?)`, now, now, now, now); err != nil {
		t.Fatal(err)
	}
	adminRepo := repository.NewAdminRepository(sqlDB)
	tools := &CRMTools{
		adminSvc: admin.New(adminRepo, slog.New(slog.DiscardHandler)),
	}
	t.Cleanup(tools.Shutdown)

	// Empty allowlist on multi-user DB fails closed.
	tools.SetAdminEmails(nil, adminRepo)
	memberCtx := auth.WithAuth(context.Background(), permissions.AuthContext{
		ActorType: "user", ActorID: "u2", WorkspaceID: "ws-1", Scopes: auth.OwnerScopes(),
	})
	if res, _, err := tools.getSchema(memberCtx, nil, struct{}{}); err == nil && (res == nil || !res.IsError) {
		t.Fatal("expected admin.schema.get to fail closed on multi-user DB without allowlist")
	}

	// Allowlist permits operator and rejects member.
	tools.SetAdminEmails([]string{"owner@example.com"}, adminRepo)
	if res, _, err := tools.getSchema(memberCtx, nil, struct{}{}); err == nil && (res == nil || !res.IsError) {
		t.Fatal("expected non-operator member to be denied admin.schema.get")
	}
	ownerCtx := auth.WithAuth(context.Background(), permissions.AuthContext{
		ActorType: "user", ActorID: "u1", WorkspaceID: "ws-1", Scopes: auth.OwnerScopes(),
	})
	if _, _, err := tools.getSchema(ownerCtx, nil, struct{}{}); err != nil {
		t.Fatalf("expected operator owner to be allowed admin.schema.get: %v", err)
	}
}

func TestBeginOAuthConnectRequiresIntegrationsWrite(t *testing.T) {
	sqlDB := openMCPAuditTestDB(t)
	mailSvc := mail.New(repository.NewMailRepository(sqlDB), nil, nil, mail.Config{
		TrackingBaseURL: "https://crm.example.com",
	}, slog.New(slog.DiscardHandler))
	tools := &CRMTools{mailSvc: mailSvc}
	t.Cleanup(tools.Shutdown)

	readOnlyCtx := auth.WithAuth(context.Background(), permissions.AuthContext{
		ActorType: "agent", ActorID: "a1", WorkspaceID: "ws-1", Scopes: []string{"integrations:read"},
	})
	if res, _, err := tools.beginOAuthConnect(readOnlyCtx, nil, oauthConnectArgs{Provider: "google"}); err == nil && (res == nil || !res.IsError) {
		t.Fatal("expected mail.oauth.connect to reject caller without integrations:write")
	}
}

func TestCreatePipelineSetsDefaultWonAndLostCategories(t *testing.T) {
	sqlDB := openMCPAuditTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := sqlDB.Exec(`INSERT INTO workspaces (id, name, created_at) VALUES ('ws-1', 'WS', ?)`, now); err != nil {
		t.Fatal(err)
	}
	tools := &CRMTools{pipelineRepo: repository.NewPipelineRepository(sqlDB)}
	t.Cleanup(tools.Shutdown)

	ctx := auth.WithAuth(context.Background(), permissions.AuthContext{
		ActorType: "user", ActorID: "u1", WorkspaceID: "ws-1", Scopes: auth.OwnerScopes(),
	})
	_, out, err := tools.createPipeline(ctx, nil, createPipelineArgs{Name: "Sales"})
	if err != nil {
		t.Fatal(err)
	}
	saved, ok := out["pipeline"].(*model.Pipeline)
	if !ok || saved == nil {
		t.Fatalf("unexpected pipeline output: %#v", out["pipeline"])
	}
	_, stages, err := tools.pipelineRepo.Get(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	cats := map[string]string{}
	for _, st := range stages {
		cats[st.Name] = st.Category
	}
	if cats["Won"] != "won" || cats["Lost"] != "lost" || cats["Qualification"] != "open" {
		t.Fatalf("unexpected default stage categories: %+v", cats)
	}
}
