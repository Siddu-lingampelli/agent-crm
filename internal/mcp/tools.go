// Package mcp — all CRM tool registrations using typed handlers.
package mcp

import (
	"context"
	"strings"
	"time"

	"crm.local/internal/auth"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/service/admin"
	"crm.local/internal/service/calendar"
	"crm.local/internal/service/companies"
	"crm.local/internal/service/contacts"
	"crm.local/internal/service/deals"
	"crm.local/internal/service/email"
	"crm.local/internal/service/integrations"
	"crm.local/internal/service/leads"
	"crm.local/internal/service/mail"
	"crm.local/internal/service/projects"
	"crm.local/internal/service/search"
	"crm.local/internal/service/tasks"
	"crm.local/internal/service/webhooks"
	"crm.local/internal/service/workflows"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Company tools
func registerCompanyTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "companies.list", Description: "List companies with pagination and filters"}, t.listCompanies)
	mcp.AddTool(s, &mcp.Tool{Name: "companies.get", Description: "Get a company by ID"}, t.getCompany)
	mcp.AddTool(s, &mcp.Tool{Name: "companies.create", Description: "Create a new company"}, t.createCompany)
	mcp.AddTool(s, &mcp.Tool{Name: "companies.update", Description: "Update a company"}, t.updateCompany)
	mcp.AddTool(s, &mcp.Tool{Name: "companies.archive", Description: "Archive a company"}, t.archiveCompany)
}

// Contact tools
func registerContactTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "contacts.list", Description: "List contacts with pagination and filters"}, t.listContacts)
	mcp.AddTool(s, &mcp.Tool{Name: "contacts.get", Description: "Get a contact by ID"}, t.getContact)
	mcp.AddTool(s, &mcp.Tool{Name: "contacts.create", Description: "Create a new contact"}, t.createContact)
	mcp.AddTool(s, &mcp.Tool{Name: "contacts.update", Description: "Update a contact"}, t.updateContact)
	mcp.AddTool(s, &mcp.Tool{Name: "contacts.archive", Description: "Archive a contact"}, t.archiveContact)
}

// Lead tools
func registerLeadTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "leads.list", Description: "List leads with pagination and filters"}, t.listLeads)
	mcp.AddTool(s, &mcp.Tool{Name: "leads.get", Description: "Get a lead by ID"}, t.getLead)
	mcp.AddTool(s, &mcp.Tool{Name: "leads.create", Description: "Create a new lead"}, t.createLead)
	mcp.AddTool(s, &mcp.Tool{Name: "leads.update", Description: "Update a lead"}, t.updateLead)
	mcp.AddTool(s, &mcp.Tool{Name: "leads.archive", Description: "Archive a lead"}, t.archiveLead)
	mcp.AddTool(s, &mcp.Tool{Name: "leads.convert", Description: "Convert a lead to contact/company/deal"}, t.convertLead)
}

// Deal tools
func registerDealTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "deals.list", Description: "List deals with pagination and filters"}, t.listDeals)
	mcp.AddTool(s, &mcp.Tool{Name: "deals.get", Description: "Get a deal by ID"}, t.getDeal)
	mcp.AddTool(s, &mcp.Tool{Name: "deals.create", Description: "Create a new deal"}, t.createDeal)
	mcp.AddTool(s, &mcp.Tool{Name: "deals.update", Description: "Update a deal"}, t.updateDeal)
	mcp.AddTool(s, &mcp.Tool{Name: "deals.archive", Description: "Archive a deal"}, t.archiveDeal)
}

// Task tools
func registerTaskTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "tasks.list", Description: "List tasks with pagination and filters"}, t.listTasks)
	mcp.AddTool(s, &mcp.Tool{Name: "tasks.get", Description: "Get a task by ID"}, t.getTask)
	mcp.AddTool(s, &mcp.Tool{Name: "tasks.create", Description: "Create a new task"}, t.createTask)
	mcp.AddTool(s, &mcp.Tool{Name: "tasks.update", Description: "Update a task"}, t.updateTask)
	mcp.AddTool(s, &mcp.Tool{Name: "tasks.archive", Description: "Archive a task"}, t.archiveTask)
	mcp.AddTool(s, &mcp.Tool{Name: "tasks.complete", Description: "Complete a task"}, t.completeTask)
}

// Project tools
func registerProjectTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "projects.list", Description: "List projects with pagination and filters"}, t.listProjects)
	mcp.AddTool(s, &mcp.Tool{Name: "projects.get", Description: "Get a project by ID"}, t.getProject)
	mcp.AddTool(s, &mcp.Tool{Name: "projects.create", Description: "Create a new project"}, t.createProject)
	mcp.AddTool(s, &mcp.Tool{Name: "projects.update", Description: "Update a project"}, t.updateProject)
	mcp.AddTool(s, &mcp.Tool{Name: "projects.archive", Description: "Archive a project"}, t.archiveProject)
}

// Search tools
func registerSearchTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "search.global", Description: "Full-text search across companies, contacts, leads, deals, tasks, and projects"}, t.searchGlobal)
}

// Email tools
func registerEmailTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "emails.list", Description: "List emails with pagination and filters"}, t.listEmails)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.get", Description: "Get an email by ID"}, t.getEmail)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.create", Description: "Create a new email draft"}, t.createEmail)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.update", Description: "Update an email draft"}, t.updateEmail)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.delete", Description: "Delete an email draft"}, t.archiveEmail)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.approve", Description: "Approve an email draft for sending (human session only)"}, t.approveEmail)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.send", Description: "Send an email"}, t.sendEmail)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.retry", Description: "Retry failed emails"}, t.retryFailedEmails)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.templates.list", Description: "List email templates"}, t.listEmailTemplates)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.templates.get", Description: "Get an email template by ID"}, t.getEmailTemplate)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.templates.create", Description: "Create a new email template"}, t.createEmailTemplate)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.templates.update", Description: "Update an email template"}, t.updateEmailTemplate)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.templates.delete", Description: "Delete an email template"}, t.archiveEmailTemplate)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.templates.apply", Description: "Apply a template to create a draft"}, t.applyEmailTemplate)
}

// Mail tools (connections, inbox, tracking)
func registerMailTools(s *mcp.Server, t *CRMTools) {
	if t.mailSvc == nil {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "mail.connections.list", Description: "List connected inboxes (IMAP)"}, t.listMailConnections)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.connections.create", Description: "Connect an IMAP inbox (host, port, username, password are sealed at rest)"}, t.createMailConnection)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.connections.update", Description: "Update an inbox connection (enable/disable, new password)"}, t.updateMailConnection)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.connections.delete", Description: "Delete an inbox connection"}, t.deleteMailConnection)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.connections.test", Description: "Test IMAP login for a connection"}, t.testMailConnection)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.sync", Description: "Poll all enabled inboxes now and ingest new messages"}, t.syncMail)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.oauth.providers", Description: "List OAuth mail providers (google) and whether they are configured server-side"}, t.listOAuthProviders)
	mcp.AddTool(s, &mcp.Tool{Name: "mail.oauth.connect", Description: "Start a provider OAuth connect flow; returns the authorization URL the user must open to approve access (redirect comes back to /api/v1/mail/oauth/callback)"}, t.beginOAuthConnect)
	mcp.AddTool(s, &mcp.Tool{Name: "inbox.list", Description: "List inbound messages with pagination and filters"}, t.listInbound)
	mcp.AddTool(s, &mcp.Tool{Name: "inbox.get", Description: "Get one inbound message"}, t.getInbound)
	mcp.AddTool(s, &mcp.Tool{Name: "inbox.mark", Description: "Mark an inbound message read/unread/archived or link it to a contact/lead"}, t.markInbound)
	mcp.AddTool(s, &mcp.Tool{Name: "emails.tracking", Description: "Get engagement stats (opens, clicks, delivery, bounces) for a sent email"}, t.emailTracking)
}

// Calendar tools
func registerCalendarTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "calendar_events.list", Description: "List calendar events with pagination and filters"}, t.listCalendarEvents)
	mcp.AddTool(s, &mcp.Tool{Name: "calendar_events.get", Description: "Get a calendar event by ID"}, t.getCalendarEvent)
	mcp.AddTool(s, &mcp.Tool{Name: "calendar_events.create", Description: "Create a new calendar event"}, t.createCalendarEvent)
	mcp.AddTool(s, &mcp.Tool{Name: "calendar_events.update", Description: "Update a calendar event"}, t.updateCalendarEvent)
	mcp.AddTool(s, &mcp.Tool{Name: "calendar_events.delete", Description: "Archive (soft-delete) a calendar event"}, t.archiveCalendarEvent)
}

// Workflow tools
func registerWorkflowTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.list", Description: "List workflows with pagination and filters"}, t.listWorkflows)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.get", Description: "Get a workflow by ID"}, t.getWorkflow)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.create", Description: "Create a new workflow"}, t.createWorkflow)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.update", Description: "Update a workflow"}, t.updateWorkflow)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.delete", Description: "Archive (soft-delete) a workflow"}, t.archiveWorkflow)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.execute", Description: "Execute a workflow"}, t.executeWorkflow)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.executions.list", Description: "List workflow executions"}, t.listWorkflowExecutions)
	mcp.AddTool(s, &mcp.Tool{Name: "workflows.executions.get", Description: "Get a workflow execution by ID"}, t.getWorkflowExecution)
}

// Integration tools
func registerIntegrationTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "integrations.list", Description: "List integrations with pagination and filters"}, t.listIntegrations)
	mcp.AddTool(s, &mcp.Tool{Name: "integrations.get", Description: "Get an integration by ID"}, t.getIntegration)
	mcp.AddTool(s, &mcp.Tool{Name: "integrations.create", Description: "Create a new integration"}, t.createIntegration)
	mcp.AddTool(s, &mcp.Tool{Name: "integrations.update", Description: "Update an integration"}, t.updateIntegration)
	mcp.AddTool(s, &mcp.Tool{Name: "integrations.delete", Description: "Archive (soft-delete) an integration"}, t.archiveIntegration)
	mcp.AddTool(s, &mcp.Tool{Name: "integrations.sync", Description: "Sync an integration"}, t.syncIntegration)
}

// Webhook tools
func registerWebhookTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "webhooks.list", Description: "List webhooks with pagination and filters"}, t.listWebhooks)
	mcp.AddTool(s, &mcp.Tool{Name: "webhooks.get", Description: "Get a webhook by ID"}, t.getWebhook)
	mcp.AddTool(s, &mcp.Tool{Name: "webhooks.create", Description: "Create a new webhook"}, t.createWebhook)
	mcp.AddTool(s, &mcp.Tool{Name: "webhooks.update", Description: "Update a webhook"}, t.updateWebhook)
	mcp.AddTool(s, &mcp.Tool{Name: "webhooks.delete", Description: "Archive (soft-delete) a webhook"}, t.archiveWebhook)
	mcp.AddTool(s, &mcp.Tool{Name: "webhooks.test", Description: "Test a webhook"}, t.testWebhook)
}

// Admin tools
func registerAdminTools(s *mcp.Server, t *CRMTools) {
	mcp.AddTool(s, &mcp.Tool{Name: "admin.audit_logs.list", Description: "List audit logs with pagination and filters (operator human session only)"}, t.listAuditLogs)
	mcp.AddTool(s, &mcp.Tool{Name: "admin.settings.get", Description: "List workspace settings, optionally filtered by category (operator human session only)"}, t.getSettings)
	mcp.AddTool(s, &mcp.Tool{Name: "admin.settings.set", Description: "Set a setting value"}, t.setSettings)
	mcp.AddTool(s, &mcp.Tool{Name: "admin.schema.get", Description: "Get database schema information"}, t.getSchema)
	mcp.AddTool(s, &mcp.Tool{Name: "admin.stats.get", Description: "Get system statistics"}, t.getStats)
}

// Company implementations
func (t *CRMTools) listCompanies(ctx context.Context, req *mcp.CallToolRequest, args listCompaniesArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := companies.ListInput{
		Query:  args.Query,
		Status: args.Status,
		Limit:  args.Limit,
		Offset: args.Offset,
		Sort:   args.Sort,
		Order:  args.Order,
	}
	page, err := t.companySvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"companies": page.Items, "total": page.Total}}, map[string]any{"companies": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getCompany(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	company, err := t.companySvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"company": company}}, map[string]any{"company": company}, nil
}

func (t *CRMTools) createCompany(ctx context.Context, req *mcp.CallToolRequest, args companies.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	company, err := t.companySvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"company": company}}, map[string]any{"company": company}, nil
}

func (t *CRMTools) updateCompany(ctx context.Context, req *mcp.CallToolRequest, args companies.UpdateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	company, err := t.companySvc.Update(ctx, actor, args.ID, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"company": company}}, map[string]any{"company": company}, nil
}

func (t *CRMTools) archiveCompany(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.companySvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Company archived"}}}, map[string]any{}, nil
}

// Contact implementations
func (t *CRMTools) listContacts(ctx context.Context, req *mcp.CallToolRequest, args listContactsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := contacts.ListInput{
		Query:  args.Query,
		Status: args.Status,
		Limit:  args.Limit,
		Offset: args.Offset,
	}
	page, err := t.contactSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"contacts": page.Items, "total": page.Total}}, map[string]any{"contacts": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getContact(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	contact, err := t.contactSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"contact": contact}}, map[string]any{"contact": contact}, nil
}

func (t *CRMTools) createContact(ctx context.Context, req *mcp.CallToolRequest, args contacts.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	contact, err := t.contactSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"contact": contact}}, map[string]any{"contact": contact}, nil
}

func (t *CRMTools) updateContact(ctx context.Context, req *mcp.CallToolRequest, args contacts.UpdateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	contact, err := t.contactSvc.Update(ctx, actor, args.ID, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"contact": contact}}, map[string]any{"contact": contact}, nil
}

func (t *CRMTools) archiveContact(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.contactSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Contact archived"}}}, map[string]any{}, nil
}

// Lead implementations
func (t *CRMTools) listLeads(ctx context.Context, req *mcp.CallToolRequest, args listLeadsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := leads.ListInput{
		Query:  args.Query,
		Status: args.Status,
		Limit:  args.Limit,
		Offset: args.Offset,
	}
	page, err := t.leadSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"leads": page.Items, "total": page.Total}}, map[string]any{"leads": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getLead(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	lead, err := t.leadSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"lead": lead}}, map[string]any{"lead": lead}, nil
}

func (t *CRMTools) createLead(ctx context.Context, req *mcp.CallToolRequest, args leads.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	lead, err := t.leadSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"lead": lead}}, map[string]any{"lead": lead}, nil
}

func (t *CRMTools) updateLead(ctx context.Context, req *mcp.CallToolRequest, args leads.UpdateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	lead, err := t.leadSvc.Update(ctx, actor, args.ID, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"lead": lead}}, map[string]any{"lead": lead}, nil
}

func (t *CRMTools) archiveLead(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.leadSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Lead archived"}}}, map[string]any{}, nil
}

func (t *CRMTools) convertLead(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	leads.ConvertInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	lead, err := t.leadSvc.Convert(ctx, actor, args.ID, args.ConvertInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"lead": lead}}, map[string]any{"lead": lead}, nil
}

// Deal implementations
func (t *CRMTools) listDeals(ctx context.Context, req *mcp.CallToolRequest, args listDealsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := deals.ListInput{
		Query:          args.Query,
		CompanyID:      args.CompanyID,
		PipelineID:     args.PipelineID,
		StageID:        args.StageID,
		OwnerID:        args.OwnerID,
		Category:       args.Category,
		CloseFrom:      args.CloseFrom,
		CloseBefore:    args.CloseBefore,
		InactiveBefore: args.InactiveBefore,
		Limit:          args.Limit,
		Offset:         args.Offset,
		Sort:           args.Sort,
		Order:          args.Order,
	}
	page, err := t.dealSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"deals": page.Items, "total": page.Total}}, map[string]any{"deals": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getDeal(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	deal, err := t.dealSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"deal": deal}}, map[string]any{"deal": deal}, nil
}

func (t *CRMTools) createDeal(ctx context.Context, req *mcp.CallToolRequest, args deals.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	deal, err := t.dealSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"deal": deal}}, map[string]any{"deal": deal}, nil
}

func (t *CRMTools) updateDeal(ctx context.Context, req *mcp.CallToolRequest, args deals.UpdateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	deal, err := t.dealSvc.Update(ctx, actor, args.ID, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"deal": deal}}, map[string]any{"deal": deal}, nil
}

func (t *CRMTools) archiveDeal(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.dealSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Deal archived"}}}, map[string]any{}, nil
}

// Task implementations
func (t *CRMTools) listTasks(ctx context.Context, req *mcp.CallToolRequest, args listTasksArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := tasks.ListInput{
		Query:  args.Query,
		Status: args.Status,
		Limit:  args.Limit,
		Offset: args.Offset,
	}
	page, err := t.taskSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"tasks": page.Items, "total": page.Total}}, map[string]any{"tasks": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getTask(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	task, err := t.taskSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"task": task}}, map[string]any{"task": task}, nil
}

func (t *CRMTools) createTask(ctx context.Context, req *mcp.CallToolRequest, args tasks.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	task, err := t.taskSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"task": task}}, map[string]any{"task": task}, nil
}

func (t *CRMTools) updateTask(ctx context.Context, req *mcp.CallToolRequest, args tasks.UpdateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	task, err := t.taskSvc.Update(ctx, actor, args.ID, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"task": task}}, map[string]any{"task": task}, nil
}

func (t *CRMTools) archiveTask(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.taskSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Task archived"}}}, map[string]any{}, nil
}

func (t *CRMTools) completeTask(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.taskSvc.Complete(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Task completed"}}}, map[string]any{}, nil
}

// Project implementations
func (t *CRMTools) listProjects(ctx context.Context, req *mcp.CallToolRequest, args listProjectsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := projects.ListInput{
		Query:  args.Query,
		Status: args.Status,
		Limit:  args.Limit,
		Offset: args.Offset,
	}
	page, err := t.projectSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"projects": page.Items, "total": page.Total}}, map[string]any{"projects": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getProject(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	project, err := t.projectSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"project": project}}, map[string]any{"project": project}, nil
}

func (t *CRMTools) createProject(ctx context.Context, req *mcp.CallToolRequest, args projects.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	project, err := t.projectSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"project": project}}, map[string]any{"project": project}, nil
}

func (t *CRMTools) updateProject(ctx context.Context, req *mcp.CallToolRequest, args projects.UpdateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	project, err := t.projectSvc.Update(ctx, actor, args.ID, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"project": project}}, map[string]any{"project": project}, nil
}

func (t *CRMTools) archiveProject(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.projectSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Project archived"}}}, map[string]any{}, nil
}

// Search implementation
func (t *CRMTools) searchGlobal(ctx context.Context, req *mcp.CallToolRequest, args searchArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	opts := search.SearchOptions{
		Query:     args.Query,
		Entities:  args.Entities,
		Limit:     args.Limit,
		Workspace: actor.WorkspaceID,
		Actor:     actor,
	}
	resp, err := t.searchSvc.Search(ctx, opts)
	if err != nil {
		return handleError(err), nil, nil
	}
	out := map[string]any{"results": resp.Results, "total": resp.Total}
	return &mcp.CallToolResult{StructuredContent: out}, out, nil
}

// Argument structs for typed handlers
type listCompaniesArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Sort   string `json:"sort,omitempty"`
	Order  string `json:"order,omitempty"`
}

type listContactsArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type listLeadsArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type listDealsArgs struct {
	Query          string `json:"query,omitempty"`
	CompanyID      string `json:"company_id,omitempty"`
	PipelineID     string `json:"pipeline_id,omitempty"`
	StageID        string `json:"stage_id,omitempty"`
	OwnerID        string `json:"owner_id,omitempty"`
	Category       string `json:"category,omitempty"`
	CloseFrom      string `json:"close_from,omitempty"`
	CloseBefore    string `json:"close_before,omitempty"`
	InactiveBefore string `json:"inactive_before,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
	Sort           string `json:"sort,omitempty"`
	Order          string `json:"order,omitempty"`
}

type listTasksArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type listProjectsArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type getEntityArgs struct {
	ID string `json:"id"`
}

type searchArgs struct {
	Query    string   `json:"query"`
	Entities []string `json:"entities,omitempty"`
	Limit    int      `json:"limit,omitempty"`
}

// Helpers
func mcpAuthContext(ctx context.Context) permissions.AuthContext { return auth.FromContext(ctx) }

func handleError(err error) *mcp.CallToolResult {
	if err == nil {
		return &mcp.CallToolResult{}
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	for _, leak := range []string{"sql:", "sqlite", "no such table", "no such column", "constraint failed", "dial tcp", "connection refused", "context deadline", "eof", "i/o timeout"} {
		if strings.Contains(low, leak) {
			msg = "internal operation failed"
			break
		}
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// Email implementations
func (t *CRMTools) listEmails(ctx context.Context, req *mcp.CallToolRequest, args listEmailsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := email.ListInput{
		Status:      args.Status,
		RelatedType: args.RelatedType,
		Limit:       args.Limit,
		Offset:      args.Offset,
	}
	page, err := t.emailSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"emails": page.Items, "total": page.Total}}, map[string]any{"emails": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getEmail(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	email, err := t.emailSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"email": email}}, map[string]any{"email": email}, nil
}

func (t *CRMTools) createEmail(ctx context.Context, req *mcp.CallToolRequest, args email.CreateDraftInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	email, err := t.emailSvc.CreateDraft(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"email": email}}, map[string]any{"email": email}, nil
}

func (t *CRMTools) updateEmail(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	email.UpdateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	email, err := t.emailSvc.Update(ctx, actor, args.ID, args.UpdateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"email": email}}, map[string]any{"email": email}, nil
}

func (t *CRMTools) archiveEmail(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.emailSvc.Delete(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Email deleted"}}}, map[string]any{}, nil
}

func (t *CRMTools) approveEmail(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	email, err := t.emailSvc.Approve(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"email": email}}, map[string]any{"email": email}, nil
}

func (t *CRMTools) sendEmail(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	email, err := t.emailSvc.Send(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"email": email}}, map[string]any{"email": email}, nil
}

func (t *CRMTools) retryFailedEmails(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	result, err := t.emailSvc.RetryFailed(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"result": result, "retried": result}}, map[string]any{"result": result, "retried": result}, nil
}

// Email template implementations
func (t *CRMTools) listEmailTemplates(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	templates, err := t.emailSvc.ListTemplates(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"templates": templates}}, map[string]any{"templates": templates}, nil
}

func (t *CRMTools) getEmailTemplate(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	template, err := t.emailSvc.GetTemplate(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"template": template}}, map[string]any{"template": template}, nil
}

func (t *CRMTools) createEmailTemplate(ctx context.Context, req *mcp.CallToolRequest, args email.CreateTemplateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	template, err := t.emailSvc.CreateTemplate(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"template": template}}, map[string]any{"template": template}, nil
}

func (t *CRMTools) updateEmailTemplate(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	email.UpdateTemplateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	template, err := t.emailSvc.UpdateTemplate(ctx, actor, args.ID, args.UpdateTemplateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"template": template}}, map[string]any{"template": template}, nil
}

func (t *CRMTools) archiveEmailTemplate(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.emailSvc.ArchiveTemplate(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Email template deleted"}}}, map[string]any{}, nil
}

func (t *CRMTools) applyEmailTemplate(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	email.ApplyTemplateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	email, err := t.emailSvc.ApplyTemplate(ctx, actor, args.ID, args.ApplyTemplateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"email": email}}, map[string]any{"email": email}, nil
}

// Calendar implementations
func (t *CRMTools) listCalendarEvents(ctx context.Context, req *mcp.CallToolRequest, args listCalendarEventsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := calendar.ListInput{
		Query:     args.Query,
		StartFrom: args.StartFrom,
		StartTo:   args.StartTo,
		Limit:     args.Limit,
		Offset:    args.Offset,
	}
	page, err := t.calendarSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"events": page.Items, "total": page.Total}}, map[string]any{"events": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getCalendarEvent(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	event, err := t.calendarSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"event": event}}, map[string]any{"event": event}, nil
}

func (t *CRMTools) createCalendarEvent(ctx context.Context, req *mcp.CallToolRequest, args calendar.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	event, err := t.calendarSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"event": event}}, map[string]any{"event": event}, nil
}

func (t *CRMTools) updateCalendarEvent(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	calendar.UpdateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	event, err := t.calendarSvc.Update(ctx, actor, args.ID, args.UpdateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"event": event}}, map[string]any{"event": event}, nil
}

func (t *CRMTools) archiveCalendarEvent(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.calendarSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Calendar event archived"}}}, map[string]any{}, nil
}

// Workflow implementations
func (t *CRMTools) listWorkflows(ctx context.Context, req *mcp.CallToolRequest, args listWorkflowsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := workflows.ListInput{
		Query:  args.Query,
		Status: args.Status,
		Limit:  args.Limit,
		Offset: args.Offset,
	}
	page, err := t.workflowSvc.List(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"workflows": page.Items, "total": page.Total}}, map[string]any{"workflows": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getWorkflow(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	workflow, err := t.workflowSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"workflow": workflow}}, map[string]any{"workflow": workflow}, nil
}

func (t *CRMTools) createWorkflow(ctx context.Context, req *mcp.CallToolRequest, args workflows.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	workflow, err := t.workflowSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"workflow": workflow}}, map[string]any{"workflow": workflow}, nil
}

func (t *CRMTools) updateWorkflow(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	workflows.UpdateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	workflow, err := t.workflowSvc.Update(ctx, actor, args.ID, args.UpdateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"workflow": workflow}}, map[string]any{"workflow": workflow}, nil
}

func (t *CRMTools) archiveWorkflow(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.workflowSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Workflow archived"}}}, map[string]any{}, nil
}

func (t *CRMTools) executeWorkflow(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	TriggerData map[string]any `json:"trigger_data,omitempty"`
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	execution, err := t.workflowSvc.Execute(ctx, actor, args.ID, args.TriggerData)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"execution": execution}}, map[string]any{"execution": execution}, nil
}

func (t *CRMTools) listWorkflowExecutions(ctx context.Context, req *mcp.CallToolRequest, args listWorkflowExecutionsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	executions, err := t.workflowSvc.ListExecutions(ctx, actor, args.WorkflowID, args.Status, args.Limit, args.Offset)
	if err != nil {
		return handleError(err), nil, nil
	}
	total, err := t.workflowSvc.CountExecutions(ctx, actor, args.WorkflowID, args.Status)
	if err != nil {
		total = len(executions)
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"executions": executions, "total": total}}, map[string]any{"executions": executions, "total": total}, nil
}

func (t *CRMTools) getWorkflowExecution(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	execution, err := t.workflowSvc.GetExecution(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"execution": execution}}, map[string]any{"execution": execution}, nil
}

// Integration implementations
func (t *CRMTools) listIntegrations(ctx context.Context, req *mcp.CallToolRequest, args listIntegrationsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := integrations.ListInput{
		WorkspaceID: actor.WorkspaceID,
		Query:       args.Query,
		Provider:    args.Provider,
		Status:      args.Status,
		Limit:       args.Limit,
		Offset:      args.Offset,
		Sort:        args.Sort,
		Order:       args.Order,
	}
	page, err := t.integrationSvc.ListPage(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"integrations": page.Items, "total": page.Total}}, map[string]any{"integrations": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getIntegration(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	integration, err := t.integrationSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"integration": integration}}, map[string]any{"integration": integration}, nil
}

func (t *CRMTools) createIntegration(ctx context.Context, req *mcp.CallToolRequest, args integrations.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	integration, err := t.integrationSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"integration": integration}}, map[string]any{"integration": integration}, nil
}

func (t *CRMTools) updateIntegration(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	integrations.UpdateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	integration, err := t.integrationSvc.Update(ctx, actor, args.ID, args.UpdateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"integration": integration}}, map[string]any{"integration": integration}, nil
}

func (t *CRMTools) archiveIntegration(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.integrationSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Integration archived"}}}, map[string]any{}, nil
}

func (t *CRMTools) syncIntegration(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.integrationSvc.Sync(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Integration synced"}}}, map[string]any{}, nil
}

// Webhook implementations
func (t *CRMTools) listWebhooks(ctx context.Context, req *mcp.CallToolRequest, args listWebhooksArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	in := webhooks.ListInput{
		WorkspaceID: actor.WorkspaceID,
		Query:       args.Query,
		Status:      args.Status,
		Limit:       args.Limit,
		Offset:      args.Offset,
		Sort:        args.Sort,
		Order:       args.Order,
	}
	page, err := t.webhookSvc.ListPage(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"webhooks": page.Items, "total": page.Total}}, map[string]any{"webhooks": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getWebhook(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	webhook, err := t.webhookSvc.Get(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"webhook": webhook}}, map[string]any{"webhook": webhook}, nil
}

func (t *CRMTools) createWebhook(ctx context.Context, req *mcp.CallToolRequest, args webhooks.CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	webhook, err := t.webhookSvc.Create(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"webhook": webhook}}, map[string]any{"webhook": webhook}, nil
}

func (t *CRMTools) updateWebhook(ctx context.Context, req *mcp.CallToolRequest, args struct {
	getEntityArgs
	webhooks.UpdateInput
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	webhook, err := t.webhookSvc.Update(ctx, actor, args.ID, args.UpdateInput)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"webhook": webhook}}, map[string]any{"webhook": webhook}, nil
}

func (t *CRMTools) archiveWebhook(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.webhookSvc.Archive(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Webhook archived"}}}, map[string]any{}, nil
}

func (t *CRMTools) testWebhook(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.webhookSvc.Test(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Webhook tested"}}}, map[string]any{}, nil
}

// Admin implementations
func (t *CRMTools) listAuditLogs(ctx context.Context, req *mcp.CallToolRequest, args listAuditLogsArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.requireOperator(ctx, actor, "admin:read"); err != nil {
		return handleError(err), nil, nil
	}
	in := admin.ListAuditLogsInput{
		WorkspaceID:  actor.WorkspaceID,
		ActorType:    args.ActorType,
		ActorID:      args.ActorID,
		Query:        args.Query,
		ResourceType: args.ResourceType,
		ResourceID:   args.ResourceID,
		Limit:        args.Limit,
		Offset:       args.Offset,
		Sort:         args.Sort,
		Order:        args.Order,
	}
	page, err := t.adminSvc.ListAuditLogs(ctx, actor, in)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"logs": page.Items, "total": page.Total}}, map[string]any{"logs": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getSettings(ctx context.Context, req *mcp.CallToolRequest, args struct {
	Category string `json:"category,omitempty"`
}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.requireOperator(ctx, actor, "admin:read"); err != nil {
		return handleError(err), nil, nil
	}
	settings, err := t.adminSvc.ListSettings(ctx, actor, args.Category)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"settings": settings}}, map[string]any{"settings": settings}, nil
}

func (t *CRMTools) setSettings(ctx context.Context, req *mcp.CallToolRequest, args admin.SetSettingInput) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.requireOperator(ctx, actor, "admin:write"); err != nil {
		return handleError(err), nil, nil
	}
	_, err := t.adminSvc.SetSetting(ctx, actor, args)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Settings updated"}}}, map[string]any{}, nil
}

func (t *CRMTools) getSchema(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.requireOperator(ctx, actor, "admin:read"); err != nil {
		return handleError(err), nil, nil
	}
	schema, err := t.adminSvc.GetSchemaTables(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"schema": schema}}, map[string]any{"schema": schema}, nil
}

func (t *CRMTools) getStats(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.requireOperator(ctx, actor, "admin:read"); err != nil {
		return handleError(err), nil, nil
	}
	workflowStats, err := t.adminSvc.GetWorkflowStats(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	integrationStats, err := t.adminSvc.GetIntegrationStats(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	agentStats, err := t.adminSvc.GetAgentStats(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"workflows": workflowStats, "integrations": integrationStats, "agents": agentStats}}, map[string]any{"workflows": workflowStats, "integrations": integrationStats, "agents": agentStats}, nil
}

// Mail implementations
func (t *CRMTools) listMailConnections(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	items, err := t.mailSvc.ListConnections(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"connections": items}}, map[string]any{"connections": items}, nil
}

type mailConnectionCreateArgs struct {
	Name             string `json:"name"`
	EmailAddress     string `json:"email_address"`
	IMAPHost         string `json:"imap_host"`
	IMAPPort         int    `json:"imap_port,omitempty"`
	UseTLS           bool   `json:"use_tls,omitempty"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password"`
	Mailbox          string `json:"mailbox,omitempty"`
	PollIntervalSecs *int   `json:"poll_interval_seconds,omitempty"`
}

type mailConnectionUpdateArgs struct {
	ID               string `json:"id"`
	Name             string `json:"name,omitempty"`
	EmailAddress     string `json:"email_address,omitempty"`
	IMAPHost         string `json:"imap_host,omitempty"`
	IMAPPort         int    `json:"imap_port,omitempty"`
	UseTLS           *bool  `json:"use_tls,omitempty"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password,omitempty"`
	Mailbox          string `json:"mailbox,omitempty"`
	Enabled          *bool  `json:"enabled,omitempty"`
	PollIntervalSecs *int   `json:"poll_interval_seconds,omitempty"`
}

func (t *CRMTools) createMailConnection(ctx context.Context, req *mcp.CallToolRequest, args mailConnectionCreateArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	c, err := t.mailSvc.CreateConnection(ctx, actor, mail.CreateConnectionInput{
		Name: args.Name, EmailAddress: args.EmailAddress, IMAPHost: args.IMAPHost,
		IMAPPort: args.IMAPPort, UseTLS: args.UseTLS, Username: args.Username,
		Password: args.Password, Mailbox: args.Mailbox, PollIntervalSecs: derefInt(args.PollIntervalSecs),
	})
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"connection": c}}, map[string]any{"connection": c}, nil
}

func (t *CRMTools) updateMailConnection(ctx context.Context, req *mcp.CallToolRequest, args mailConnectionUpdateArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	c, err := t.mailSvc.UpdateConnection(ctx, actor, args.ID, mail.UpdateConnectionInput{
		Name: args.Name, EmailAddress: args.EmailAddress, IMAPHost: args.IMAPHost,
		IMAPPort: args.IMAPPort, UseTLS: args.UseTLS, Username: args.Username,
		Password: args.Password, Mailbox: args.Mailbox, Enabled: args.Enabled, PollIntervalSecs: args.PollIntervalSecs,
	})
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"connection": c}}, map[string]any{"connection": c}, nil
}

func (t *CRMTools) deleteMailConnection(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.mailSvc.DeleteConnection(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"deleted": args.ID}}, map[string]any{"deleted": args.ID}, nil
}

func (t *CRMTools) testMailConnection(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := t.mailSvc.TestConnection(ctx, actor, args.ID); err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"ok": true}}, map[string]any{"ok": true}, nil
}

func (t *CRMTools) syncMail(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	// Triggers an async IMAP poll for the caller's workspace only (guarded by
	// single-flight per workspace so callers cannot pile up concurrent polls).
	if err := permissions.Authorize(mcpAuthContext(ctx), "emails:send"); err != nil {
		return nil, nil, err
	}
	// Guard against unbounded goroutine spawn: a bare `go PollAll(...)` per call
	// let an authenticated client pile up concurrent polls of every enabled
	// connection. If one is already running, report that instead of starting
	// a second.
	wsID := mcpAuthContext(ctx).WorkspaceID
	if !t.startPoll(wsID) {
		return &mcp.CallToolResult{StructuredContent: map[string]any{"ok": true, "started": false}}, map[string]any{"ok": true, "started": false}, nil
	}
	pollCtx := t.bgCtx
	if pollCtx == nil {
		pollCtx = context.Background()
	}
	t.pollWG.Add(1)
	go func() {
		defer t.pollWG.Done()
		defer t.finishPoll(wsID)
		// Poll only the actor's workspace, matching the REST path: a manual sync
		// must not reach other tenants' mailboxes or their stored credentials.
		t.mailSvc.PollWorkspace(pollCtx, wsID)
	}()
	return &mcp.CallToolResult{StructuredContent: map[string]any{"ok": true, "started": true}}, map[string]any{"ok": true, "started": true}, nil
}

func (t *CRMTools) listOAuthProviders(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	providers, err := t.mailSvc.ListProvidersForWorkspace(ctx, actor)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"providers": providers}}, map[string]any{"providers": providers}, nil
}

type oauthConnectArgs struct {
	Provider string `json:"provider"` // google
}

func (t *CRMTools) beginOAuthConnect(ctx context.Context, req *mcp.CallToolRequest, args oauthConnectArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	u, err := t.mailSvc.BeginConnectHandoff(ctx, actor, args.Provider)
	if err != nil {
		return handleError(err), nil, nil
	}
	out := map[string]any{"authorization_url": u, "provider": args.Provider, "note": "Open authorization_url in an authenticated TORQ CRM browser session to complete OAuth connection."}
	return &mcp.CallToolResult{StructuredContent: out}, out, nil
}

type listInboundArgs struct {
	ConnectionID string `json:"connection_id,omitempty"`
	Query        string `json:"query,omitempty"`
	IsRead       *bool  `json:"is_read,omitempty"`
	IsArchived   *bool  `json:"is_archived,omitempty"`
	RelatedType  string `json:"related_type,omitempty"`
	RelatedID    string `json:"related_id,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Offset       int    `json:"offset,omitempty"`
}

func (t *CRMTools) listInbound(ctx context.Context, req *mcp.CallToolRequest, args listInboundArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	page, err := t.mailSvc.ListInbound(ctx, actor, repository.InboundListOptions{
		ConnectionID: args.ConnectionID, Query: args.Query, IsRead: args.IsRead,
		IsArchived: args.IsArchived, RelatedType: args.RelatedType, RelatedID: args.RelatedID,
		Limit: args.Limit, Offset: args.Offset,
	})
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"messages": page.Items, "total": page.Total}}, map[string]any{"messages": page.Items, "total": page.Total}, nil
}

func (t *CRMTools) getInbound(ctx context.Context, req *mcp.CallToolRequest, args getEntityArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	m, err := t.mailSvc.GetInbound(ctx, actor, args.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"message": m}}, map[string]any{"message": m}, nil
}

type markInboundArgs struct {
	ID          string `json:"id"`
	IsRead      *bool  `json:"is_read,omitempty"`
	IsArchived  *bool  `json:"is_archived,omitempty"`
	RelatedType string `json:"related_type,omitempty"`
	RelatedID   string `json:"related_id,omitempty"`
}

func (t *CRMTools) markInbound(ctx context.Context, req *mcp.CallToolRequest, args markInboundArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	var relType, relID *string
	if args.RelatedType != "" {
		v := args.RelatedType
		relType = &v
	}
	if args.RelatedID != "" {
		v := args.RelatedID
		relID = &v
	}
	m, err := t.mailSvc.UpdateInboundFlags(ctx, actor, args.ID, mail.UpdateInboundFlagsInput{
		IsRead: args.IsRead, IsArchived: args.IsArchived, RelatedType: relType, RelatedID: relID,
	})
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"message": m}}, map[string]any{"message": m}, nil
}

type emailTrackingArgs struct {
	EmailID string `json:"email_id"`
}

func (t *CRMTools) emailTracking(ctx context.Context, req *mcp.CallToolRequest, args emailTrackingArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	tr, events, err := t.mailSvc.GetTracking(ctx, actor, args.EmailID)
	if err != nil {
		return handleError(err), nil, nil
	}
	return &mcp.CallToolResult{StructuredContent: map[string]any{"tracking": tr, "events": events}}, map[string]any{"tracking": tr, "events": events}, nil
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// Argument structs for typed handlers (new ones for Level 7)
type listEmailsArgs struct {
	Status      string `json:"status,omitempty"`
	RelatedType string `json:"related_type,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	Offset      int    `json:"offset,omitempty"`
}

type listCalendarEventsArgs struct {
	Query     string `json:"query,omitempty"`
	StartFrom string `json:"start_from,omitempty"`
	StartTo   string `json:"start_to,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset,omitempty"`
}

type listWorkflowsArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type listWorkflowExecutionsArgs struct {
	WorkflowID string `json:"workflow_id,omitempty"`
	Status     string `json:"status,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
}

type listIntegrationsArgs struct {
	Query    string `json:"query,omitempty"`
	Provider string `json:"provider,omitempty"`
	Status   string `json:"status,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Offset   int    `json:"offset,omitempty"`
	Sort     string `json:"sort,omitempty"`
	Order    string `json:"order,omitempty"`
}

type listWebhooksArgs struct {
	Query  string `json:"query,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Sort   string `json:"sort,omitempty"`
	Order  string `json:"order,omitempty"`
}

type listAuditLogsArgs struct {
	Query        string `json:"query,omitempty"`
	ActorType    string `json:"actor_type,omitempty"`
	ActorID      string `json:"actor_id,omitempty"`
	ResourceType string `json:"resource_type,omitempty"`
	ResourceID   string `json:"resource_id,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Offset       int    `json:"offset,omitempty"`
	Sort         string `json:"sort,omitempty"`
	Order        string `json:"order,omitempty"`
}

// ---------- pipelines and stages ----------

// pipelineStageArg describes one stage when creating a pipeline.
type pipelineStageArg struct {
	Name        string `json:"name"`
	Probability int    `json:"probability,omitempty"`
	Category    string `json:"category,omitempty"`
}

type createPipelineArgs struct {
	Name   string             `json:"name"`
	Stages []pipelineStageArg `json:"stages,omitempty"`
}

type listStagesArgs struct {
	PipelineID string `json:"pipeline_id"`
}

func registerPipelineTools(s *mcp.Server, t *CRMTools) {
	if t.pipelineRepo == nil {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "pipelines.list", Description: "List sales pipelines in this workspace"}, t.listPipelines)
	mcp.AddTool(s, &mcp.Tool{Name: "pipelines.create", Description: "Create a sales pipeline with optional stages. Omit stages to get a default Qualification/Proposal/Negotiation/Won/Lost set."}, t.createPipeline)
	mcp.AddTool(s, &mcp.Tool{Name: "pipelines.stages", Description: "List the stages of a pipeline, to get the stage_id a deal needs"}, t.listPipelineStages)
}

func (t *CRMTools) listPipelines(ctx context.Context, req *mcp.CallToolRequest, args struct{}) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := permissions.Authorize(actor, "deals:read"); err != nil {
		return handleError(err), nil, nil
	}
	pipelines, err := t.pipelineRepo.List(ctx, actor.WorkspaceID)
	if err != nil {
		return handleError(err), nil, nil
	}
	items := make([]map[string]any, 0, len(pipelines))
	for _, p := range pipelines {
		_, stages, gerr := t.pipelineRepo.Get(ctx, p.ID)
		if gerr != nil {
			return handleError(gerr), nil, nil
		}
		items = append(items, map[string]any{"pipeline": p, "stages": stages})
	}
	out := map[string]any{"pipelines": items, "total": len(items)}
	return &mcp.CallToolResult{StructuredContent: out}, out, nil
}

func (t *CRMTools) createPipeline(ctx context.Context, req *mcp.CallToolRequest, args createPipelineArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := permissions.Authorize(actor, "deals:write"); err != nil {
		return handleError(err), nil, nil
	}
	if strings.TrimSpace(args.Name) == "" {
		err := errString("pipeline name required")
		return handleError(err), nil, nil
	}
	stages := args.Stages
	if len(stages) == 0 {
		stages = defaultStageArgs()
	}
	now := time.Now().UTC()
	p := &model.Pipeline{
		WorkspaceID: actor.WorkspaceID,
		Name:        strings.TrimSpace(args.Name),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	created := make([]model.PipelineStage, 0, len(stages))
	for i, st := range stages {
		if strings.TrimSpace(st.Name) == "" {
			err := errString("stage name required")
			return handleError(err), nil, nil
		}
		if st.Probability < 0 || st.Probability > 100 {
			err := errString("stage probability must be between 0 and 100")
			return handleError(err), nil, nil
		}
		cat := strings.ToLower(strings.TrimSpace(st.Category))
		if cat == "" {
			cat = "open"
		}
		if cat != "open" && cat != "won" && cat != "lost" {
			err := errString("stage category must be open, won, or lost")
			return handleError(err), nil, nil
		}
		created = append(created, model.PipelineStage{
			Name:        strings.TrimSpace(st.Name),
			Position:    i + 1,
			Probability: st.Probability,
			Category:    cat,
			CreatedAt:   now,
		})
	}
	if err := t.pipelineRepo.Create(ctx, p, created); err != nil {
		return handleError(err), nil, nil
	}
	saved, stageList, err := t.pipelineRepo.Get(ctx, p.ID)
	if err != nil {
		return handleError(err), nil, nil
	}
	out := map[string]any{"pipeline": saved, "stages": stageList}
	return &mcp.CallToolResult{StructuredContent: out}, out, nil
}

func (t *CRMTools) listPipelineStages(ctx context.Context, req *mcp.CallToolRequest, args listStagesArgs) (*mcp.CallToolResult, map[string]any, error) {
	actor := mcpAuthContext(ctx)
	if err := permissions.Authorize(actor, "deals:read"); err != nil {
		return handleError(err), nil, nil
	}
	if strings.TrimSpace(args.PipelineID) == "" {
		err := errString("pipeline_id required")
		return handleError(err), nil, nil
	}
	p, stages, err := t.pipelineRepo.Get(ctx, args.PipelineID)
	if err != nil {
		return handleError(err), nil, nil
	}
	// Scope check: a pipeline id from another workspace must not leak.
	if p == nil || p.WorkspaceID != actor.WorkspaceID {
		err := errString("not found")
		return handleError(err), nil, nil
	}
	out := map[string]any{"pipeline": p, "stages": stages}
	return &mcp.CallToolResult{StructuredContent: out}, out, nil
}

func defaultStageArgs() []pipelineStageArg {
	return []pipelineStageArg{
		{Name: "Qualification", Probability: 20, Category: "open"},
		{Name: "Proposal", Probability: 50, Category: "open"},
		{Name: "Negotiation", Probability: 75, Category: "open"},
		{Name: "Won", Probability: 100, Category: "won"},
		{Name: "Lost", Probability: 0, Category: "lost"},
	}
}

// errString is a tiny helper so tool bodies can build an error inline.
type stringError string

func (e stringError) Error() string { return string(e) }

func errString(msg string) error { return stringError(msg) }
