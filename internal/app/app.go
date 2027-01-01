// Package app wires the CRM application: routing, services, database, jobs.
//
// It is the single entry point used by HTTP handlers, MCP handlers and
// background jobs so that UI, REST and MCP share one application service
// layer. See Tech.md section 2.
package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"crm.local/internal/auth"
	"crm.local/internal/config"
	"crm.local/internal/db"
	"crm.local/internal/httpserver"
	"crm.local/internal/jobs"
	"crm.local/internal/jsonutil"
	"crm.local/internal/mcp"
	"crm.local/internal/memtrack"
	"crm.local/internal/metrics"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/service/admin"
	"crm.local/internal/service/agents"
	"crm.local/internal/service/calendar"
	"crm.local/internal/service/companies"
	"crm.local/internal/service/contacts"
	"crm.local/internal/service/dashboard"
	"crm.local/internal/service/deals"
	"crm.local/internal/service/email"
	"crm.local/internal/service/integrations"
	"crm.local/internal/service/leads"
	"crm.local/internal/service/mail"
	"crm.local/internal/service/oauth"
	"crm.local/internal/service/projects"
	"crm.local/internal/service/search"
	"crm.local/internal/service/tasks"
	"crm.local/internal/service/webhooks"
	"crm.local/internal/service/workflows"
	"crm.local/internal/uuid"
)

// App is the assembled CRM application.
type App struct {
	cfg        config.Config
	log        *slog.Logger
	db         *db.DB
	srv        *httpserver.Server
	jobs       *jobs.Pool
	memTracker *memtrack.MemoryTracker

	companyHandler     *httpserver.CompanyHandler
	contactHandler     *httpserver.ContactHandler
	leadHandler        *httpserver.LeadHandler
	dealHandler        *httpserver.DealHandler
	taskHandler        *httpserver.TaskHandler
	projectHandler     *httpserver.ProjectHandler
	searchHandler      *httpserver.SearchHandler
	authHandler        *httpserver.AuthHandler
	adminHandler       *httpserver.AdminHandler
	deploymentHandler  *httpserver.DeploymentHandler
	releaseFeed        *httpserver.ReleaseFeed
	agentHandler       *httpserver.AgentHandler
	emailHandler       *httpserver.EmailHandler
	calendarHandler    *httpserver.CalendarHandler
	workflowHandler    *httpserver.WorkflowHandler
	integrationHandler *httpserver.IntegrationHandler
	webhookHandler     *httpserver.WebhookHandler
	mailHandler        *httpserver.MailHandler
	mailSvc            *mail.Service
	dashboardHandler   *httpserver.DashboardHandler
	companiesExport    *httpserver.ExportHandler
	contactsExport     *httpserver.ExportHandler
	leadsExport        *httpserver.ExportHandler
	dealsExport        *httpserver.ExportHandler
	tasksExport        *httpserver.ExportHandler
	projectsExport     *httpserver.ExportHandler
	calendarExport     *httpserver.ExportHandler
	mcpServer          *mcp.Server
	oauthSvc           *oauth.Service
	oauthIssuer        string
	oauthHandler       *httpserver.OAuthHandler
	oauthRepo          *repository.OAuthRepository
	agentService       *agents.Service
	metrics            *metrics.Registry
	oauthLimitMu       sync.Mutex
	oauthTokenLimits   map[string]*oauthTokenLimiter
	cancel             context.CancelFunc
}

type oauthTokenLimiter struct {
	lim     *rate.Limiter
	lastHit time.Time
}

// New builds and initializes the application.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	smtpConfig, err := email.SMTPConfigFromEnvironment()
	if err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(ctx)
	initialized := false
	defer func() {
		if !initialized {
			cancel()
		}
	}()
	database, err := db.Open(ctx, db.Config{
		Path:              cfg.Database.Path,
		MaxOpenConns:      cfg.Database.MaxOpenConns,
		MaxIdleConns:      cfg.Database.MaxIdleConns,
		ConnMaxLifetime:   cfg.Database.ConnMaxLifetime,
		BusyTimeout:       cfg.Database.BusyTimeout,
		CacheSizeKiB:      cfg.Database.CacheSizeKiB,
		MmapSizeBytes:     cfg.Database.MmapSizeBytes,
		PRAGMAForeignKeys: cfg.Database.PRAGMAForeignKeys,
		PRAGMAJournalMode: cfg.Database.PRAGMAJournalMode,
		PRAGMASynchronous: cfg.Database.PRAGMASynchronous,
		PRAGMATempStore:   cfg.Database.PRAGMATempStore,
		PRAGMACacheSize:   cfg.Database.PRAGMACacheSize,
		PRAGMAPageSize:    cfg.Database.PRAGMAPageSize,
		PRAGMAMmapSize:    cfg.Database.PRAGMAMmapSize,
	}, log)
	if err != nil {
		return nil, err
	}
	defer func() {
		if !initialized {
			_ = database.Close()
		}
	}()

	// Bootstrap owner user if not exists
	ownerEmail := os.Getenv("CRM_OWNER_EMAIL")
	ownerPassword := os.Getenv("CRM_OWNER_PASSWORD")
	if ownerEmail != "" && ownerPassword != "" {
		if err := auth.OwnerBootstrap(ctx, database, ownerEmail, ownerPassword); err != nil {
			log.Warn("owner bootstrap failed", "error", err)
		}
	}

	srv := httpserver.New(httpserver.Config{
		Addr:            cfg.HTTP.Addr(),
		ReadTimeout:     cfg.HTTP.ReadTimeout,
		WriteTimeout:    cfg.HTTP.WriteTimeout,
		IdleTimeout:     cfg.HTTP.IdleTimeout,
		ShutdownTimeout: cfg.HTTP.ShutdownTimeout,
	}, log)

	jp := jobs.New(jobs.Config{
		Workers:   cfg.Jobs.Workers,
		QueueSize: cfg.Jobs.QueueSize,
	}, log)

	// Prometheus metrics registry: HTTP counters via middleware, job pool
	// counters read live on each scrape.
	metricsReg := metrics.New()
	metricsReg.SetJobStats(func() (uint64, uint64, uint64) {
		enqueued, completed, failed := jp.Counters()
		return uint64(enqueued), uint64(completed), uint64(failed)
	})

	// Initialize memory tracker
	memTracker := memtrack.NewMemoryTracker(log, 1000)
	memTracker.Start(ctx, 5*time.Second)

	app := &App{
		cfg:        cfg,
		log:        log,
		db:         database,
		srv:        srv,
		jobs:       jp,
		memTracker: memTracker,
		metrics:    metricsReg,
		cancel:     cancel,
	}

	// Initialize all services
	companySvc := companies.New(repository.NewCompanyRepository(database.SQL()), log)
	contactSvc := contacts.New(repository.NewContactRepository(database.SQL()), log)
	leadSvc := leads.New(repository.NewLeadRepository(database.SQL()), log)
	dealSvc := deals.New(repository.NewDealRepository(database.SQL()), log)
	taskSvc := tasks.New(repository.NewTaskRepository(database.SQL()), log)
	projectSvc := projects.New(repository.NewProjectRepository(database.SQL()), log)
	searchSvc := search.New(database.SQL())

	// Initialize dashboard service
	dashboardSvc := dashboard.New(
		repository.NewDealRepository(database.SQL()),
		repository.NewLeadRepository(database.SQL()),
		repository.NewTaskRepository(database.SQL()),
		repository.NewCompanyRepository(database.SQL()),
		repository.NewContactRepository(database.SQL()),
		log,
	)

	// Initialize Level 7 services
	emailRepo := repository.NewEmailRepository(database.SQL())
	emailSvc := email.New(emailRepo, log)
	emailSvc.SetJobPool(jp)
	if smtpConfig != nil {
		emailSvc.SetSMTPConfig(*smtpConfig)
	}
	emailSvc.RecoverStuck(ctx)
	emailSvc.StartPoller(ctx)

	// Mail: IMAP inbox connections + engagement tracking, started in background
	mailRepo := repository.NewMailRepository(database.SQL())
	mailCfg := mail.Config{
		TrackingBaseURL:       os.Getenv("CRM_PUBLIC_URL"),
		EncryptionKey:         os.Getenv("CRM_ENCRYPTION_KEY"),
		InsecureSkipTLSVerify: cfg.Security.MailInsecureSkipVerify,
		AllowedCIDRs:          append(append([]string{}, cfg.Security.SSRFAllowedCIDRs...), cfg.Security.HTTPClientAllowedCIDRs...),
	}
	mailSvc := mail.New(mailRepo,
		repository.NewContactRepository(database.SQL()),
		repository.NewLeadRepository(database.SQL()),
		mailCfg, log)
	if smtpConfig == nil {
		emailSvc.SetSMTPResolver(mailSvc.SMTPConfigForWorkspace)
	}
	mailSvc.Start(ctx)
	emailSvc.SetTracker(mailSvc)
	app.mailSvc = mailSvc

	calendarRepo := repository.NewCalendarRepository(database.SQL())
	calendarSvc := calendar.New(calendarRepo, log)

	workflowRepo := repository.NewWorkflowRepository(database.SQL())
	workflowSvc := workflows.New(workflowRepo, log)
	workflowSvc.SetJobPool(jp)
	workflowSvc.RecoverStuck(ctx)

	integrationRepo := repository.NewIntegrationRepository(database.SQL())
	integrationSvc := integrations.New(integrationRepo, log)

	webhookRepo := repository.NewWebhookRepository(database.SQL())
	webhookSvc := webhooks.New(webhookRepo, log)
	webhookSvc.SetJobPool(jp)
	emitEvent := func(ectx context.Context, wsID, event string, data map[string]any) {
		webhookSvc.Dispatch(ectx, wsID, event, data)
		workflowSvc.DispatchEvent(ectx, wsID, event, data)
	}
	companySvc.SetEventHook(emitEvent)
	contactSvc.SetEventHook(emitEvent)
	leadSvc.SetEventHook(emitEvent)
	dealSvc.SetEventHook(emitEvent)
	taskSvc.SetEventHook(emitEvent)
	projectSvc.SetEventHook(emitEvent)
	// Webhook signing secrets were stored plaintext while integration credentials
	// and API keys were sealed. Sealing here means a backup download or a direct
	// row read no longer yields a credential that lets a receiver's signature
	// check be satisfied by an attacker.
	webhookSvc.SetEncryptionKey(os.Getenv("CRM_ENCRYPTION_KEY"))
	webhookSvc.SetRequireSealedSecrets(cfg.Server.Env != "development" && cfg.Server.Env != "local" && cfg.Server.Env != "test")
	allowedCIDRs := append(append([]string{}, cfg.Security.SSRFAllowedCIDRs...), cfg.Security.HTTPClientAllowedCIDRs...)
	emailSvc.SetAllowedCIDRs(allowedCIDRs)
	integrationSvc.SetAllowedCIDRs(allowedCIDRs)
	webhookSvc.SetNetworkPolicy(allowedCIDRs, cfg.Security.HTTPClientTimeout, cfg.Security.HTTPClientMaxResponseSize)
	integrationSvc.SetEncryptionKey(os.Getenv("CRM_ENCRYPTION_KEY"))

	// Wire real workflow action executors without service import cycles.
	workflowSvc.SetActionHooks(workflows.ActionHooks{
		AllowedCIDRs: allowedCIDRs,
		CreateTask: func(hctx context.Context, wsID string, cfgMap, data map[string]any) error {
			title, _ := cfgMap["title"].(string)
			if strings.TrimSpace(title) == "" {
				if v, ok := data["title"].(string); ok {
					title = v
				} else {
					title = "Workflow task"
				}
			}
			desc, _ := cfgMap["description"].(string)
			prio, _ := cfgMap["priority"].(string)
			_, err := taskSvc.Create(hctx, permissions.AuthContext{ActorType: "system", ActorID: "workflow", WorkspaceID: wsID, Scopes: []string{"tasks:write"}}, tasks.CreateInput{Title: title, Description: desc, Priority: prio})
			return err
		},
		CreateEmailDraft: func(hctx context.Context, wsID string, cfgMap, data map[string]any) error {
			to, _ := cfgMap["to"].(string)
			if to == "" {
				to, _ = data["email"].(string)
			}
			subj, _ := cfgMap["subject"].(string)
			body, _ := cfgMap["body"].(string)
			_, err := emailSvc.CreateDraft(hctx, permissions.AuthContext{ActorType: "system", ActorID: "workflow", WorkspaceID: wsID, Scopes: []string{"emails:write"}}, email.CreateDraftInput{To: to, Subject: subj, Body: body})
			return err
		},
		AddNote: func(hctx context.Context, wsID string, cfgMap, data map[string]any) error {
			body, _ := cfgMap["body"].(string)
			if strings.TrimSpace(body) == "" {
				return errors.New("note body required")
			}
			relType, _ := cfgMap["related_type"].(string)
			relID, _ := cfgMap["related_id"].(string)
			if relType == "" {
				relType, _ = data["related_type"].(string)
			}
			if relID == "" {
				relID, _ = data["id"].(string)
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			_, err := database.SQL().ExecContext(hctx, `INSERT INTO notes (id, workspace_id, related_type, related_id, body, author_id, created_at, updated_at) VALUES (lower(hex(randomblob(16))), ?, ?, ?, ?, 'workflow', ?, ?)`, wsID, relType, relID, body, now, now)
			return err
		},
		AssignOwner: func(hctx context.Context, wsID string, cfgMap, data map[string]any) error {
			entity, _ := cfgMap["entity"].(string)
			ownerID, _ := cfgMap["owner_id"].(string)
			id, _ := cfgMap["id"].(string)
			if id == "" {
				id, _ = data["id"].(string)
			}
			if id == "" || ownerID == "" {
				return errors.New("id and owner_id required")
			}
			var tbl string
			switch strings.ToLower(entity) {
			case "contact", "contacts":
				tbl = "contacts"
			case "lead", "leads":
				tbl = "leads"
			case "deal", "deals":
				tbl = "deals"
			case "company", "companies":
				tbl = "companies"
			default:
				return errors.New("unsupported entity for assign_owner")
			}
			_, err := database.SQL().ExecContext(hctx, "UPDATE "+tbl+" SET owner_id = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND archived_at IS NULL", ownerID, time.Now().UTC().Format(time.RFC3339Nano), id, wsID)
			return err
		},
		UpdateField: func(hctx context.Context, wsID string, cfgMap, data map[string]any) error {
			entity, _ := cfgMap["entity"].(string)
			field, _ := cfgMap["field"].(string)
			id, _ := cfgMap["id"].(string)
			if id == "" {
				id, _ = data["id"].(string)
			}
			if id == "" || field == "" {
				return errors.New("id and field required")
			}
			allowed := map[string]map[string]bool{
				"leads":    {"status": true, "priority": true, "source": true},
				"contacts": {"status": true, "job_title": true},
				"tasks":    {"status": true, "priority": true},
			}
			tbl := strings.ToLower(entity)
			if !allowed[tbl][strings.ToLower(field)] {
				return errors.New("field not allowlisted for update_field")
			}
			_, err := database.SQL().ExecContext(hctx, "UPDATE "+tbl+" SET "+strings.ToLower(field)+" = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND archived_at IS NULL", cfgMap["value"], time.Now().UTC().Format(time.RFC3339Nano), id, wsID)
			return err
		},
	})

	adminRepo := repository.NewAdminRepository(database.SQL())
	mailSvc.SetSettingsRepo(adminRepo)
	dashboardSvc.SetActivityLoader(func(dctx context.Context, wsID string, limit int) ([]dashboard.ActivityItem, error) {
		rows, err := database.SQL().QueryContext(dctx, `SELECT id, action, resource_type, COALESCE(resource_id,''), actor_type, actor_id, created_at FROM audit_logs WHERE workspace_id = ? ORDER BY created_at DESC LIMIT ?`, wsID, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []dashboard.ActivityItem{}
		for rows.Next() {
			var it dashboard.ActivityItem
			var action, resType, resID, actorType, actorID, created string
			if err := rows.Scan(&it.ID, &action, &resType, &resID, &actorType, &actorID, &created); err != nil {
				return nil, err
			}
			it.Action = action
			it.Target = resType
			it.Description = resID
			it.UserName = actorType + ":" + actorID
			it.Time = created
			out = append(out, it)
		}
		return out, rows.Err()
	})
	adminSvc := admin.New(adminRepo, log)

	// Initialize agent services
	agentRepo := repository.NewAgentRepository(database.SQL())
	apiKeyRepo := repository.NewApiKeyRepository(database.SQL())
	agentSvc := agents.NewWithEncryption(agentRepo, apiKeyRepo, log, os.Getenv("CRM_ENCRYPTION_KEY"))
	app.agentService = agentSvc
	sessionOptions := auth.SessionOptions{CookieName: cfg.Security.SessionCookieName, Secure: cfg.Security.SessionCookieSecure, MaxAge: cfg.Security.SessionMaxAge, SameSite: http.SameSiteLaxMode}
	switch strings.ToLower(cfg.Security.SessionCookieSameSite) {
	case "strict":
		sessionOptions.SameSite = http.SameSiteStrictMode
	case "none":
		sessionOptions.SameSite = http.SameSiteNoneMode
	}

	// Initialize handlers
	app.companyHandler = httpserver.NewCompanyHandler(companySvc)
	app.companyHandler.SetLogger(log)
	app.contactHandler = httpserver.NewContactHandler(contactSvc, log)
	app.leadHandler = httpserver.NewLeadHandler(leadSvc, log)
	app.dealHandler = httpserver.NewDealHandler(dealSvc, log)
	app.taskHandler = httpserver.NewTaskHandler(taskSvc, log)
	app.projectHandler = httpserver.NewProjectHandler(projectSvc, log)
	app.searchHandler = httpserver.NewSearchHandler(searchSvc, log)
	app.authHandler = httpserver.NewAuthHandler(database, sessionOptions)
	app.authHandler.SetAllowRegistration(cfg.Security.AllowRegistration)
	app.authHandler.SetTrustedProxies(cfg.Security.TrustedProxies)
	app.authHandler.SetAuditLogger(adminRepo, log)
	app.adminHandler = httpserver.NewAdminHandler(database, jp, memTracker)
	app.deploymentHandler = httpserver.NewDeploymentHandler(
		cfg.Deployment.UpdaterURL,
		cfg.Deployment.UpdaterToken,
		cfg.Server.Version,
		cfg.Server.GitSHA,
		cfg.Server.BuildID,
	)
	app.releaseFeed = httpserver.NewReleaseFeed(
		cfg.Deployment.GitHubRepo,
		cfg.Deployment.GitHubToken,
		cfg.Server.Version,
		"CHANGELOG.md",
		log,
	)
	app.deploymentHandler.SetReleaseFeed(app.releaseFeed)
	app.releaseFeed.StartAutoCheck(ctx)
	app.agentHandler = httpserver.NewAgentHandler(agentSvc)
	app.agentHandler.SetTrustedProxies(cfg.Security.TrustedProxies)
	app.emailHandler = httpserver.NewEmailHandler(emailSvc)
	app.calendarHandler = httpserver.NewCalendarHandler(calendarSvc)
	app.workflowHandler = httpserver.NewWorkflowHandler(workflowSvc)
	app.integrationHandler = httpserver.NewIntegrationHandler(integrationSvc)
	app.webhookHandler = httpserver.NewWebhookHandler(webhookSvc)
	app.mailHandler = httpserver.NewMailHandler(mailSvc)
	app.mailHandler.SetCookieSecure(cfg.Security.SessionCookieSecure)
	app.dashboardHandler = httpserver.NewDashboardHandler(dashboardSvc)

	// CSV export/import handlers (per entity)
	app.companiesExport = httpserver.NewCompaniesExportHandler(companySvc)
	app.contactsExport = httpserver.NewContactsExportHandler(contactSvc)
	app.leadsExport = httpserver.NewLeadsExportHandler(leadSvc)
	app.dealsExport = httpserver.NewDealsExportHandler(dealSvc)
	app.tasksExport = httpserver.NewTasksExportHandler(taskSvc)
	app.projectsExport = httpserver.NewProjectsExportHandler(projectSvc)
	app.calendarExport = httpserver.NewCalendarExportHandler(calendarSvc)

	// Initialize MCP server with all services + per-tool observability
	oauthRepo := repository.NewOAuthRepository(database.SQL())
	app.adminHandler.SetOAuthRepo(oauthRepo)
	app.adminHandler.SetDatabasePath(cfg.Database.Path)
	// Every human session carries the full OwnerScopes() set, so a scope check
	// alone cannot restrict the /api/v1/admin/* operator surface. Setting
	// CRM_SECURITY_ADMIN_EMAILS is what actually limits who can reach it.
	var adminEmails []string
	if strings.TrimSpace(cfg.Security.AdminEmails) != "" {
		adminEmails = strings.Split(cfg.Security.AdminEmails, ",")
		app.adminHandler.SetAdminEmails(adminEmails)
	}
	app.oauthRepo = oauthRepo
	crmTools := mcp.NewCRMTools(
		companySvc, contactSvc, leadSvc, dealSvc, taskSvc, projectSvc, searchSvc,
		emailSvc, calendarSvc, workflowSvc, integrationSvc, webhookSvc, mailSvc, adminSvc,
		repository.NewPipelineRepository(database.SQL()), log,
	)
	crmTools.SetAdminEmails(adminEmails, adminRepo)
	app.mcpServer = mcp.NewServer(
		crmTools,
		&mcp.Instrumentation{Metrics: metricsReg, Repo: oauthRepo, AuditRepo: adminRepo, Log: log},
	)

	// OAuth 2.1 service for the MCP endpoint (JWT access tokens, PKCE, DCR)
	oauthIssuer := strings.TrimRight(cfg.Security.OAuthIssuer, "/")
	if oauthIssuer == "" {
		oauthIssuer = strings.TrimRight(os.Getenv("CRM_PUBLIC_URL"), "/")
	}
	if oauthIssuer == "" {
		scheme := "http"
		if cfg.Security.SessionCookieSecure {
			scheme = "https"
		}
		host := cfg.HTTP.Host
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		oauthIssuer = scheme + "://" + (&config.HTTP{Host: host, Port: cfg.HTTP.Port}).Addr()
	}
	app.oauthIssuer = oauthIssuer
	oauthSecret := []byte(cfg.Security.OAuthSecret)
	if len(oauthSecret) == 0 {
		// dev fallback: derive a stable secret from the database path
		oauthSecret = []byte("dev-oauth-secret:" + cfg.Database.Path)
		log.Warn("CRM_OAUTH_SECRET not set; using derived dev secret (set it in production)")
	}
	app.oauthSvc = oauth.New(oauthRepo, oauthIssuer, oauthSecret)
	app.oauthHandler = httpserver.NewOAuthHandler(app.oauthSvc, database)
	app.oauthHandler.SetSessionCookieConfig(cfg.Security.SessionCookieName, cfg.Security.SessionCookieSecure)
	app.oauthHandler.SetTrustedProxies(cfg.Security.TrustedProxies)

	// Add security middleware (applies to all routes including public).
	// Headers and rate limiting run before CORS so preflight responses carry them too.
	secCfg := cfg.Security.ToSecurityConfig()
	app.srv.MiddlewareNoAuth(metricsReg.Middleware)
	app.srv.MiddlewareNoAuth(security.SecurityHeadersMiddlewareWithOptions(log, cfg.Security.SessionCookieSecure))
	app.srv.MiddlewareNoAuth(security.RateLimitMiddleware(secCfg, log))
	app.srv.MiddlewareNoAuth(security.CORSMiddleware(secCfg, log))
	app.srv.MiddlewareNoAuth(security.RequestSizeMiddleware(secCfg, log))
	app.srv.MiddlewareNoAuth(security.TimeoutMiddleware(secCfg, log))
	app.srv.MiddlewareNoAuth(security.CrossOriginMiddleware(cfg.Security.CORSAllowedOrigins))
	if cfg.Security.CSRFEnabled {
		app.srv.MiddlewareNoAuth(security.CSRFMiddleware(security.CSRFConfig{
			Enabled:           cfg.Security.CSRFEnabled,
			HeaderName:        cfg.Security.CSRFHeaderName,
			CookieName:        cfg.Security.CSRFCookieName,
			TokenBytes:        cfg.Security.CSRFTokenLength,
			CookieSecure:      cfg.Security.SessionCookieSecure,
			CookieSameSite:    sessionOptions.SameSite,
			SessionCookieName: cfg.Security.SessionCookieName,
			// Login/register/OAuth protocol flows must work before any CSRF cookie exists;
			// they are still protected by the cross-origin middleware and rate limits.
			// /oauth/authorize enforces its own oauth_consent cookie + form token.
			// /mcp and /api/v1/mcp only skip CSRF for Bearer or cookieless requests (handled in CSRFMiddleware).
			ExemptPaths: []string{"/api/v1/auth/login", "/api/v1/auth/register", "/oauth/register", "/oauth/token", "/oauth/revoke", "/oauth/authorize", "/api/v1/mail/oauth/callback"},
		}))
	}

	// Add auth middleware to protected routes
	app.srv.Middleware(auth.SessionMiddleware(app.db, log, sessionOptions))
	app.srv.Middleware(httpserver.AuditMiddlewareWithOptions(adminRepo, log, cfg.Security.TrustedProxies, int(cfg.Security.AuditLogMaxSize)))

	app.registerRoutes(srv)
	srv.ServeStatic("/", "web/dist")
	initialized = true
	return app, nil
}

// Handler returns the top-level HTTP handler.
func (a *App) Handler() http.Handler { return a.srv.Handler() }

// Shutdown performs graceful shutdown of background workers, jobs, and the database.
func (a *App) Shutdown(ctx context.Context) {
	if a.cancel != nil {
		a.cancel()
	}
	if a.mailSvc != nil {
		a.mailSvc.Stop()
	}
	if a.mcpServer != nil {
		a.mcpServer.Shutdown()
	}
	if a.memTracker != nil {
		a.memTracker.Stop()
	}
	if a.releaseFeed != nil {
		a.releaseFeed.Stop()
	}
	if a.jobs != nil {
		a.jobs.Shutdown(ctx)
	}
	if a.srv != nil {
		a.srv.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

// Close releases resources.
func (a *App) Close() {
	if a.cancel != nil {
		a.cancel()
	}
	if a.mailSvc != nil {
		a.mailSvc.Stop()
	}
	if a.mcpServer != nil {
		a.mcpServer.Shutdown()
	}
	if a.memTracker != nil {
		a.memTracker.Stop()
	}
	if a.releaseFeed != nil {
		a.releaseFeed.Stop()
	}
	if a.jobs != nil {
		_ = a.jobs.Close()
	}
	if a.srv != nil {
		a.srv.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

// registerRoutes wires the initial route set. Routes are added as levels
// deliver features; nothing is registered that is not implemented.
func (a *App) registerRoutes(srv *httpserver.Server) {
	// Auth (public - no auth middleware)
	srv.HandleFuncNoAuth("/api/v1/auth/login", a.authHandler.Login)
	srv.HandleFuncNoAuth("/api/v1/auth/register", a.authHandler.Register)
	srv.HandleFuncNoAuth("/api/v1/auth/logout", a.authHandler.Logout)
	srv.HandleFunc("/api/v1/auth/me", a.authHandler.Me)
	srv.HandleFunc("/api/v1/admin/settings/password", a.authHandler.ChangePassword)

	// Public health/check endpoints
	srv.HandleFuncNoAuth("/health", a.handleHealth)
	srv.HandleFuncNoAuth("/ready", a.handleReady)
	srv.HandleFuncNoAuth("/metrics", a.metricsHandler())
	srv.HandleFunc("/api/v1/status", a.adminHandler.RequireAdminRead(a.handleStatus))

	// Search
	srv.HandleFunc("/api/v1/search", a.searchHandler.Search)

	// Dashboard
	srv.HandleFunc("/api/v1/dashboard/metrics", a.dashboardHandler.GetMetrics)

	// Companies
	srv.HandleFunc("/api/v1/companies", a.companyHandler.List)
	srv.HandleFunc("/api/v1/companies/create", a.companyHandler.Create)
	srv.HandleFunc("/api/v1/companies/{id}", a.handleCompany)

	// Contacts
	srv.HandleFunc("/api/v1/contacts", a.contactHandler.List)
	srv.HandleFunc("/api/v1/contacts/create", a.contactHandler.Create)
	srv.HandleFunc("/api/v1/contacts/{id}", a.handleContact)

	// Leads
	srv.HandleFunc("/api/v1/leads", a.leadHandler.List)
	srv.HandleFunc("/api/v1/leads/create", a.leadHandler.Create)
	srv.HandleFunc("/api/v1/leads/{id}", a.handleLead)
	srv.HandleFunc("/api/v1/leads/{id}/convert", a.leadHandler.Convert)

	// Deals
	srv.HandleFunc("/api/v1/pipelines", a.handlePipelines)
	srv.HandleFunc("/api/v1/deals", a.dealHandler.List)
	srv.HandleFunc("/api/v1/deals/create", a.dealHandler.Create)
	srv.HandleFunc("/api/v1/deals/{id}", a.handleDeal)

	// Tasks
	srv.HandleFunc("/api/v1/tasks", a.taskHandler.List)
	srv.HandleFunc("/api/v1/tasks/create", a.taskHandler.Create)
	srv.HandleFunc("/api/v1/tasks/{id}", a.handleTask)
	srv.HandleFunc("/api/v1/tasks/{id}/complete", a.taskHandler.Complete)

	// Projects
	srv.HandleFunc("/api/v1/projects", a.projectHandler.List)
	srv.HandleFunc("/api/v1/projects/create", a.projectHandler.Create)
	srv.HandleFunc("/api/v1/projects/{id}", a.handleProject)

	// Emails
	srv.HandleFunc("/api/v1/emails", a.emailHandler.List)
	srv.HandleFunc("/api/v1/emails/create", a.emailHandler.Create)
	srv.HandleFunc("/api/v1/emails/{id}", a.handleEmail)
	srv.HandleFunc("/api/v1/emails/{id}/approve", a.emailHandler.Approve)
	srv.HandleFunc("/api/v1/emails/{id}/send", a.emailHandler.Send)
	srv.HandleFunc("/api/v1/emails/retry", a.emailHandler.RetryFailed)
	srv.HandleFunc("/api/v1/email-templates", a.emailHandler.ListTemplates)
	srv.HandleFunc("/api/v1/email-templates/create", a.emailHandler.CreateTemplate)
	srv.HandleFunc("/api/v1/email-templates/{id}", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			a.emailHandler.GetTemplate(w, r)
		case http.MethodPatch:
			a.emailHandler.UpdateTemplate(w, r)
		case http.MethodDelete:
			a.emailHandler.DeleteTemplate(w, r)
		default:
			jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		}
	})
	srv.HandleFunc("/api/v1/email-templates/{id}/apply", a.emailHandler.ApplyTemplate)

	// Calendar
	srv.HandleFunc("/api/v1/calendar", a.calendarHandler.List)
	srv.HandleFunc("/api/v1/calendar/create", a.calendarHandler.Create)
	srv.HandleFunc("/api/v1/calendar/{id}", a.handleCalendar)

	// CSV Export / Import (per entity)
	srv.HandleFunc("/api/v1/companies/export", a.companiesExport.ExportCSV)
	srv.HandleFunc("/api/v1/companies/import", a.companiesExport.ImportCSV)
	srv.HandleFunc("/api/v1/contacts/export", a.contactsExport.ExportCSV)
	srv.HandleFunc("/api/v1/contacts/import", a.contactsExport.ImportCSV)
	srv.HandleFunc("/api/v1/leads/export", a.leadsExport.ExportCSV)
	srv.HandleFunc("/api/v1/leads/import", a.leadsExport.ImportCSV)
	srv.HandleFunc("/api/v1/deals/export", a.dealsExport.ExportCSV)
	srv.HandleFunc("/api/v1/deals/import", a.dealsExport.ImportCSV)
	srv.HandleFunc("/api/v1/tasks/export", a.tasksExport.ExportCSV)
	srv.HandleFunc("/api/v1/tasks/import", a.tasksExport.ImportCSV)
	srv.HandleFunc("/api/v1/projects/export", a.projectsExport.ExportCSV)
	srv.HandleFunc("/api/v1/projects/import", a.projectsExport.ImportCSV)
	srv.HandleFunc("/api/v1/calendar/export", a.calendarExport.ExportCSV)
	srv.HandleFunc("/api/v1/calendar/import", a.calendarExport.ImportCSV)

	// Workflows
	srv.HandleFunc("/api/v1/workflows", a.workflowHandler.List)
	srv.HandleFunc("/api/v1/workflows/create", a.workflowHandler.Create)
	srv.HandleFunc("/api/v1/workflows/{id}", a.handleWorkflow)
	srv.HandleFunc("/api/v1/workflows/{id}/execute", a.workflowHandler.Execute)
	srv.HandleFunc("/api/v1/workflow-executions", a.workflowHandler.ListExecutions)
	srv.HandleFunc("/api/v1/workflow-executions/{id}", a.workflowHandler.GetExecution)

	// Integrations
	srv.HandleFunc("/api/v1/integrations", a.integrationHandler.List)
	srv.HandleFunc("/api/v1/integrations/create", a.integrationHandler.Create)
	srv.HandleFunc("/api/v1/integrations/{id}", a.handleIntegration)
	srv.HandleFunc("/api/v1/integrations/{id}/credentials", a.integrationHandler.UpdateCredentials)
	srv.HandleFunc("/api/v1/integrations/{id}/sync", a.integrationHandler.Sync)
	srv.HandleFunc("/api/v1/integrations/{id}/test", a.integrationHandler.Test)
	srv.HandleFunc("/api/v1/integrations/{id}/logs", a.integrationHandler.ListLogs)

	// Webhooks
	srv.HandleFunc("/api/v1/webhooks", a.webhookHandler.List)
	srv.HandleFunc("/api/v1/webhooks/create", a.webhookHandler.Create)
	srv.HandleFunc("/api/v1/webhooks/{id}", a.handleWebhook)
	srv.HandleFunc("/api/v1/webhooks/{id}/test", a.webhookHandler.Test)

	// Mail connections (IMAP inbox sync) + inbox + tracking stats
	srv.HandleFunc("/api/v1/mail/oauth/providers", a.mailHandler.ListOAuthProviders)
	srv.HandleFunc("/api/v1/mail/oauth/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			a.adminHandler.RequireAdminRead(a.mailHandler.GetOAuthConfig)(w, r)
		case http.MethodPost:
			a.adminHandler.RequireAdminWrite(a.mailHandler.SaveOAuthConfig)(w, r)
		case http.MethodDelete:
			a.adminHandler.RequireAdminWrite(a.mailHandler.DeleteOAuthConfig)(w, r)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	srv.HandleFunc("/api/v1/mail/oauth/connect", a.mailHandler.BeginOAuthConnect)
	srv.HandleFunc("/api/v1/mail/oauth/start", a.mailHandler.StartOAuthHandoff)
	srv.HandleFuncNoAuth("/api/v1/mail/oauth/callback", a.mailHandler.OAuthCallback)
	srv.HandleFunc("/api/v1/mail/connections", a.mailHandler.ListConnections)
	srv.HandleFunc("/api/v1/mail/connections/create", a.mailHandler.CreateConnection)
	srv.HandleFunc("/api/v1/mail/connections/{id}", a.mailHandler.HandleConnection)
	srv.HandleFunc("/api/v1/mail/connections/{id}/test", a.mailHandler.TestConnection)
	srv.HandleFunc("/api/v1/mail/sync", a.mailHandler.SyncNow)
	srv.HandleFunc("/api/v1/inbox", a.mailHandler.ListInbound)
	srv.HandleFunc("/api/v1/inbox/{id}", a.mailHandler.HandleInbound)
	srv.HandleFunc("/api/v1/emails/{id}/tracking", a.mailHandler.TrackingStats)

	// Public engagement tracking endpoints (token-authenticated, no session)
	srv.HandleFuncNoAuth("GET /t/o/{token}", a.mailHandler.TrackOpen)
	srv.HandleFuncNoAuth("GET /t/c/{token}", a.mailHandler.TrackClick)

	// MCP endpoint (handles auth via session cookie, then Bearer token / API key)
	srv.HandleFunc("/mcp", a.handleMCP)
	srv.HandleFunc("/api/v1/mcp", a.handleMCP)

	// OAuth 2.1 endpoints for MCP clients (RFC 8414/9728 discovery, DCR, auth code + PKCE)
	if a.cfg.Security.OAuthEnabled {
		srv.HandleFuncNoAuth("GET /.well-known/oauth-protected-resource", a.oauthHandler.WellKnownProtectedResource)
		srv.HandleFuncNoAuth("GET /.well-known/oauth-authorization-server", a.oauthHandler.WellKnownAuthorizationServer)
		srv.HandleFuncNoAuth("POST /oauth/register", a.oauthHandler.Register)
		srv.HandleFuncNoAuth("/oauth/authorize", a.oauthHandler.Authorize)
		srv.HandleFuncNoAuth("POST /oauth/token", a.oauthHandler.Token)
		srv.HandleFuncNoAuth("POST /oauth/revoke", a.oauthHandler.Revoke)
	}

	// Admin endpoints (authenticated and operator-allowlisted)
	srv.HandleFunc("/api/v1/admin/health", a.adminHandler.Health)
	srv.HandleFunc("/api/v1/admin/metrics", a.adminHandler.Metrics)
	srv.HandleFunc("/api/v1/admin/queues", a.adminHandler.Queues)
	srv.HandleFunc("/api/v1/admin/memory", a.adminHandler.MemoryStatus)
	srv.HandleFunc("/api/v1/admin/memory/gc", a.adminHandler.ForceGC)
	srv.HandleFunc("/api/v1/admin/schema/tables", a.adminHandler.SchemaTables)
	srv.HandleFunc("/api/v1/admin/schema/migrations", a.adminHandler.SchemaMigrations)
	srv.HandleFunc("/api/v1/admin/audit", a.adminHandler.AuditLogs)
	srv.HandleFunc("/api/v1/admin/workflows", a.adminHandler.Workflows)
	srv.HandleFunc("/api/v1/admin/integrations", a.adminHandler.Integrations)

	// Backup / Restore (requires human user session, CSRF-protected via session auth)
	srv.HandleFunc("/api/v1/admin/backup/download", a.adminHandler.BackupDownload)
	srv.HandleFunc("/api/v1/admin/backup/import", a.adminHandler.BackupImport)

	// One-click deployment updater proxy (strictly gated to operator allowlist)
	srv.HandleFunc("/api/v1/admin/deployment/status", a.adminHandler.RequireAdminRead(a.deploymentHandler.Status))
	srv.HandleFunc("/api/v1/admin/deployment/check", a.adminHandler.RequireAdminWrite(a.deploymentHandler.Check))
	srv.HandleFunc("/api/v1/admin/deployment/update", a.adminHandler.RequireAdminWrite(a.deploymentHandler.Update))

	// Cached GitHub Releases & CHANGELOG.md feed for What's New / announcements
	srv.HandleFunc("/api/v1/releases", a.releaseFeed.ServeHTTP)

	// MCP connections: OAuth clients, issued access tokens, and per-tool activity.
	srv.HandleFunc("/api/v1/mcp/clients", a.adminHandler.RequireAdminRead(a.oauthHandler.ListClients))
	srv.HandleFunc("DELETE /api/v1/mcp/clients/{id}", a.adminHandler.RequireAdminWrite(a.oauthHandler.DeleteClient))
	srv.HandleFunc("/api/v1/mcp/tokens", a.adminHandler.RequireAdminRead(a.oauthHandler.ListAccessTokens))
	srv.HandleFunc("DELETE /api/v1/mcp/tokens/{hash}", a.adminHandler.RequireAdminWrite(a.oauthHandler.DeleteAccessToken))
	srv.HandleFunc("/api/v1/mcp/stats", a.adminHandler.MCPToolStats)
	srv.HandleFunc("/api/v1/mcp/calls", a.adminHandler.MCPToolCalls)
	srv.HandleFunc("/api/v1/admin/agents", a.adminHandler.Agents)
	srv.HandleFunc("/api/v1/admin/mcp/stats", a.adminHandler.MCPToolStats)
	srv.HandleFunc("/api/v1/admin/mcp/calls", a.adminHandler.MCPToolCalls)

	// Agent endpoints
	srv.HandleFunc("/api/v1/agents", a.agentHandler.List)
	srv.HandleFunc("/api/v1/agents/create", a.agentHandler.Create)
	srv.HandleFunc("/api/v1/agents/{id}", a.handleAgent)
	srv.HandleFunc("/api/v1/agents/{id}/restore", a.agentHandler.Restore)

	// API Key endpoints
	srv.HandleFunc("/api/v1/api-keys", a.agentHandler.ListApiKeys)
	srv.HandleFunc("/api/v1/api-keys/create", a.agentHandler.CreateApiKey)
	srv.HandleFunc("/api/v1/api-keys/mcp-key", a.agentHandler.CreateMCPKey)
	srv.HandleFunc("/api/v1/api-keys/{id}/reveal", a.agentHandler.RevealApiKey)
	srv.HandleFunc("/api/v1/api-keys/{id}/rotate", a.agentHandler.RotateApiKey)
	srv.HandleFunc("/api/v1/api-keys/{id}", a.handleApiKey)
}

func (a *App) handleCompany(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.companyHandler.Get(w, r)
	case http.MethodPatch:
		a.companyHandler.Update(w, r)
	case http.MethodDelete:
		a.companyHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleContact(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.contactHandler.Get(w, r)
	case http.MethodPatch:
		a.contactHandler.Update(w, r)
	case http.MethodDelete:
		a.contactHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleLead(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.leadHandler.Get(w, r)
	case http.MethodPatch:
		a.leadHandler.Update(w, r)
	case http.MethodDelete:
		a.leadHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleDeal(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.dealHandler.Get(w, r)
	case http.MethodPatch:
		a.dealHandler.Update(w, r)
	case http.MethodDelete:
		a.dealHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleTask(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.taskHandler.Get(w, r)
	case http.MethodPatch:
		a.taskHandler.Update(w, r)
	case http.MethodDelete:
		a.taskHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleProject(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.projectHandler.Get(w, r)
	case http.MethodPatch:
		a.projectHandler.Update(w, r)
	case http.MethodDelete:
		a.projectHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleAgent(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete && r.URL.Query().Get("action") == "delete" {
		a.agentHandler.Delete(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.agentHandler.Get(w, r)
	case http.MethodPatch:
		a.agentHandler.Update(w, r)
	case http.MethodDelete:
		a.agentHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleApiKey(w http.ResponseWriter, r *http.Request) {
	// Check for ?action=delete query param for hard delete
	if r.Method == http.MethodDelete && r.URL.Query().Get("action") == "delete" {
		a.agentHandler.DeleteApiKey(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.agentHandler.GetApiKey(w, r)
	case http.MethodPatch:
		a.agentHandler.UpdateApiKey(w, r)
	case http.MethodDelete:
		a.agentHandler.RevokeApiKey(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleEmail(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.emailHandler.Get(w, r)
	case http.MethodPatch:
		a.emailHandler.Update(w, r)
	case http.MethodDelete:
		a.emailHandler.Delete(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleCalendar(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.calendarHandler.Get(w, r)
	case http.MethodPatch:
		a.calendarHandler.Update(w, r)
	case http.MethodDelete:
		a.calendarHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleWorkflow(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.workflowHandler.Get(w, r)
	case http.MethodPatch:
		a.workflowHandler.Update(w, r)
	case http.MethodDelete:
		a.workflowHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleIntegration(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.integrationHandler.Get(w, r)
	case http.MethodPatch:
		a.integrationHandler.Update(w, r)
	case http.MethodDelete:
		a.integrationHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) handleWebhook(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.webhookHandler.Get(w, r)
	case http.MethodPatch:
		a.webhookHandler.Update(w, r)
	case http.MethodDelete:
		a.webhookHandler.Archive(w, r)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (a *App) allowOAuthToken(key string) bool {
	if strings.TrimSpace(key) == "" {
		return false
	}
	now := time.Now()
	a.oauthLimitMu.Lock()
	defer a.oauthLimitMu.Unlock()
	if a.oauthTokenLimits == nil {
		a.oauthTokenLimits = make(map[string]*oauthTokenLimiter)
	}
	if len(a.oauthTokenLimits) > 10000 {
		for k, v := range a.oauthTokenLimits {
			if now.Sub(v.lastHit) > 15*time.Minute {
				delete(a.oauthTokenLimits, k)
			}
		}
	}
	entry, ok := a.oauthTokenLimits[key]
	if !ok {
		if len(a.oauthTokenLimits) > 10000 {
			return false
		}
		entry = &oauthTokenLimiter{lim: rate.NewLimiter(rate.Limit(2), 30)}
		a.oauthTokenLimits[key] = entry
	}
	entry.lastHit = now
	return entry.lim.Allow()
}

func (a *App) handleMCP(w http.ResponseWriter, r *http.Request) {
	// First try session auth (set by SessionMiddleware on /api/v1/mcp)
	actor := auth.GetAuth(r)
	if actor.ActorID == "" {
		// Fall back to Authorization: Bearer <token> (for /mcp and API keys / OAuth JWT)
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			metaURL := "/.well-known/oauth-protected-resource"
			if a.oauthIssuer != "" {
				metaURL = a.oauthIssuer + metaURL
			}
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+metaURL+`", error="invalid_token"`)
			jsonutil.Error(w, http.StatusUnauthorized, "unauthorized", "API key or OAuth token required")
			return
		}
		token := parts[1]
		if httpserver.IsJWT(token) && a.oauthSvc != nil {
			// OAuth 2.1 JWT access token (RFC 9068)
			actx, clientID, err := a.oauthSvc.ValidateAccessTokenWithClient(r.Context(), token)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", error_description="invalid or expired token"`)
				jsonutil.Error(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
				return
			}
			rateKey := actx.WorkspaceID + ":" + clientID + ":" + actx.ActorID
			if !a.allowOAuthToken(rateKey) {
				w.Header().Set("Retry-After", "60")
				jsonutil.Error(w, http.StatusTooManyRequests, "rate_limited", "rate limit exceeded")
				return
			}
			actor = *actx
			r = r.WithContext(mcp.WithOAuthClientID(r.Context(), clientID))
		} else {
			// Legacy agent API key
			key, err := a.agentService.ValidateApiKey(r.Context(), uuid.HashAPIKey(token))
			if errors.Is(err, agents.ErrRateLimited) {
				w.Header().Set("Retry-After", "60")
				jsonutil.Error(w, 429, "rate_limited", err.Error())
				return
			}
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				jsonutil.Error(w, http.StatusUnauthorized, "unauthorized", "invalid API key")
				return
			}
			actor = permissions.AuthContext{ActorType: "agent", ActorID: key.AgentID, WorkspaceID: key.WorkspaceID, Scopes: key.Scopes}
		}
	}
	r = r.WithContext(auth.WithAuth(r.Context(), actor))
	// Record trusted client IP (ignoring forged X-Forwarded-For unless peer is in TrustedProxies).
	if peer := security.ClientIP(r, a.cfg.Security.TrustedProxies); peer != "" {
		r = r.WithContext(mcp.WithPeerIP(r.Context(), peer))
	}
	if ua := r.UserAgent(); ua != "" {
		r = r.WithContext(mcp.WithUserAgent(r.Context(), ua))
	}
	if a.mcpServer != nil {
		a.mcpServer.ServeHTTP(w, r)
	} else {
		jsonutil.Error(w, http.StatusNotImplemented, "not_implemented", "MCP not configured")
	}
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": a.cfg.Server.Version,
		"build":   a.cfg.Server.BuildID,
	})
}

func (a *App) metricsHandler() http.HandlerFunc {
	token := strings.TrimSpace(os.Getenv("CRM_METRICS_TOKEN"))
	return func(w http.ResponseWriter, r *http.Request) {
		if token != "" {
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if got == r.Header.Get("Authorization") || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		} else {
			host := security.ClientIP(r, a.cfg.Security.TrustedProxies)
			ip := net.ParseIP(strings.Trim(host, "[]"))
			if ip == nil || (!ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast()) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		a.metrics.Handler(w, r)
	}
}

func (a *App) handleReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if a.db == nil || !a.db.Ready() {
		jsonutil.Error(w, http.StatusServiceUnavailable, "not_ready", "database unavailable")
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"status": "ready"})
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := auth.GetAuth(r)
	if err := permissions.Authorize(actor, "admin:read"); err != nil {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "insufficient permissions")
		return
	}
	jsonutil.Write(w, http.StatusOK, a.statusPayload())
}

func (a *App) statusPayload() map[string]any {
	return map[string]any{
		"version":  a.cfg.Server.Version,
		"build":    a.cfg.Server.BuildID,
		"env":      a.cfg.Server.Env,
		"uptime":   a.srv.Uptime().String(),
		"database": a.db.Status(),
		"jobs":     a.jobs.Status(),
		"memory":   a.srv.MemoryStatus(),
	}
}

var _ = time.Now
