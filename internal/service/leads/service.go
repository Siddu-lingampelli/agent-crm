// Package leads implements the lead domain service.
package leads

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/uuid"
)

// Service provides lead business logic with authorization.
type Service struct {
	repo    *repository.LeadRepository
	log     *slog.Logger
	onEvent func(context.Context, string, string, map[string]any)
}

func (s *Service) SetEventHook(fn func(context.Context, string, string, map[string]any)) { s.onEvent = fn }

func (s *Service) emit(ctx context.Context, wsID, event string, data map[string]any) {
	if s.onEvent != nil {
		s.onEvent(ctx, wsID, event, data)
	}
}

// New returns a lead service.
func New(repo *repository.LeadRepository, log *slog.Logger) *Service {
	return &Service{repo: repo, log: log}
}

// CreateInput is the MCP/REST payload for creating a lead.
//
// Only DisplayName is genuinely required. Every other field carries omitempty so
// the MCP JSON-schema generator (jsonschema-go) does not mark it required — it
// adds any field lacking omitempty/omitzero to "required", which forced MCP
// clients to send empty strings for company_id, owner_id and a dozen more.
type CreateInput struct {
	DisplayName    string         `json:"display_name"`
	FirstName      string         `json:"first_name,omitempty"`
	LastName       string         `json:"last_name,omitempty"`
	Email          string         `json:"email,omitempty"`
	Phone          string         `json:"phone,omitempty"`
	CompanyName    string         `json:"company_name,omitempty"`
	CompanyID      string         `json:"company_id,omitempty"`
	JobTitle       string         `json:"job_title,omitempty"`
	Status         string         `json:"status,omitempty"`
	Source         string         `json:"source,omitempty"`
	OwnerID        string         `json:"owner_id,omitempty"`
	Priority       string         `json:"priority,omitempty"`
	EstimatedValue *int64         `json:"estimated_value,omitempty"`
	Currency       string         `json:"currency,omitempty"`
	LeadScore      *int           `json:"lead_score,omitempty"`
	ExpectedClose  string         `json:"expected_close,omitempty"`
	FollowUpDate   string         `json:"follow_up_date,omitempty"`
	Tags           []string       `json:"tags,omitempty"`
	CustomFields   map[string]any `json:"custom_fields,omitempty"`
	Description    string         `json:"description,omitempty"`
	Qualification  string         `json:"qualification,omitempty"`
}

type ListInput struct {
	WorkspaceID string `json:"workspace_id"`
	Query       string `json:"q"`
	Status      string `json:"status"`
	Source      string `json:"source"`
	OwnerID     string `json:"owner_id"`
	Priority    string `json:"priority"`
	Limit       int    `json:"limit"`
	Offset      int    `json:"offset"`
	Sort        string `json:"sort"`
	Order       string `json:"order"`
}

type UpdateInput struct {
	ID             string         `json:"id"`
	DisplayName    *string        `json:"display_name,omitempty"`
	FirstName      *string        `json:"first_name,omitempty"`
	LastName       *string        `json:"last_name,omitempty"`
	Email          *string        `json:"email,omitempty"`
	Phone          *string        `json:"phone,omitempty"`
	CompanyName    *string        `json:"company_name,omitempty"`
	CompanyID      *string        `json:"company_id,omitempty"`
	JobTitle       *string        `json:"job_title,omitempty"`
	Status         *string        `json:"status,omitempty"`
	Source         *string        `json:"source,omitempty"`
	OwnerID        *string        `json:"owner_id,omitempty"`
	Priority       *string        `json:"priority,omitempty"`
	EstimatedValue *int64         `json:"estimated_value,omitempty"`
	Currency       *string        `json:"currency,omitempty"`
	LeadScore      *int           `json:"lead_score,omitempty"`
	ExpectedClose  *string        `json:"expected_close,omitempty"`
	FollowUpDate   *string        `json:"follow_up_date,omitempty"`
	Tags           []string       `json:"tags,omitempty"`
	CustomFields   map[string]any `json:"custom_fields,omitempty"`
	Description    *string        `json:"description,omitempty"`
	Qualification  *string        `json:"qualification,omitempty"`
}

type ConvertInput struct {
	ContactID     string `json:"contact_id,omitempty"`
	CompanyID     string `json:"company_id,omitempty"`
	DealName      string `json:"deal_name,omitempty"`
	PipelineID    string `json:"pipeline_id,omitempty"`
	StageID       string `json:"stage_id,omitempty"`
	Amount        int64  `json:"amount,omitempty"`
	Currency      string `json:"currency,omitempty"`
	ExpectedClose string `json:"expected_close,omitempty"`
}

func (s *Service) Create(ctx context.Context, actor permissions.AuthContext, in CreateInput) (*model.Lead, error) {
	if err := permissions.Authorize(actor, "leads:write"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.DisplayName) == "" {
		return nil, fmt.Errorf("display name required")
	}
	if in.Status == "" {
		in.Status = "new"
	}
	if strings.EqualFold(strings.TrimSpace(in.Status), "converted") {
		return nil, &repository.ValidationError{Message: "cannot create a lead with status 'converted'; use lead conversion"}
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	c := &model.Lead{
		ID:             uuid.New(),
		WorkspaceID:    actor.WorkspaceID,
		DisplayName:    in.DisplayName,
		FirstName:      in.FirstName,
		LastName:       in.LastName,
		Email:          in.Email,
		Phone:          in.Phone,
		CompanyName:    in.CompanyName,
		CompanyID:      in.CompanyID,
		JobTitle:       in.JobTitle,
		Status:         in.Status,
		Source:         in.Source,
		OwnerID:        in.OwnerID,
		Priority:       in.Priority,
		EstimatedValue: in.EstimatedValue,
		Currency:       in.Currency,
		LeadScore:      in.LeadScore,
		ExpectedClose:  in.ExpectedClose,
		FollowUpDate:   in.FollowUpDate,
		Tags:           in.Tags,
		CustomFields:   in.CustomFields,
		Description:    in.Description,
		Qualification:  in.Qualification,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
		CreatedBy:      actor.ActorID,
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, fmt.Errorf("create lead: %w", err)
	}
	s.log.Info("lead created", "id", c.ID, "actor", actor.ActorID)
	s.emit(ctx, actor.WorkspaceID, "lead.created", map[string]any{"id": c.ID, "email": c.Email, "status": c.Status})
	return c, nil
}

func (s *Service) Get(ctx context.Context, actor permissions.AuthContext, id string) (*model.Lead, error) {
	if err := permissions.Authorize(actor, "leads:read"); err != nil {
		return nil, err
	}
	c, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil || c.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	return c, nil
}

func (s *Service) List(ctx context.Context, actor permissions.AuthContext, in ListInput) (repository.Page[model.Lead], error) {
	if err := permissions.Authorize(actor, "leads:read"); err != nil {
		return repository.Page[model.Lead]{}, err
	}
	return s.repo.List(ctx, repository.LeadListOptions{
		WorkspaceID: actor.WorkspaceID,
		Query:       in.Query,
		Status:      in.Status,
		Source:      in.Source,
		// OwnerID uses query param directly in repo via where clause
		OwnerID:  in.OwnerID,
		Priority: in.Priority,
		Limit:    in.Limit,
		Offset:   in.Offset,
		Sort:     in.Sort,
		Order:    in.Order,
	})
}

func (s *Service) Update(ctx context.Context, actor permissions.AuthContext, id string, in UpdateInput) (*model.Lead, error) {
	if err := permissions.Authorize(actor, "leads:write"); err != nil {
		return nil, err
	}
	c, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil || c.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	if in.Status != nil && *in.Status != c.Status {
		if c.Status == "converted" || *in.Status == "converted" {
			return nil, fmt.Errorf("use lead conversion endpoint to convert a lead")
		}
	}
	applyLeadUpdate(c, in)
	c.UpdatedAt = time.Now().UTC()
	c.UpdatedBy = actor.ActorID
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, fmt.Errorf("update lead: %w", err)
	}
	s.log.Info("lead updated", "id", c.ID, "actor", actor.ActorID)
	s.emit(ctx, actor.WorkspaceID, "lead.updated", map[string]any{"id": c.ID, "email": c.Email, "status": c.Status})
	return c, nil
}

func (s *Service) Archive(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "leads:write"); err != nil {
		return err
	}
	c, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if c == nil || c.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.repo.Archive(ctx, id, now); err != nil {
		return fmt.Errorf("archive lead: %w", err)
	}
	s.log.Info("lead archived", "id", id, "actor", actor.ActorID)
	s.emit(ctx, actor.WorkspaceID, "lead.archived", map[string]any{"id": id})
	return nil
}

// ConvertResult embeds the converted Lead inline for backwards compatibility
// while also exposing the linked/created contact_id and deal_id.
type ConvertResult struct {
	*model.Lead
	ContactID string `json:"contact_id,omitempty"`
	DealID    string `json:"deal_id,omitempty"`
}

func (s *Service) Convert(ctx context.Context, actor permissions.AuthContext, id string, in ConvertInput) (*ConvertResult, error) {
	if err := permissions.Authorize(actor, "leads:write"); err != nil {
		return nil, err
	}
	c, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil || c.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	if c.Status == "converted" {
		return nil, fmt.Errorf("lead already converted")
	}
	if in.ContactID == "" {
		if err := permissions.Authorize(actor, "contacts:write"); err != nil {
			return nil, err
		}
	}
	if in.CompanyID == "" && c.CompanyID == "" && strings.TrimSpace(c.CompanyName) != "" {
		if err := permissions.Authorize(actor, "companies:write"); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(in.DealName) != "" {
		if err := permissions.Authorize(actor, "deals:write"); err != nil {
			return nil, err
		}
	}
	c, contactID, dealID, err := s.repo.ConvertWithRelations(ctx, actor.WorkspaceID, actor.ActorID, id, repository.LeadConversion{ContactID: in.ContactID, CompanyID: in.CompanyID, DealName: in.DealName, PipelineID: in.PipelineID, StageID: in.StageID, Amount: in.Amount, Currency: in.Currency, ExpectedClose: in.ExpectedClose})
	if err != nil {
		return nil, err
	}
	s.log.Info("lead converted", "id", c.ID, "actor", actor.ActorID, "contact_id", contactID, "deal_id", dealID)
	s.emit(ctx, actor.WorkspaceID, "lead.converted", map[string]any{"id": c.ID, "email": c.Email, "company_id": c.CompanyID, "contact_id": contactID, "deal_id": dealID})
	return &ConvertResult{Lead: c, ContactID: contactID, DealID: dealID}, nil
}

func applyLeadUpdate(c *model.Lead, in UpdateInput) {
	if in.DisplayName != nil {
		c.DisplayName = *in.DisplayName
	}
	if in.FirstName != nil {
		c.FirstName = *in.FirstName
	}
	if in.LastName != nil {
		c.LastName = *in.LastName
	}
	if in.Email != nil {
		c.Email = *in.Email
	}
	if in.Phone != nil {
		c.Phone = *in.Phone
	}
	if in.CompanyName != nil {
		c.CompanyName = *in.CompanyName
	}
	if in.CompanyID != nil {
		c.CompanyID = *in.CompanyID
	}
	if in.JobTitle != nil {
		c.JobTitle = *in.JobTitle
	}
	if in.Status != nil {
		c.Status = *in.Status
	}
	if in.Source != nil {
		c.Source = *in.Source
	}
	if in.OwnerID != nil {
		c.OwnerID = *in.OwnerID
	}
	if in.Priority != nil {
		c.Priority = *in.Priority
	}
	if in.EstimatedValue != nil {
		c.EstimatedValue = in.EstimatedValue
	}
	if in.Currency != nil {
		c.Currency = *in.Currency
	}
	if in.LeadScore != nil {
		c.LeadScore = in.LeadScore
	}
	if in.ExpectedClose != nil {
		c.ExpectedClose = *in.ExpectedClose
	}
	if in.FollowUpDate != nil {
		c.FollowUpDate = *in.FollowUpDate
	}
	if in.Tags != nil {
		c.Tags = in.Tags
	}
	if in.CustomFields != nil {
		c.CustomFields = in.CustomFields
	}
	if in.Description != nil {
		c.Description = *in.Description
	}
	if in.Qualification != nil {
		c.Qualification = *in.Qualification
	}
}
