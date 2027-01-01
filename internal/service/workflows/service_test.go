package workflows

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"crm.local/internal/model"
)

func TestExecuteConditionOperators(t *testing.T) {
	svc := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	exec := &model.Execution{
		ID:          "ex1",
		WorkspaceID: "ws1",
		TriggerData: map[string]any{"status": "qualified", "score": 85, "name": "Acme Corp"},
	}
	cases := []struct {
		name string
		cfg  map[string]any
		pass bool
	}{
		{"eq pass", map[string]any{"field": "status", "op": "eq", "value": "qualified"}, true},
		{"eq fail", map[string]any{"field": "status", "op": "eq", "value": "new"}, false},
		{"neq pass", map[string]any{"field": "status", "op": "neq", "value": "lost"}, true},
		{"contains pass", map[string]any{"field": "name", "op": "contains", "value": "acme"}, true},
		{"exists pass", map[string]any{"field": "score", "op": "exists"}, true},
		{"exists fail", map[string]any{"field": "missing", "op": "exists"}, false},
		{"gt pass", map[string]any{"field": "score", "op": "gt", "value": 80}, true},
		{"lt fail", map[string]any{"field": "score", "op": "lt", "value": 50}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.executeCondition(context.Background(), exec, &model.Workflow{}, model.WorkflowStep{Config: tc.cfg})
			if tc.pass && err != nil {
				t.Fatalf("expected pass, got %v", err)
			}
			if !tc.pass && !errors.Is(err, errConditionFalse) {
				t.Fatalf("expected errConditionFalse, got %v", err)
			}
		})
	}
	if err := svc.actionNotify(context.Background(), exec, model.WorkflowStep{Config: map[string]any{"message": "hello"}}); err != nil {
		t.Fatalf("actionNotify failed: %v", err)
	}
}
