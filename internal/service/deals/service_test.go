package deals

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestCreateDeniesWithoutScopeAndValidatesFields(t *testing.T) {
	svc := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.Create(context.Background(), permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1"}, CreateInput{Name: "Deal"}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"deals:write"}}
	if _, err := svc.Create(context.Background(), actor, CreateInput{Name: "   "}); err == nil {
		t.Fatal("expected blank deal name error")
	}
	if _, err := svc.Create(context.Background(), actor, CreateInput{Name: "Deal"}); err == nil {
		t.Fatal("expected missing pipeline_id/stage_id validation error")
	}
}
