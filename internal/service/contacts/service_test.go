package contacts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestCreateDeniesWithoutScopeAndValidatesFirstName(t *testing.T) {
	svc := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.Create(context.Background(), permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1"}, CreateInput{FirstName: "Ada"}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"contacts:write"}}
	if _, err := svc.Create(context.Background(), actor, CreateInput{FirstName: "  "}); err == nil {
		t.Fatal("expected blank first_name error")
	}
}
