package permissions

import (
	"errors"
	"testing"
)

func TestAuthorizeDenyByDefault(t *testing.T) {
	if err := Authorize(AuthContext{}, "contacts:read"); !errors.Is(err, ErrNoWorkspace) {
		t.Fatalf("expected ErrNoWorkspace, got %v", err)
	}
	if err := Authorize(AuthContext{WorkspaceID: "ws1"}, "contacts:read"); !errors.Is(err, ErrNoActor) {
		t.Fatalf("expected ErrNoActor, got %v", err)
	}
	ctx := AuthContext{WorkspaceID: "ws1", ActorID: "u1", Scopes: []string{"contacts:read", "*"}}
	if err := Authorize(ctx, "contacts:write"); !errors.Is(err, ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied (no wildcard), got %v", err)
	}
	if err := Authorize(ctx, " contacts:read "); err != nil {
		t.Fatalf("expected trimmed exact match to succeed, got %v", err)
	}
}
