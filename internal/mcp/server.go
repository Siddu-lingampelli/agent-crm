// Package mcp implements the Model Context Protocol (MCP) server for CRM.
package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"crm.local/internal/auth"
	"crm.local/internal/logging"
	"crm.local/internal/metrics"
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
	"crm.local/internal/uuid"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// CRMTools wraps all CRM services for MCP.
type CRMTools struct {
	companySvc     *companies.Service
	contactSvc     *contacts.Service
	leadSvc        *leads.Service
	dealSvc        *deals.Service
	taskSvc        *tasks.Service
	projectSvc     *projects.Service
	searchSvc      *search.Service
	emailSvc       *email.Service
	calendarSvc    *calendar.Service
	workflowSvc    *workflows.Service
	integrationSvc *integrations.Service
	webhookSvc     *webhooks.Service
	mailSvc        *mail.Service
	adminSvc       *admin.Service
	pipelineRepo   *repository.PipelineRepository
	adminEmails    map[string]bool
	adminRepo      *repository.AdminRepository
	log            *slog.Logger

	// bgCtx bounds background mail.sync goroutines so Shutdown stops them cleanly.
	bgCtx    context.Context
	bgCancel context.CancelFunc
	pollWG   sync.WaitGroup

	// pollMu guards polling so concurrent mail.sync calls in one workspace cannot
	// pile up unbounded poll goroutines or block other workspaces.
	pollMu  sync.Mutex
	polling map[string]bool
}

// NewCRMTools creates the CRM tools bundle.
func NewCRMTools(
	companySvc *companies.Service,
	contactSvc *contacts.Service,
	leadSvc *leads.Service,
	dealSvc *deals.Service,
	taskSvc *tasks.Service,
	projectSvc *projects.Service,
	searchSvc *search.Service,
	emailSvc *email.Service,
	calendarSvc *calendar.Service,
	workflowSvc *workflows.Service,
	integrationSvc *integrations.Service,
	webhookSvc *webhooks.Service,
	mailSvc *mail.Service,
	adminSvc *admin.Service,
	pipelineRepo *repository.PipelineRepository,
	log *slog.Logger,
) *CRMTools {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &CRMTools{
		companySvc:     companySvc,
		contactSvc:     contactSvc,
		leadSvc:        leadSvc,
		dealSvc:        dealSvc,
		taskSvc:        taskSvc,
		projectSvc:     projectSvc,
		searchSvc:      searchSvc,
		emailSvc:       emailSvc,
		calendarSvc:    calendarSvc,
		workflowSvc:    workflowSvc,
		integrationSvc: integrationSvc,
		webhookSvc:     webhookSvc,
		mailSvc:        mailSvc,
		adminSvc:       adminSvc,
		pipelineRepo:   pipelineRepo,
		log:            log,
		bgCtx:          bgCtx,
		bgCancel:       bgCancel,
	}
}

// SetAdminEmails restricts MCP admin.* tools to the operator allowlist and
// wires the repository used for user email lookup and multi-user fail-closed checks.
func (t *CRMTools) SetAdminEmails(emails []string, adminRepo *repository.AdminRepository) {
	t.adminRepo = adminRepo
	t.adminEmails = map[string]bool{}
	for _, e := range emails {
		if v := strings.ToLower(strings.TrimSpace(e)); v != "" {
			t.adminEmails[v] = true
		}
	}
}

// requireOperator enforces scope checks plus the operator email allowlist,
// failing closed on multi-user databases when no allowlist is configured.
func (t *CRMTools) requireOperator(ctx context.Context, actor permissions.AuthContext, scope string) error {
	if err := permissions.Authorize(actor, scope); err != nil {
		return err
	}
	if actor.ActorType != "user" {
		return permissions.ErrScopeDenied
	}
	if len(t.adminEmails) > 0 {
		if t.adminRepo == nil {
			return permissions.ErrScopeDenied
		}
		email, err := t.adminRepo.UserEmail(ctx, actor.ActorID, actor.WorkspaceID)
		if err != nil || !t.adminEmails[strings.ToLower(strings.TrimSpace(email))] {
			return permissions.ErrScopeDenied
		}
		return nil
	}
	if t.adminRepo != nil {
		count, err := t.adminRepo.UserCount(ctx)
		if err != nil || count > 1 {
			return permissions.ErrScopeDenied
		}
	}
	return nil
}

// Shutdown cancels background mail.sync polls and waits for them to exit.
func (t *CRMTools) Shutdown() {
	if t == nil {
		return
	}
	if t.bgCancel != nil {
		t.bgCancel()
	}
	t.pollWG.Wait()
}

// Server wraps the MCP server.
type Server struct {
	handler http.Handler
	tools   *CRMTools
}

// startPoll claims the single in-flight mail-poll slot for a workspace,
// reporting false when a poll for that workspace is already running.
func (t *CRMTools) startPoll(workspaceID string) bool {
	t.pollMu.Lock()
	defer t.pollMu.Unlock()
	if t.polling == nil {
		t.polling = make(map[string]bool)
	}
	if t.polling[workspaceID] {
		return false
	}
	t.polling[workspaceID] = true
	return true
}

// finishPoll releases the poll slot for a workspace.
func (t *CRMTools) finishPoll(workspaceID string) {
	t.pollMu.Lock()
	defer t.pollMu.Unlock()
	delete(t.polling, workspaceID)
}

// Instrumentation bundles the optional observability hooks for MCP tool calls.
type Instrumentation struct {
	Metrics   *metrics.Registry           // Prometheus counters, may be nil
	Repo      *repository.OAuthRepository // MCP tool call telemetry persistence, may be nil
	AuditRepo *repository.AdminRepository // audit_logs persistence for mutating tools, may be nil
	Log       *slog.Logger
}

var knownMCPToolNames = []string{
	"companies.list", "companies.get", "companies.create", "companies.update", "companies.archive",
	"contacts.list", "contacts.get", "contacts.create", "contacts.update", "contacts.archive",
	"leads.list", "leads.get", "leads.create", "leads.update", "leads.archive", "leads.convert",
	"deals.list", "deals.get", "deals.create", "deals.update", "deals.archive",
	"tasks.list", "tasks.get", "tasks.create", "tasks.update", "tasks.archive", "tasks.complete",
	"projects.list", "projects.get", "projects.create", "projects.update", "projects.archive",
	"search.global",
	"emails.list", "emails.get", "emails.create", "emails.update", "emails.delete", "emails.approve", "emails.send", "emails.retry",
	"emails.templates.list", "emails.templates.get", "emails.templates.create", "emails.templates.update", "emails.templates.delete", "emails.templates.apply",
	"mail.connections.list", "mail.connections.create", "mail.connections.update", "mail.connections.delete", "mail.connections.test", "mail.sync",
	"mail.oauth.providers", "mail.oauth.connect", "inbox.list", "inbox.get", "inbox.mark", "emails.tracking",
	"calendar_events.list", "calendar_events.get", "calendar_events.create", "calendar_events.update", "calendar_events.delete",
	"workflows.list", "workflows.get", "workflows.create", "workflows.update", "workflows.delete", "workflows.execute", "workflows.executions.list", "workflows.executions.get",
	"integrations.list", "integrations.get", "integrations.create", "integrations.update", "integrations.delete", "integrations.sync",
	"webhooks.list", "webhooks.get", "webhooks.create", "webhooks.update", "webhooks.delete", "webhooks.test",
	"admin.audit_logs.list", "admin.settings.get", "admin.settings.set", "admin.schema.get", "admin.stats.get",
	"pipelines.list", "pipelines.create", "pipelines.stages",
}

var mutatingMCPTools = map[string]bool{
	"companies.create": true, "companies.update": true, "companies.archive": true,
	"contacts.create": true, "contacts.update": true, "contacts.archive": true,
	"leads.create": true, "leads.update": true, "leads.archive": true, "leads.convert": true,
	"deals.create": true, "deals.update": true, "deals.archive": true,
	"tasks.create": true, "tasks.update": true, "tasks.archive": true, "tasks.complete": true,
	"projects.create": true, "projects.update": true, "projects.archive": true,
	"emails.create": true, "emails.update": true, "emails.delete": true, "emails.approve": true, "emails.send": true, "emails.retry": true,
	"emails.templates.create": true, "emails.templates.update": true, "emails.templates.delete": true, "emails.templates.apply": true,
	"mail.connections.create": true, "mail.connections.update": true, "mail.connections.delete": true, "mail.connections.test": true,
	"mail.sync": true, "mail.oauth.connect": true, "inbox.mark": true,
	"calendar_events.create": true, "calendar_events.update": true, "calendar_events.delete": true,
	"workflows.create": true, "workflows.update": true, "workflows.delete": true, "workflows.execute": true,
	"integrations.create": true, "integrations.update": true, "integrations.delete": true, "integrations.sync": true,
	"webhooks.create": true, "webhooks.update": true, "webhooks.delete": true, "webhooks.test": true,
	"admin.settings.set": true, "pipelines.create": true,
}

func isMutatingMCPTool(name string) bool {
	return mutatingMCPTools[name]
}

func extractMCPResource(tool string, rawParams any) (resourceType, resourceID string) {
	if idx := strings.LastIndexByte(tool, '.'); idx > 0 {
		resourceType = tool[:idx]
	} else {
		resourceType = tool
	}
	if p, ok := rawParams.(*mcp.CallToolParamsRaw); ok && len(p.Arguments) > 0 {
		var probe struct {
			ID       string `json:"id"`
			Provider string `json:"provider"`
			Category string `json:"category"`
			Key      string `json:"key"`
		}
		if json.Unmarshal(p.Arguments, &probe) == nil {
			switch {
			case probe.ID != "":
				resourceID = probe.ID
			case probe.Category != "" && probe.Key != "":
				resourceID = probe.Category + "/" + probe.Key
			case probe.Provider != "":
				resourceID = probe.Provider
			}
		}
	}
	return resourceType, resourceID
}

func extractCreatedIDFromResult(res mcp.Result) string {
	cr, ok := res.(*mcp.CallToolResult)
	if !ok || cr == nil || cr.StructuredContent == nil {
		return ""
	}
	m, ok := cr.StructuredContent.(map[string]any)
	if !ok {
		return ""
	}
	if id, ok := m["id"].(string); ok && id != "" {
		return id
	}
	for _, key := range []string{"company", "contact", "lead", "deal", "task", "project", "email", "template", "event", "workflow", "execution", "integration", "webhook", "connection", "pipeline"} {
		if raw, exists := m[key]; exists && raw != nil {
			if b, err := json.Marshal(raw); err == nil {
				var probe struct {
					ID string `json:"id"`
				}
				if json.Unmarshal(b, &probe) == nil && probe.ID != "" {
					return probe.ID
				}
			}
		}
	}
	return ""
}

// NewServer creates and configures the MCP server with all CRM tools.
// inst may be nil to disable per-tool observability.
func NewServer(tools *CRMTools, inst *Instrumentation) *Server {
	s := mcp.NewServer(
		&mcp.Implementation{Name: "crm", Version: "0.1.0"},
		nil,
	)

	crmTools := tools

	// Register all tools
	registerCompanyTools(s, crmTools)
	registerContactTools(s, crmTools)
	registerLeadTools(s, crmTools)
	registerDealTools(s, crmTools)
	registerTaskTools(s, crmTools)
	registerProjectTools(s, crmTools)
	registerSearchTools(s, crmTools)
	registerEmailTools(s, crmTools)
	registerCalendarTools(s, crmTools)
	registerWorkflowTools(s, crmTools)
	registerIntegrationTools(s, crmTools)
	registerWebhookTools(s, crmTools)
	registerMailTools(s, crmTools)
	registerAdminTools(s, crmTools)
	registerPipelineTools(s, crmTools)

	// Per-tool-call observability: count, time and audit every tools/call.
	if inst != nil {
		if inst.Metrics != nil {
			inst.Metrics.SetKnownMCPTools(knownMCPToolNames)
		}
		s.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				if method != "tools/call" {
					return next(ctx, method, req)
				}
				tool := ""
				if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok {
					tool = p.Name
				} else if raw, err := json.Marshal(req.GetParams()); err == nil {
					var probe struct {
						Name string `json:"name"`
					}
					if json.Unmarshal(raw, &probe) == nil {
						tool = probe.Name
					}
				}
				start := time.Now()
				res, err := next(ctx, method, req)
				dur := time.Since(start)
				status := "ok"
				errMsg := ""
				if err != nil {
					status = "error"
					errMsg = err.Error()
				} else if r, ok := res.(*mcp.CallToolResult); ok && r.IsError {
					status = "error"
					if len(r.Content) > 0 {
						if tc, ok := r.Content[0].(*mcp.TextContent); ok {
							errMsg = tc.Text
						}
					}
				}
				if inst.Metrics != nil {
					inst.Metrics.RecordMCPToolCall(tool, status, dur)
				}
				actor := auth.FromContext(ctx)
				ip := PeerIP(ctx)
				if inst.Repo != nil {
					// Record only the socket peer set by WithPeerIP; never fall back to
					// client-supplied X-Forwarded-For on a bearer-authenticated endpoint.
					rec := &model.MCPToolCall{
						ID: uuid.New(), WorkspaceID: actor.WorkspaceID,
						ActorType: actor.ActorType, ActorID: actor.ActorID,
						Tool: tool, Status: status, DurationUS: dur.Microseconds(),
						IPAddress: ip, CreatedAt: time.Now().UTC(),
					}
					if errMsg != "" {
						redacted := logging.Redact(errMsg)
						rec.Error = &redacted
					}
					bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
					defer cancel()
					if rerr := inst.Repo.RecordMCPToolCall(bg, rec); rerr != nil && inst.Log != nil {
						inst.Log.Error("mcp tool call audit write failed", "error", rerr, "tool", tool)
					}
				}
				if inst.AuditRepo != nil && isMutatingMCPTool(tool) && actor.WorkspaceID != "" {
					resType, resID := extractMCPResource(tool, req.GetParams())
					if resID == "" && status == "ok" {
						resID = extractCreatedIDFromResult(res)
					}
					summary := map[string]string{"tool": tool, "status": status}
					if cid := OAuthClientID(ctx); cid != "" {
						summary["client_id"] = cid
					}
					if errMsg != "" {
						summary["error"] = logging.Redact(errMsg)
					}
					newValues, _ := json.Marshal(summary)
					bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
					defer cancel()
					aerr := inst.AuditRepo.CreateAuditLog(bg, &model.AuditLog{
						ID:           uuid.New(),
						WorkspaceID:  actor.WorkspaceID,
						ActorType:    actor.ActorType,
						ActorID:      actor.ActorID,
						Action:       "mcp." + tool,
						ResourceType: resType,
						ResourceID:   resID,
						OldValues:    "{}",
						NewValues:    string(newValues),
						IPAddress:    ip,
						UserAgent:    UserAgent(ctx),
						CreatedAt:    time.Now().UTC(),
					})
					if aerr != nil && inst.Log != nil {
						inst.Log.Error("mcp audit log write failed", "error", aerr, "tool", tool)
					}
				}
				if inst.Log != nil {
					inst.Log.Info("mcp tool call", "tool", tool, "status", status, "duration_us", dur.Microseconds())
				}
				return res, err
			}
		})
	}

	// Create streamable HTTP handler
	streamableHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return s },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)

	return &Server{handler: streamableHandler, tools: tools}
}

// peerIPCtxKey carries the socket peer address of the MCP request. The audit
// record uses it instead of X-Forwarded-For, which any caller may set on an
// endpoint that is reachable with a bearer token.
type peerIPCtxKey struct{}
type userAgentCtxKey struct{}
type oauthClientIDCtxKey struct{}

// WithPeerIP records the request's socket peer address for the audit trail.
func WithPeerIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, peerIPCtxKey{}, ip)
}

// PeerIP returns the socket peer address recorded by WithPeerIP, or "".
func PeerIP(ctx context.Context) string {
	ip, _ := ctx.Value(peerIPCtxKey{}).(string)
	return ip
}

// WithUserAgent records the caller User-Agent header for MCP audit logs.
func WithUserAgent(ctx context.Context, ua string) context.Context {
	return context.WithValue(ctx, userAgentCtxKey{}, ua)
}

// UserAgent returns the caller User-Agent recorded by WithUserAgent, or "".
func UserAgent(ctx context.Context) string {
	ua, _ := ctx.Value(userAgentCtxKey{}).(string)
	return ua
}

// WithOAuthClientID records the OAuth client_id for MCP audit disambiguation.
func WithOAuthClientID(ctx context.Context, cid string) context.Context {
	return context.WithValue(ctx, oauthClientIDCtxKey{}, cid)
}

// OAuthClientID returns the OAuth client_id recorded by WithOAuthClientID, or "".
func OAuthClientID(ctx context.Context) string {
	cid, _ := ctx.Value(oauthClientIDCtxKey{}).(string)
	return cid
}

// Shutdown stops background goroutines started by MCP tools.
func (s *Server) Shutdown() {
	if s != nil && s.tools != nil {
		s.tools.Shutdown()
	}
}

// ServeHTTP handles MCP HTTP requests.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor := auth.FromContext(r.Context())
	if actor.ActorID == "" || actor.WorkspaceID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	s.handler.ServeHTTP(w, r)
}
