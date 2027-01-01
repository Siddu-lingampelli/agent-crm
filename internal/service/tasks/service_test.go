package tasks

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestCreateDeniesWithoutScopeAndValidatesTitle(t *testing.T) {
	svc := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.Create(context.Background(), permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1"}, CreateInput{Title: "Task"}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"tasks:write"}}
	if _, err := svc.Create(context.Background(), actor, CreateInput{Title: "   "}); err == nil {
		t.Fatal("expected blank title error")
	}
}
