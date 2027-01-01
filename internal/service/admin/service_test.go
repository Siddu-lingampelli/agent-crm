package admin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestAdminServiceDeniesWithoutScope(t *testing.T) {
	svc := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	actor := permissions.AuthContext{ActorType: "agent", ActorID: "a1", WorkspaceID: "ws1"}
	if _, err := svc.ListAuditLogs(context.Background(), actor, ListAuditLogsInput{}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
	if _, err := svc.GetSetting(context.Background(), actor, "cat", "k"); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
}
