package dashboard

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/permissions"
)

func TestGetDashboardMetricsDeniesWithoutScope(t *testing.T) {
	svc := New(nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.GetDashboardMetrics(context.Background(), permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1"}); !errors.Is(err, permissions.ErrScopeDenied) {
		t.Fatalf("expected ErrScopeDenied, got %v", err)
	}
}
