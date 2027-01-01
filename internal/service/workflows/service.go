// Package workflows implements workflow automation engine.
package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"crm.local/internal/jobs"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/service"
	"crm.local/internal/uuid"
)

var errConditionFalse = errors.New("workflow condition evaluated to false")

// ActionHooks wires domain capabilities into workflow steps without package cycles.
type ActionHooks struct {
	AllowedCIDRs     []string
	CreateTask       func(ctx context.Context, workspaceID string, cfg map[string]any, data map[string]any) error
	AssignOwner      func(ctx context.Context, workspaceID string, cfg map[string]any, data map[string]any) error
	AddNote          func(ctx context.Context, workspaceID string, cfg map[string]any, data map[string]any) error
	UpdateField      func(ctx context.Context, workspaceID string, cfg map[string]any, data map[string]any) error
	CreateEmailDraft func(ctx context.Context, workspaceID string, cfg map[string]any, data map[string]any) error
	CallMCP          func(ctx context.Context, workspaceID string, cfg map[string]any, data map[string]any) error
}

// Service provides workflow business logic.
type Service struct {
	repo    *repository.WorkflowRepository
	log     *slog.Logger
	jobPool *jobs.Pool
	hooks   ActionHooks
}

// SetActionHooks configures executable handlers for workflow action/webhook/MCP steps.
func (s *Service) SetActionHooks(hooks ActionHooks) {
	s.hooks = hooks
}

// RecoverStuck marks orphaned running executions failed after restart.
func (s *Service) RecoverStuck(ctx context.Context) {
	if n, err := s.repo.RecoverStuckExecutions(ctx); err != nil {
		s.log.Warn("recover stuck workflow executions failed", "error", err)
	} else if n > 0 {
		s.log.Warn("recovered stuck workflow executions", "count", n)
	}
}

// DispatchEvent triggers active event workflows in workspaceID matching event.
func (s *Service) DispatchEvent(ctx context.Context, workspaceID, event string, data map[string]any) {
	if workspaceID == "" || event == "" || s.jobPool == nil {
		return
	}
	list, err := s.repo.ListActiveByTrigger(ctx, workspaceID, string(model.TriggerEvent))
	if err != nil {
		s.log.Warn("list event workflows failed", "workspace_id", workspaceID, "event", event, "error", err)
		return
	}
	for i := range list {
		wf := list[i]
		if expected, ok := wf.TriggerConfig["event"].(string); ok && expected != "" && expected != "*" && expected != event {
			continue
		}
		actor := permissions.AuthContext{ActorType: "system", ActorID: "workflow-trigger", WorkspaceID: workspaceID, Scopes: []string{"workflows:execute"}}
		if _, err := s.Execute(ctx, actor, wf.ID, data); err != nil {
			s.log.Warn("auto-trigger workflow failed", "workflow_id", wf.ID, "event", event, "error", err)
		}
	}
}

// New returns a workflow service.
func New(repo *repository.WorkflowRepository, log *slog.Logger) *Service {
	return &Service{
		repo: repo,
		log:  log,
	}
}

// SetJobPool sets the job pool for async execution.
func (s *Service) SetJobPool(pool *jobs.Pool) {
	s.jobPool = pool
}

// CreateInput is the input for creating a workflow.
type CreateInput struct {
	Name          string               `json:"name"`
	Description   string               `json:"description,omitempty"`
	TriggerType   model.TriggerType    `json:"trigger_type"`
	TriggerConfig map[string]any       `json:"trigger_config,omitempty"`
	Steps         []model.WorkflowStep `json:"steps,omitempty"`
	Status        model.WorkflowStatus `json:"status,omitempty"`
}

// Create creates a workflow.
func (s *Service) Create(ctx context.Context, actor permissions.AuthContext, in CreateInput) (*model.Workflow, error) {
	if err := permissions.Authorize(actor, "workflows:write"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("name required")
	}
	if in.Status == "" {
		in.Status = model.WorkflowDraft
	}

	now := time.Now().UTC()
	w := &model.Workflow{
		ID:            uuid.New(),
		WorkspaceID:   actor.WorkspaceID,
		Name:          in.Name,
		Description:   in.Description,
		TriggerType:   in.TriggerType,
		TriggerConfig: in.TriggerConfig,
		Steps:         in.Steps,
		Status:        in.Status,
		CreatedBy:     actor.ActorID,
		UpdatedBy:     actor.ActorID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.repo.Create(ctx, w); err != nil {
		return nil, fmt.Errorf("create workflow: %w", err)
	}

	s.log.Info("workflow created", "id", w.ID, "actor", actor.ActorID)
	return w, nil
}

// Get returns a workflow by ID.
func (s *Service) Get(ctx context.Context, actor permissions.AuthContext, id string) (*model.Workflow, error) {
	if err := permissions.Authorize(actor, "workflows:read"); err != nil {
		return nil, err
	}
	w, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if w == nil || w.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	return w, nil
}

// ListInput holds pagination and filter params.
type ListInput struct {
	WorkspaceID string `json:"workspace_id"`
	Query       string `json:"q"`
	Status      string `json:"status"`
	Limit       int    `json:"limit"`
	Offset      int    `json:"offset"`
	Sort        string `json:"sort"`
	Order       string `json:"order"`
}

// List returns a page of workflows.
func (s *Service) List(ctx context.Context, actor permissions.AuthContext, in ListInput) (repository.Page[model.Workflow], error) {
	if err := permissions.Authorize(actor, "workflows:read"); err != nil {
		return repository.Page[model.Workflow]{}, err
	}
	return s.repo.List(ctx, repository.WorkflowListOptions{
		WorkspaceID: actor.WorkspaceID,
		Query:       in.Query,
		Status:      in.Status,
		Limit:       in.Limit,
		Offset:      in.Offset,
		Sort:        in.Sort,
		Order:       in.Order,
	})
}

// UpdateInput holds updatable fields.
type UpdateInput struct {
	Name          *string               `json:"name,omitempty"`
	Description   *string               `json:"description,omitempty"`
	TriggerType   *model.TriggerType    `json:"trigger_type,omitempty"`
	TriggerConfig map[string]any        `json:"trigger_config,omitempty"`
	Steps         []model.WorkflowStep  `json:"steps,omitempty"`
	Status        *model.WorkflowStatus `json:"status,omitempty"`
}

// Update modifies a workflow.
func (s *Service) Update(ctx context.Context, actor permissions.AuthContext, id string, in UpdateInput) (*model.Workflow, error) {
	if err := permissions.Authorize(actor, "workflows:write"); err != nil {
		return nil, err
	}
	w, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if w == nil || w.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}

	applyUpdate(w, in)
	w.UpdatedAt = time.Now().UTC()
	w.UpdatedBy = actor.ActorID

	if err := s.repo.Update(ctx, w); err != nil {
		return nil, fmt.Errorf("update workflow: %w", err)
	}

	s.log.Info("workflow updated", "id", w.ID, "actor", actor.ActorID)
	return w, nil
}

// Archive soft-deletes a workflow.
func (s *Service) Archive(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "workflows:write"); err != nil {
		return err
	}
	w, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if w == nil || w.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.repo.Archive(ctx, id, now); err != nil {
		return fmt.Errorf("archive workflow: %w", err)
	}

	s.log.Info("workflow archived", "id", id, "actor", actor.ActorID)
	return nil
}

const MaxTriggerDataBytes = 64 << 10

// Execute triggers a workflow execution.
func (s *Service) Execute(ctx context.Context, actor permissions.AuthContext, id string, triggerData map[string]any) (*model.Execution, error) {
	if err := permissions.Authorize(actor, "workflows:execute"); err != nil {
		return nil, err
	}
	if len(triggerData) > 0 {
		encoded, err := json.Marshal(triggerData)
		if err != nil {
			return nil, &repository.ValidationError{Message: "invalid trigger_data"}
		}
		if len(encoded) > MaxTriggerDataBytes {
			return nil, &repository.ValidationError{Message: "trigger_data exceeds 64 KiB limit"}
		}
	}
	w, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if w == nil || w.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	if w.Status != model.WorkflowActive {
		return nil, fmt.Errorf("workflow is not active")
	}

	// Create execution record
	exec := &model.Execution{
		ID:          uuid.New(),
		WorkflowID:  w.ID,
		WorkspaceID: actor.WorkspaceID,
		Status:      "running",
		TriggerData: triggerData,
		StepsTotal:  len(w.Steps),
		StartedAt:   time.Now().UTC(),
		CreatedAt:   time.Now().UTC(),
	}

	if err := s.repo.CreateExecution(ctx, exec); err != nil {
		return nil, fmt.Errorf("create execution: %w", err)
	}

	// Workers own a copy; returning the same pointer would race JSON encoding.
	work := *exec
	if s.jobPool == nil {
		exec.Status = "failed"
		exec.ErrorMessage = "workflow worker pool unavailable"
		now := time.Now().UTC()
		exec.CompletedAt = &now
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		_ = s.repo.UpdateExecution(rctx, exec)
		cancel()
		return nil, fmt.Errorf("workflow worker pool unavailable")
	}
	if err := s.jobPool.EnqueueErr(ctx, "workflow_execution", func(jobCtx context.Context) error { return s.runWorkflow(jobCtx, &work, w) }); err != nil {
		exec.Status = "failed"
		exec.ErrorMessage = err.Error()
		now := time.Now().UTC()
		exec.CompletedAt = &now
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		_ = s.repo.UpdateExecution(rctx, exec)
		cancel()
		return nil, err
	}

	s.log.Info("workflow execution started", "execution_id", exec.ID, "workflow_id", w.ID, "actor", actor.ActorID)
	return exec, nil
}

// runWorkflow executes the workflow steps.
func (s *Service) runWorkflow(ctx context.Context, exec *model.Execution, w *model.Workflow) error {
	for i, step := range w.Steps {
		if latest, err := s.repo.GetExecution(ctx, exec.ID); err == nil && latest != nil && latest.Status == "cancelled" {
			return nil
		}

		exec.StepsRun = i
		if err := s.repo.UpdateExecution(ctx, exec); err != nil {
			s.log.Error("failed to update execution progress", "error", err)
		}

		if err := s.executeStep(ctx, exec, w, step); err != nil {
			if errors.Is(err, errConditionFalse) {
				s.log.Info("workflow condition false; stopping remaining steps", "execution_id", exec.ID, "step", step.Name)
				break
			}
			s.log.Error("workflow step failed", "execution_id", exec.ID, "step", step.Name, "error", err)
			exec.Status = "failed"
			exec.ErrorMessage = err.Error()
			now := time.Now().UTC()
			exec.CompletedAt = &now
			uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			if err := s.repo.UpdateExecution(uctx, exec); err != nil {
				s.log.Error("failed to update failed execution", "error", err)
			}
			s.updateWorkflowStats(uctx, w, false)
			cancel()
			return err
		}
	}

	// Success
	exec.Status = "completed"
	exec.StepsRun = len(w.Steps)
	now := time.Now().UTC()
	exec.CompletedAt = &now
	uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	if err := s.repo.UpdateExecution(uctx, exec); err != nil {
		s.log.Error("failed to update completed execution", "error", err)
	}
	s.updateWorkflowStats(uctx, w, true)
	cancel()
	s.log.Info("workflow execution completed", "execution_id", exec.ID)
	return nil
}

// executeStep executes a single workflow step.
func (s *Service) executeStep(ctx context.Context, exec *model.Execution, w *model.Workflow, step model.WorkflowStep) error {
	s.log.Debug("executing workflow step", "execution_id", exec.ID, "step", step.Name, "type", step.Type)

	switch step.Type {
	case model.StepAction:
		return s.executeAction(ctx, exec, w, step)
	case model.StepCondition:
		return s.executeCondition(ctx, exec, w, step)
	case model.StepDelay:
		return s.executeDelay(ctx, exec, w, step)
	case model.StepWebhook:
		return s.executeWebhook(ctx, exec, w, step)
	case model.StepMCPCall:
		return s.executeMCPCall(ctx, exec, w, step)
	default:
		return fmt.Errorf("unknown step type: %s", step.Type)
	}
}

func (s *Service) executeAction(ctx context.Context, exec *model.Execution, w *model.Workflow, step model.WorkflowStep) error {
	action := step.Config["action"]
	if action == nil {
		return fmt.Errorf("action not specified")
	}

	switch action {
	case "create_task":
		return s.actionCreateTask(ctx, exec, step)
	case "assign_owner":
		return s.actionAssignOwner(ctx, exec, step)
	case "add_note":
		return s.actionAddNote(ctx, exec, step)
	case "update_field":
		return s.actionUpdateField(ctx, exec, step)
	case "create_email_draft":
		return s.actionCreateEmailDraft(ctx, exec, step)
	case "notify":
		return s.actionNotify(ctx, exec, step)
	default:
		return fmt.Errorf("unknown action: %v", action)
	}
}

func (s *Service) actionCreateTask(ctx context.Context, exec *model.Execution, step model.WorkflowStep) error {
	if s.hooks.CreateTask == nil {
		return service.ErrNotConfigured
	}
	return s.hooks.CreateTask(ctx, exec.WorkspaceID, step.Config, exec.TriggerData)
}

func (s *Service) actionAssignOwner(ctx context.Context, exec *model.Execution, step model.WorkflowStep) error {
	if s.hooks.AssignOwner == nil {
		return service.ErrNotConfigured
	}
	return s.hooks.AssignOwner(ctx, exec.WorkspaceID, step.Config, exec.TriggerData)
}

func (s *Service) actionAddNote(ctx context.Context, exec *model.Execution, step model.WorkflowStep) error {
	if s.hooks.AddNote == nil {
		return service.ErrNotConfigured
	}
	return s.hooks.AddNote(ctx, exec.WorkspaceID, step.Config, exec.TriggerData)
}

func (s *Service) actionUpdateField(ctx context.Context, exec *model.Execution, step model.WorkflowStep) error {
	if s.hooks.UpdateField == nil {
		return service.ErrNotConfigured
	}
	return s.hooks.UpdateField(ctx, exec.WorkspaceID, step.Config, exec.TriggerData)
}

func (s *Service) actionCreateEmailDraft(ctx context.Context, exec *model.Execution, step model.WorkflowStep) error {
	if s.hooks.CreateEmailDraft == nil {
		return service.ErrNotConfigured
	}
	return s.hooks.CreateEmailDraft(ctx, exec.WorkspaceID, step.Config, exec.TriggerData)
}

func (s *Service) actionNotify(ctx context.Context, exec *model.Execution, step model.WorkflowStep) error {
	msg, _ := step.Config["message"].(string)
	s.log.Info("workflow notify", "execution_id", exec.ID, "workspace_id", exec.WorkspaceID, "message", msg)
	return nil
}

func (s *Service) executeCondition(ctx context.Context, exec *model.Execution, w *model.Workflow, step model.WorkflowStep) error {
	field, _ := step.Config["field"].(string)
	field = strings.TrimSpace(field)
	if field == "" {
		return fmt.Errorf("condition field is required")
	}
	op, _ := step.Config["op"].(string)
	if op == "" {
		op = "eq"
	}
	actual, exists := exec.TriggerData[field]
	expected := step.Config["value"]
	ok := false
	switch strings.ToLower(op) {
	case "exists":
		ok = exists && actual != nil && fmt.Sprint(actual) != ""
	case "eq", "==":
		ok = exists && fmt.Sprint(actual) == fmt.Sprint(expected)
	case "neq", "!=":
		ok = !exists || fmt.Sprint(actual) != fmt.Sprint(expected)
	case "contains":
		ok = exists && strings.Contains(strings.ToLower(fmt.Sprint(actual)), strings.ToLower(fmt.Sprint(expected)))
	case "gt", ">":
		af, aerr := strconv.ParseFloat(fmt.Sprint(actual), 64)
		ef, eerr := strconv.ParseFloat(fmt.Sprint(expected), 64)
		ok = exists && aerr == nil && eerr == nil && af > ef
	case "lt", "<":
		af, aerr := strconv.ParseFloat(fmt.Sprint(actual), 64)
		ef, eerr := strconv.ParseFloat(fmt.Sprint(expected), 64)
		ok = exists && aerr == nil && eerr == nil && af < ef
	default:
		return fmt.Errorf("unsupported condition operator: %s", op)
	}
	if !ok {
		return errConditionFalse
	}
	return nil
}

func (s *Service) executeDelay(ctx context.Context, exec *model.Execution, w *model.Workflow, step model.WorkflowStep) error {
	durationStr, ok := step.Config["duration"].(string)
	if !ok {
		return fmt.Errorf("delay duration not specified")
	}
	duration, err := time.ParseDuration(durationStr)
	if err != nil {
		return fmt.Errorf("invalid duration: %w", err)
	}
	s.log.Info("delay step", "execution_id", exec.ID, "duration", duration)
	// Cap in-worker sleeps to 30s so callers cannot starve the shared job pool.
	if duration < 0 || duration > 30*time.Second {
		return fmt.Errorf("delay duration must be between zero and 30s")
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) executeWebhook(ctx context.Context, exec *model.Execution, w *model.Workflow, step model.WorkflowStep) error {
	rawURL, _ := step.Config["url"].(string)
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("webhook url is required")
	}
	if err := security.ValidateSSRFURL(rawURL, security.SecurityConfig{SSRFBlockPrivateIPs: true, SSRFAllowedCIDRs: s.hooks.AllowedCIDRs}); err != nil {
		return fmt.Errorf("webhook URL blocked by SSRF protection: %w", err)
	}
	bodyBytes, err := json.Marshal(map[string]any{
		"workflow_id":  w.ID,
		"execution_id": exec.ID,
		"step":         step.Name,
		"data":         exec.TriggerData,
	})
	if err != nil {
		return err
	}
	client := security.SecureHTTPClient(security.SecureHTTPClientConfig{
		Timeout:         10 * time.Second,
		BlockPrivateIPs: true,
		AllowedCIDRs:    s.hooks.AllowedCIDRs,
		MaxResponseSize: 1024 * 1024,
	})
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "CRM-Workflow/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("workflow webhook failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("workflow webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (s *Service) executeMCPCall(ctx context.Context, exec *model.Execution, w *model.Workflow, step model.WorkflowStep) error {
	if s.hooks.CallMCP == nil {
		return service.ErrNotConfigured
	}
	return s.hooks.CallMCP(ctx, exec.WorkspaceID, step.Config, exec.TriggerData)
}

func (s *Service) updateWorkflowStats(ctx context.Context, w *model.Workflow, success bool) {
	if err := s.repo.RecordResult(ctx, w.ID, success, time.Now().UTC()); err != nil {
		s.log.Error("failed to update workflow stats", "error", err)
	}
}

// CountExecutions returns the total matching workflow executions.
func (s *Service) CountExecutions(ctx context.Context, actor permissions.AuthContext, workflowID, status string) (int, error) {
	if err := permissions.Authorize(actor, "workflows:read"); err != nil {
		return 0, err
	}
	return s.repo.CountExecutions(ctx, actor.WorkspaceID, workflowID, status)
}

// GetExecution returns a workflow execution by ID.
func (s *Service) GetExecution(ctx context.Context, actor permissions.AuthContext, id string) (*model.Execution, error) {
	if err := permissions.Authorize(actor, "workflows:read"); err != nil {
		return nil, err
	}
	exec, err := s.repo.GetExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	if exec == nil || exec.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	return exec, nil
}

// ListExecutions returns a page of workflow executions.
func (s *Service) ListExecutions(ctx context.Context, actor permissions.AuthContext, workflowID, status string, limit, offset int) ([]model.Execution, error) {
	if err := permissions.Authorize(actor, "workflows:read"); err != nil {
		return nil, err
	}
	return s.repo.ListExecutions(ctx, actor.WorkspaceID, workflowID, status, limit, offset)
}

func applyUpdate(w *model.Workflow, in UpdateInput) {
	if in.Name != nil {
		w.Name = *in.Name
	}
	if in.Description != nil {
		w.Description = *in.Description
	}
	if in.TriggerType != nil {
		w.TriggerType = *in.TriggerType
	}
	if in.TriggerConfig != nil {
		w.TriggerConfig = in.TriggerConfig
	}
	if in.Steps != nil {
		w.Steps = in.Steps
	}
	if in.Status != nil {
		w.Status = *in.Status
	}
}
