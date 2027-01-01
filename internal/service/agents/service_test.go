package agents

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestCreateAgentRequiresHumanAndScope(t *testing.T) {
	svc := New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	agentActor := permissions.AuthContext{ActorType: "agent", ActorID: "a1", WorkspaceID: "ws1", Scopes: []string{"agents:write"}}
	if _, err := svc.CreateAgent(context.Background(), agentActor, CreateAgentInput{Name: "bot"}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected agent actor rejected on CreateAgent, got %v", err)
	}
	human := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"agents:write"}}
	if _, err := svc.CreateAgent(context.Background(), human, CreateAgentInput{Name: "   "}); err == nil {
		t.Fatal("expected blank agent name error")
	}
}
