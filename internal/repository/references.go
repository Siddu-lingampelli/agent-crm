package repository

import (
	"context"
	"crm.local/internal/model"
	"database/sql"
	"errors"
	"fmt"
)

var ErrInvalidReference = errors.New("referenced record is unavailable in this workspace")

// SQLite foreign keys establish existence, but workspace ownership must also
// be checked before attaching a record to another entity.
type referenceQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func validateEntityReferences(ctx context.Context, db referenceQuerier, record any) error {
	if err := validateEntityInput(record); err != nil {
		return err
	}
	type refCheck struct{ table, id string }
	var workspace, pipeline, stage, relatedType, relatedID string
	var refs []refCheck
	addRef := func(table, id string) {
		if id != "" {
			refs = append(refs, refCheck{table: table, id: id})
		}
	}
	switch v := record.(type) {
	case *model.Contact:
		workspace = v.WorkspaceID
		addRef("companies", v.CompanyID)
		addRef("users", v.OwnerID)
	case *model.Company:
		workspace = v.WorkspaceID
		addRef("users", v.OwnerID)
	case *model.Lead:
		workspace = v.WorkspaceID
		addRef("companies", v.CompanyID)
		addRef("users", v.OwnerID)
	case *model.Deal:
		workspace = v.WorkspaceID
		addRef("companies", v.CompanyID)
		addRef("contacts", v.PrimaryContactID)
		addRef("leads", v.LeadID)
		addRef("pipelines", v.PipelineID)
		addRef("users", v.OwnerID)
		pipeline = v.PipelineID
		stage = v.StageID
	case *model.Task:
		workspace = v.WorkspaceID
		addRef("projects", v.ProjectID)
		addRef("users", v.AssigneeID)
		relatedType = v.RelatedType
		relatedID = v.RelatedID
	case *model.Project:
		workspace = v.WorkspaceID
		addRef("companies", v.CompanyID)
		addRef("users", v.OwnerID)
	case *model.CalendarEvent:
		workspace = v.WorkspaceID
		if v.OrganizerID != "" {
			var orgCount int
			err := db.QueryRowContext(ctx,
				`SELECT (SELECT COUNT(*) FROM users WHERE id = ? AND workspace_id = ?) + (SELECT COUNT(*) FROM agents WHERE id = ? AND workspace_id = ?)`,
				v.OrganizerID, workspace, v.OrganizerID, workspace).Scan(&orgCount)
			if err != nil {
				return fmt.Errorf("validate organizer reference: %w", err)
			}
			if orgCount < 1 {
				return ErrInvalidReference
			}
		}
		relatedType = v.RelatedType
		relatedID = v.RelatedID
	case *model.Email:
		workspace = v.WorkspaceID
		relatedType = v.RelatedType
		relatedID = v.RelatedID
	case *model.InboundMessage:
		workspace = v.WorkspaceID
		relatedType = v.RelatedType
		relatedID = v.RelatedID
	default:
		return nil
	}
	if relatedID != "" {
		table := map[string]string{"company": "companies", "companies": "companies", "contact": "contacts", "contacts": "contacts", "lead": "leads", "leads": "leads", "deal": "deals", "deals": "deals", "task": "tasks", "tasks": "tasks", "project": "projects", "projects": "projects"}[relatedType]
		if table == "" {
			return ErrInvalidReference
		}
		addRef(table, relatedID)
	}
	for _, ref := range refs {
		query := "SELECT COUNT(*) FROM " + ref.table + " WHERE id = ? AND workspace_id = ?"
		if ref.table != "users" {
			query += " AND archived_at IS NULL"
		}
		var count int
		if err := db.QueryRowContext(ctx, query, ref.id, workspace).Scan(&count); err != nil {
			return fmt.Errorf("validate reference: %w", err)
		}
		if count != 1 {
			return ErrInvalidReference
		}
	}
	if stage != "" {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pipeline_stages WHERE id = ? AND pipeline_id = ?", stage, pipeline).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return ErrInvalidReference
		}
	}
	return nil
}
