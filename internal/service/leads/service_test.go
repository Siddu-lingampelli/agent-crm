package leads

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestCreateDeniesWithoutScopeAndRejectsConverted(t *testing.T) {
	svc := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.Create(context.Background(), permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1"}, CreateInput{DisplayName: "Lead"}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"leads:write"}}
	if _, err := svc.Create(context.Background(), actor, CreateInput{DisplayName: "Lead", Status: "converted"}); err == nil {
		t.Fatal("expected status=converted to be rejected on Create")
	}
}
