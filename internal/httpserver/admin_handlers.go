// Package httpserver — REST handlers for admin endpoints.
package httpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"crm.local/internal/db"
	"crm.local/internal/jobs"
	"crm.local/internal/jsonutil"
	"crm.local/internal/memtrack"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/processmetrics"
	"crm.local/internal/repository"

	_ "modernc.org/sqlite"
)

// Only CRM records are restored from an uploaded backup. Account credentials,
// sessions, workspaces, mailboxes, integrations, and app configuration belong
// to the destination account and must remain untouched.
var dataOnlyRestoreTables = []string{
	"pipelines",
	"pipeline_stages",
	"companies",
	"contacts",
	"leads",
	"deals",
	"projects",
	"tasks",
	"notes",
	"activities",
	"attachments",
	"saved_views",
	"calendar_events",
	"email_templates",
	"emails",
	"workflows",
	"workflow_executions",
	"integration_sync_logs",
}

// AdminHandler wraps admin endpoints.
type AdminHandler struct {
	db         *db.DB
	jobs       *jobs.Pool
	memTracker *memtrack.MemoryTracker
	oauthRepo  *repository.OAuthRepository
	start      time.Time
	// dbPath is the on-disk database file, used by backup download/import.
	dbPath string
	// importMu serialises imports so two restores cannot interleave.
	importMu chan struct{}
	// adminEmails restricts the operator surface to specific accounts. Every
	// human session carries OwnerScopes(), so the scope check in
	// requireAdminScope passes for any logged-in user unless this allowlist is
	// set. Empty means unrestricted.
	adminEmails map[string]bool
}

// NewAdminHandler returns a handler for admin endpoints.
func NewAdminHandler(database *db.DB, jobPool *jobs.Pool, memTracker *memtrack.MemoryTracker) *AdminHandler {
	h := &AdminHandler{
		db:         database,
		jobs:       jobPool,
		memTracker: memTracker,
		start:      time.Now(),
		importMu:   make(chan struct{}, 1),
	}
	h.importMu <- struct{}{}
	return h
}

// SetDatabasePath records the on-disk database file for backup/restore.
func (h *AdminHandler) SetDatabasePath(path string) { h.dbPath = path }

// SetAdminEmails restricts the operator surface to the given addresses.
func (h *AdminHandler) SetAdminEmails(emails []string) {
	h.adminEmails = map[string]bool{}
	for _, e := range emails {
		if v := strings.ToLower(strings.TrimSpace(e)); v != "" {
			h.adminEmails[v] = true
		}
	}
}

// SetOAuthRepo wires the OAuth/MCP-observability repository (optional).
func (h *AdminHandler) SetOAuthRepo(r *repository.OAuthRepository) { h.oauthRepo = r }

// MCPToolStats returns aggregated per-tool MCP call stats for the caller's workspace.
func (h *AdminHandler) MCPToolStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	if h.oauthRepo == nil {
		jsonutil.Error(w, http.StatusNotImplemented, "not_implemented", "MCP observability not configured")
		return
	}
	actor := getAuth(r)
	since := time.Now().UTC().Add(-24 * time.Hour)
	if v := r.URL.Query().Get("since_hours"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 24*365 {
			since = time.Now().UTC().Add(-time.Duration(n) * time.Hour)
		}
	}
	stats, err := h.oauthRepo.MCPToolCallStats(r.Context(), actor.WorkspaceID, since)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to load MCP tool call stats")
		return
	}
	if stats == nil {
		stats = []repository.MCPToolStat{}
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"items": stats, "since": since})
}

// MCPToolCalls lists recent MCP tool calls for the caller's workspace.
func (h *AdminHandler) MCPToolCalls(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	if h.oauthRepo == nil {
		jsonutil.Error(w, http.StatusNotImplemented, "not_implemented", "MCP observability not configured")
		return
	}
	actor := getAuth(r)
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	calls, err := h.oauthRepo.ListMCPToolCalls(r.Context(), actor.WorkspaceID, limit)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to load MCP tool calls")
		return
	}
	if calls == nil {
		calls = []model.MCPToolCall{}
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"items": calls})
}

func (h *AdminHandler) Health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}

	started := time.Now()
	databaseOK := h.db != nil && h.db.Ready()
	databaseStatus, databaseMessage := "healthy", "Database connection OK"
	if !databaseOK {
		databaseStatus, databaseMessage = "down", "Database unavailable"
	}
	jobOK := h.jobs != nil
	jobDetails := map[string]any{}
	if h.jobs != nil {
		jobDetails = h.jobs.Status()
		if closed, ok := jobDetails["closed"].(bool); ok && closed {
			jobOK = false
		}
	}
	jobStatus, jobMessage := "healthy", "Job pool running"
	if !jobOK {
		jobStatus, jobMessage = "down", "Job pool unavailable"
	}
	timestamp := time.Now().UTC().Format(time.RFC3339)
	checks := []map[string]any{{"id": "database", "name": "database", "status": databaseStatus, "message": databaseMessage, "latency_ms": float64(time.Since(started).Microseconds()) / 1000, "timestamp": timestamp, "details": map[string]any{}}, {"id": "jobs", "name": "jobs", "status": jobStatus, "message": jobMessage, "latency_ms": 0, "timestamp": timestamp, "details": jobDetails}}
	status := http.StatusOK
	if !databaseOK || !jobOK {
		status = http.StatusServiceUnavailable
	}
	jsonutil.Write(w, status, map[string]any{"checks": checks})
}

func (h *AdminHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	metrics := map[string]any{
		"cpu_usage":      0.0, // Would need OS-specific implementation
		"memory_usage":   m.HeapAlloc,
		"memory_total":   m.Sys,
		"disk_usage":     0, // Would need disk usage check
		"disk_total":     0,
		"network_in":     0,
		"network_out":    0,
		"goroutines":     runtime.NumGoroutine(),
		"db_connections": h.db.SQL().Stats().OpenConnections,
		"db_idle":        h.db.SQL().Stats().Idle,
		"uptime_seconds": time.Since(h.start).Seconds(),
	}
	metrics["process_memory"] = nil
	if processMemory, err := processmetrics.Memory(); err == nil {
		metrics["process_memory"] = processMemory
	}

	jsonutil.Write(w, http.StatusOK, metrics)
}

func (h *AdminHandler) Queues(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}

	queueStats := []map[string]any{}
	if h.jobs != nil {
		stats := h.jobs.Status()
		stats["name"] = "default"
		elapsed := time.Since(h.start).Minutes()
		if completed, ok := stats["completed"].(int64); ok && elapsed > 0 {
			stats["throughput_per_min"] = float64(completed) / elapsed
		}
		queueStats = append(queueStats, stats)
	}

	jsonutil.Write(w, http.StatusOK, map[string]any{"queues": queueStats})
}

func (h *AdminHandler) SchemaTables(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, 405, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	tables, err := repository.NewAdminRepository(h.db.SQL()).GetSchemaTables(r.Context())
	if err != nil {
		jsonutil.Error(w, 500, "schema_failed", "could not read schema")
		return
	}
	items := []map[string]any{}
	for _, table := range tables {
		if q := strings.ToLower(r.URL.Query().Get("q")); q != "" && !strings.Contains(strings.ToLower(table.Name), q) {
			continue
		}
		if kind := r.URL.Query().Get("type"); kind != "" && kind != "table" {
			continue
		}
		columns := []map[string]any{}
		for _, column := range table.Columns {
			columns = append(columns, map[string]any{"name": column.Name, "type": column.Type, "nullable": !column.NotNull, "default_value": column.Default, "primary_key": column.PK})
		}
		indexes := []map[string]any{}
		for _, index := range table.Indexes {
			indexes = append(indexes, map[string]any{"name": index, "columns": []string{}, "type": "index"})
		}
		items = append(items, map[string]any{"id": table.Name, "name": table.Name, "type": "table", "columns": columns, "indexes": indexes, "foreign_keys": []any{}})
	}
	total := len(items)
	limit, offset := pagination(r)
	start := min(offset, total)
	end := min(start+limit, total)
	jsonutil.Write(w, 200, map[string]any{"items": items[start:end], "total": total, "limit": limit, "offset": offset})
}

func (h *AdminHandler) SchemaMigrations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, 405, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	migrations, err := repository.NewAdminRepository(h.db.SQL()).GetSchemaMigrations(r.Context())
	if err != nil {
		jsonutil.Error(w, 500, "migrations_failed", "could not read migrations")
		return
	}
	items := []map[string]any{}
	for _, migration := range migrations {
		items = append(items, map[string]any{"id": fmt.Sprint(migration.Version), "name": migration.Name, "applied_at": migration.AppliedAt})
	}
	jsonutil.Write(w, 200, map[string]any{"items": items})
}

func (h *AdminHandler) AuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, 405, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	limit, offset := pagination(r)
	page, err := repository.NewAdminRepository(h.db.SQL()).ListAuditLogs(r.Context(), repository.AuditLogListOptions{Query: r.URL.Query().Get("q"), WorkspaceID: getAuth(r).WorkspaceID, ActorType: r.URL.Query().Get("actor_type"), Action: r.URL.Query().Get("action"), ActorID: r.URL.Query().Get("actor_id"), ResourceType: r.URL.Query().Get("resource_type"), ResourceID: r.URL.Query().Get("resource_id"), Sort: r.URL.Query().Get("sort"), Order: r.URL.Query().Get("order"), StartFrom: r.URL.Query().Get("start_from"), StartTo: r.URL.Query().Get("start_to"), EndBefore: r.URL.Query().Get("end_before"), Limit: limit, Offset: offset})
	if err != nil {
		jsonutil.Error(w, 500, "audit_failed", "could not load audit records")
		return
	}
	jsonutil.Write(w, 200, page)
}

func (h *AdminHandler) Workflows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	limit, offset := pagination(r)
	page, err := repository.NewWorkflowRepository(h.db.SQL()).List(r.Context(), repository.WorkflowListOptions{
		WorkspaceID: getAuth(r).WorkspaceID,
		Query:       r.URL.Query().Get("q"),
		Status:      r.URL.Query().Get("status"),
		Limit:       limit,
		Offset:      offset,
		Sort:        r.URL.Query().Get("sort"),
		Order:       r.URL.Query().Get("order"),
	})
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "could not load workflows")
		return
	}
	jsonutil.Write(w, http.StatusOK, page)
}

func (h *AdminHandler) Integrations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}
	limit, offset := pagination(r)
	opts := repository.IntegrationListOptions{
		WorkspaceID: getAuth(r).WorkspaceID,
		Query:       r.URL.Query().Get("q"),
		Provider:    r.URL.Query().Get("provider"),
		Status:      r.URL.Query().Get("status"),
		Limit:       limit,
		Offset:      offset,
		Sort:        r.URL.Query().Get("sort"),
		Order:       r.URL.Query().Get("order"),
	}
	repo := repository.NewIntegrationRepository(h.db.SQL())
	items, err := repo.List(r.Context(), opts)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "could not load integrations")
		return
	}
	total, err := repo.Count(r.Context(), opts)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "could not count integrations")
		return
	}
	jsonutil.Write(w, http.StatusOK, repository.NewPage(items, total, limit, offset))
}

func (h *AdminHandler) MemoryStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	var memStats map[string]any
	if h.memTracker != nil {
		stats := h.memTracker.GetStats()
		budget := memtrack.DefaultMemoryBudget()
		memStats = map[string]any{
			"sample_count":         stats.SampleCount,
			"max_rss_bytes":        stats.MaxRSSBytes,
			"max_heap_alloc_bytes": stats.MaxHeapAllocBytes,
			"avg_rss_bytes":        stats.AvgRSSBytes,
			"avg_heap_alloc_bytes": stats.AvgHeapAllocBytes,
			"current_rss_bytes":    stats.CurrentRSSBytes,
			"current_heap_bytes":   stats.CurrentHeapBytes,
			"current_goroutines":   stats.CurrentGoroutines,
			"gc_count":             stats.GCCount,
			"status":               stats.String(budget),
			"budget": map[string]any{
				"normal_mib":  budget.NormalBudget / 1024 / 1024,
				"heavy_mib":   budget.HeavyBudget / 1024 / 1024,
				"ceiling_mib": budget.CeilingBudget / 1024 / 1024,
			},
		}
	} else {
		memStats = map[string]any{
			"current_rss_bytes":  m.HeapSys,
			"current_heap_bytes": m.HeapAlloc,
			"current_goroutines": runtime.NumGoroutine(),
			"gc_count":           m.NumGC,
			"status":             "unknown",
		}
	}

	jsonutil.Write(w, http.StatusOK, memStats)
}

func (h *AdminHandler) Agents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:read") {
		return
	}

	// Query agents from database
	query := r.URL.Query().Get("q")
	enabledFilter := r.URL.Query().Get("enabled")
	limit := 50
	offset := 0

	if v := r.URL.Query().Get("limit"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			limit = parsed
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			offset = parsed
		}
	}

	limit = repository.ClampLimit(limit)
	offset = max(offset, 0)

	// Get workspace from auth context (admin endpoints are protected)
	actor := getAuth(r)
	workspaceID := actor.WorkspaceID

	sqlQuery := `SELECT id, workspace_id, name, description, provider, enabled, scopes, rate_limit, last_used_at, created_at, updated_at FROM agents WHERE workspace_id = ?`
	args := []any{workspaceID}

	if query != "" {
		sqlQuery += ` AND (name LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`
		term := "%" + repository.EscapeLike(query) + "%"
		args = append(args, term, term)
	}
	if enabledFilter != "" {
		sqlQuery += ` AND enabled = ?`
		if enabledFilter == "true" {
			args = append(args, 1)
		} else {
			args = append(args, 0)
		}
	}

	// Count total
	countQuery := `SELECT COUNT(*) FROM agents WHERE workspace_id = ?`
	countArgs := []any{workspaceID}
	if query != "" {
		countQuery += ` AND (name LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`
		term := "%" + repository.EscapeLike(query) + "%"
		countArgs = append(countArgs, term, term)
	}
	if enabledFilter != "" {
		countQuery += ` AND enabled = ?`
		if enabledFilter == "true" {
			countArgs = append(countArgs, 1)
		} else {
			countArgs = append(countArgs, 0)
		}
	}

	var total int
	if err := h.db.SQL().QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to count agents")
		return
	}

	sqlQuery += ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := h.db.SQL().QueryContext(r.Context(), sqlQuery, args...)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to query agents")
		return
	}
	defer rows.Close()

	items := []map[string]any{}
	for rows.Next() {
		var id, workspaceIDResult, name, description, provider, scopesRaw string
		var enabled int
		var rateLimit sql.NullInt64
		var lastUsedAt, createdAt, updatedAt sql.NullString
		if err := rows.Scan(&id, &workspaceIDResult, &name, &description, &provider, &enabled, &scopesRaw, &rateLimit, &lastUsedAt, &createdAt, &updatedAt); err != nil {
			continue
		}
		scopes := []string{}
		_ = json.Unmarshal([]byte(scopesRaw), &scopes)
		var rateLimitPtr *int64
		if rateLimit.Valid {
			v := rateLimit.Int64
			rateLimitPtr = &v
		}
		items = append(items, map[string]any{
			"id":           id,
			"workspace_id": workspaceIDResult,
			"name":         name,
			"description":  description,
			"provider":     provider,
			"enabled":      enabled == 1,
			"scopes":       scopes,
			"rate_limit":   rateLimitPtr,
			"last_used_at": nullStringToPtr(lastUsedAt),
			"created_at":   createdAt.String,
			"updated_at":   updatedAt.String,
		})
	}
	if err := rows.Err(); err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to iterate agents")
		return
	}

	jsonutil.Write(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
	})
}

func nullStringToPtr(ns sql.NullString) *string {
	if ns.Valid {
		return &ns.String
	}
	return nil
}

func (h *AdminHandler) ForceGC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:write") {
		return
	}

	if h.memTracker == nil {
		jsonutil.Error(w, http.StatusServiceUnavailable, "not_available", "memory tracker not initialized")
		return
	}

	before, after := h.memTracker.ForceGC()
	var freed uint64
	if before.RSSBytes > after.RSSBytes {
		freed = before.RSSBytes - after.RSSBytes
	}

	jsonutil.Write(w, http.StatusOK, map[string]any{
		"before": map[string]any{
			"rss_bytes":        before.RSSBytes,
			"heap_alloc_bytes": before.HeapAllocBytes,
			"heap_sys_bytes":   before.HeapSysBytes,
			"goroutines":       before.Goroutines,
			"gc_count":         before.GCCount,
		},
		"after": map[string]any{
			"rss_bytes":        after.RSSBytes,
			"heap_alloc_bytes": after.HeapAllocBytes,
			"heap_sys_bytes":   after.HeapSysBytes,
			"goroutines":       after.Goroutines,
			"gc_count":         after.GCCount,
		},
		"freed_bytes": freed,
	})
}

// requireAdminScope gates an admin endpoint on an explicit scope instead of
// merely on a valid session. Every authenticated session in this product
// carries OwnerScopes(), so a session check alone grants these operator routes
// to any user in any workspace — including the whole-database backup.
// The service layer is the only place tenant isolation is enforced, and these
// handlers bypass it, so the scope check must happen here, before any work.
// Callers pass "admin:write" for endpoints that mutate process-global state.
// RequireAdminRead wraps a handler to enforce admin:read and the adminEmails allowlist.
func (h *AdminHandler) RequireAdminRead(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.requireAdminScope(w, r, "admin:read") {
			return
		}
		next(w, r)
	}
}

// RequireAdminWrite wraps a handler to enforce admin:write and the adminEmails allowlist.
func (h *AdminHandler) RequireAdminWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.requireAdminScope(w, r, "admin:write") {
			return
		}
		next(w, r)
	}
}

func (h *AdminHandler) requireAdminScope(w http.ResponseWriter, r *http.Request, scope string) bool {
	actor := getAuth(r)
	// The service-layer scope mechanism is the first gate, but it cannot be the
	// only one: SessionMiddleware grants every human session the full
	// OwnerScopes() set (auth.go), so Authorize(actor, "admin:read") succeeds for
	// any logged-in user regardless of intent. Restricting these operator routes
	// to named accounts is what actually limits reach.
	if len(h.adminEmails) > 0 {
		email := strings.ToLower(strings.TrimSpace(h.adminEmail(r)))
		if !h.adminEmails[email] {
			jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator")
			return false
		}
	} else if h.db != nil && h.db.SQL() != nil {
		// Fail closed on multi-user databases when no operator allowlist is configured.
		var userCount int
		if err := h.db.SQL().QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil || userCount > 1 {
			jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator allowlist")
			return false
		}
	}
	if err := permissions.Authorize(actor, scope); err != nil {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator")
		return false
	}
	return true
}

// adminEmail resolves the caller's email for the operator allowlist. The actor
// carries only an id, so the users table is the source of truth.
func (h *AdminHandler) adminEmail(r *http.Request) string {
	actor := getAuth(r)
	if actor.ActorID == "" || actor.WorkspaceID == "" {
		return ""
	}
	email, err := repository.NewAdminRepository(h.db.SQL()).UserEmail(r.Context(), actor.ActorID, actor.WorkspaceID)
	if err != nil {
		return ""
	}
	return email
}

func pagination(r *http.Request) (int, int) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	return repository.ClampLimit(limit), max(offset, 0)
}

// BackupDownload streams the current SQLite database file as an attachment.
func (h *AdminHandler) BackupDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:write") {
		return
	}
	if h.dbPath == "" {
		jsonutil.Error(w, http.StatusInternalServerError, "not_configured", "database path not configured")
		return
	}
	actor := getAuth(r)
	if actor.ActorType != "user" {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "backup requires a human user session")
		return
	}
	if sqlDB := h.db.SQL(); sqlDB != nil && os.Getenv("CRM_ALLOW_MULTI_TENANT_BACKUP") != "true" {
		var wsCount int
		if err := sqlDB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM workspaces`).Scan(&wsCount); err == nil && wsCount > 1 {
			jsonutil.Error(w, http.StatusForbidden, "multi_tenant_backup_disabled", "full database export is disabled on multi-workspace instances")
			return
		}
	}
	// Create a consistent atomic snapshot using VACUUM INTO rather than copying
	// the live DB file (which can miss concurrent WAL frames or produce a torn file).
	tmpDir, err := os.MkdirTemp("", "crm-backup-*")
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot create snapshot directory")
		return
	}
	defer os.RemoveAll(tmpDir)
	snapPath := filepath.Join(tmpDir, "backup.db")
	if sqlDB := h.db.SQL(); sqlDB != nil {
		if _, err := sqlDB.ExecContext(r.Context(), "VACUUM INTO ?", snapPath); err != nil {
			jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot snapshot database before backup")
			return
		}
	}
	f, err := os.Open(snapPath)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot open backup snapshot")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot stat backup snapshot")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/x-sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"crm-backup-%s.db\"", time.Now().UTC().Format("20060102-150405")))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	_, _ = io.Copy(w, f)
}

// BackupImport restores CRM records from an uploaded SQLite backup into the
// signed-in user's workspace. Account, mail, and application settings are kept.
func (h *AdminHandler) BackupImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.requireAdminScope(w, r, "admin:write") {
		return
	}
	if h.dbPath == "" {
		jsonutil.Error(w, http.StatusInternalServerError, "not_configured", "database path not configured")
		return
	}
	actor := getAuth(r)
	if actor.ActorType != "user" {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "restore requires a human user session")
		return
	}
	// Serialize imports before parsing multipart uploads to prevent concurrent RAM spikes.
	select {
	case <-h.importMu:
	case <-r.Context().Done():
		jsonutil.Error(w, http.StatusRequestTimeout, "request_cancelled", "request cancelled while waiting for import lock")
		return
	}
	defer func() { h.importMu <- struct{}{} }()
	// Parse multipart form with explicit HTTP body cap (max 100 MiB).
	r.Body = http.MaxBytesReader(w, r.Body, 100<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", "multipart form parse failed (max 100 MiB)")
		return
	}
	file, header, err := r.FormFile("database")
	if err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", "missing 'database' file field")
		return
	}
	defer file.Close()
	// Basic validation: must end in .db or .sqlite or .sqlite3
	name := strings.ToLower(header.Filename)
	if !(strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".sqlite") || strings.HasSuffix(name, ".sqlite3")) {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", "file must be a SQLite database (.db, .sqlite, .sqlite3)")
		return
	}
	// Stage the upload in the system temp directory, not beside the live
	// database. A directory under filepath.Dir(dbPath) put attacker-controlled
	// content in the same directory as the production file and its WAL sidecar.
	tmpDir, err := os.MkdirTemp("", "crm-import-*")
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot create temp dir")
		return
	}
	defer os.RemoveAll(tmpDir)
	tmpPath := filepath.Join(tmpDir, "uploaded.db")
	out, err := os.Create(tmpPath)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot write temp file")
		return
	}
	if _, err := io.Copy(out, file); err != nil {
		_ = out.Close()
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot write temp file")
		return
	}
	if err := out.Close(); err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot close temp file")
		return
	}
	// Validate: open read-only with trusted_schema disabled and verify integrity.
	// Close before ATTACH so Windows releases the file lock.
	validateURI, err := db.FileURI(tmpPath, "mode=ro&_pragma=trusted_schema(OFF)")
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot build validation URI")
		return
	}
	validateDB, err := sql.Open("sqlite", validateURI)
	if err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", "not a valid SQLite database")
		return
	}
	var checkResult string
	if err := validateDB.QueryRowContext(r.Context(), "PRAGMA integrity_check").Scan(&checkResult); err != nil || checkResult != "ok" {
		_ = validateDB.Close()
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", "uploaded database failed integrity check")
		return
	}
	var cnt int
	for _, t := range []string{"users", "workspaces", "companies", "contacts", "leads", "deals", "api_keys"} {
		if err := validateDB.QueryRowContext(r.Context(), "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", t).Scan(&cnt); err != nil || cnt == 0 {
			_ = validateDB.Close()
			jsonutil.Error(w, http.StatusBadRequest, "invalid_file", fmt.Sprintf("missing required table: %s", t))
			return
		}
	}
	// Table existence is not enough: the importer copies by column name, so also
	// require the columns the row filter and ownership rewrite depend on. Without
	// this a crafted file whose tables lack workspace_id would import unscopable
	// rows instead of being rejected.
	if err := validateImportShape(r.Context(), validateDB); err != nil {
		_ = validateDB.Close()
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", err.Error())
		return
	}
	if err := validateDB.Close(); err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot close validation handle")
		return
	}
	// Attach the uploaded DB and copy only CRM records in a single transaction.
	//
	// This runs on its own dedicated handle rather than a connection drawn from
	// the shared pool. ATTACH is per-connection state, so attaching to a pooled
	// connection made import_db visible to every other request that happened to
	// be served by that same connection while the import was running. A handle
	// pinned to MaxOpenConns(1)/MaxIdleConns(1) keeps the uploaded schema
	// reachable only from this request, and closing it detaches implicitly.
	importURI, err := db.FileURI(h.dbPath, "_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=trusted_schema(OFF)")
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot build import URI")
		return
	}
	importHandle, err := sql.Open("sqlite", importURI)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot open import connection")
		return
	}
	defer importHandle.Close()
	importHandle.SetMaxOpenConns(1)
	importHandle.SetMaxIdleConns(1)

	conn, err := importHandle.Conn(r.Context())
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot get import connection")
		return
	}
	defer conn.Close()
	// Attach the uploaded database
	if _, err := conn.ExecContext(r.Context(), "ATTACH DATABASE ? AS import_db", tmpPath); err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot attach uploaded database")
		return
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "DETACH DATABASE import_db") }()
	tx, err := conn.BeginTx(r.Context(), nil)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot begin transaction")
		return
	}
	// The restore replaces related tables as a set. Defer foreign-key checks
	// until commit so parent rows can be cleared and reinserted regardless of
	// table order; SQLite validates the final restored database atomically.
	if _, err := tx.ExecContext(r.Context(), "PRAGMA defer_foreign_keys = ON"); err != nil {
		_ = tx.Rollback()
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot defer foreign-key checks")
		return
	}
	// Fail before deleting any destination workspace data if the uploaded backup
	// does not contain this workspace.
	var wsExists int
	if err := tx.QueryRowContext(r.Context(), `SELECT 1 FROM import_db.workspaces WHERE id = ?`, actor.WorkspaceID).Scan(&wsExists); err != nil || wsExists != 1 {
		_ = tx.Rollback()
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", "backup does not contain records for this workspace")
		return
	}
	// Restore only CRM entities present in both schemas. Delete children before
	// parents so ON DELETE CASCADE / SET NULL cannot silently wipe unrelated rows,
	// then insert parents before children.
	var activeTables []string
	for _, t := range dataOnlyRestoreTables {
		if sqliteTableExists(r.Context(), tx, "main", t) && sqliteTableExists(r.Context(), tx, "import_db", t) {
			activeTables = append(activeTables, t)
		}
	}
	for i := len(activeTables) - 1; i >= 0; i-- {
		t := activeTables[i]
		if t == "pipeline_stages" {
			if _, err := tx.ExecContext(r.Context(), `DELETE FROM pipeline_stages WHERE pipeline_id IN (SELECT id FROM pipelines WHERE workspace_id=?)`, actor.WorkspaceID); err != nil {
				_ = tx.Rollback()
				jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "cannot clear table pipeline_stages")
				return
			}
		} else {
			if _, err := tx.ExecContext(r.Context(), fmt.Sprintf("DELETE FROM %s WHERE workspace_id=?", quoteSQLiteIdentifier(t)), actor.WorkspaceID); err != nil {
				_ = tx.Rollback()
				jsonutil.Error(w, http.StatusInternalServerError, "internal_error", fmt.Sprintf("cannot clear table %s", t))
				return
			}
		}
	}
	importedTables := 0
	for _, t := range activeTables {
		targetColumns, err := sqliteTableColumns(r.Context(), tx, "main", t)
		if err != nil {
			_ = tx.Rollback()
			jsonutil.Error(w, http.StatusInternalServerError, "internal_error", fmt.Sprintf("cannot inspect current table %s", t))
			return
		}
		sourceColumns, err := sqliteTableColumns(r.Context(), tx, "import_db", t)
		if err != nil {
			_ = tx.Rollback()
			jsonutil.Error(w, http.StatusInternalServerError, "internal_error", fmt.Sprintf("cannot inspect uploaded table %s", t))
			return
		}
		sourceByName := make(map[string]string, len(sourceColumns))
		for _, column := range sourceColumns {
			sourceByName[strings.ToLower(column)] = column
		}
		var destNames, sourceExprs []string
		var queryArgs []any
		for _, column := range targetColumns {
			if sourceName, exists := sourceByName[strings.ToLower(column)]; exists {
				destNames = append(destNames, quoteSQLiteIdentifier(column))
				switch strings.ToLower(column) {
				case "workspace_id":
					sourceExprs = append(sourceExprs, "?")
					queryArgs = append(queryArgs, actor.WorkspaceID)
				case "owner_id", "assignee_id", "created_by", "updated_by", "author_id", "actor_id":
					// Source-account user IDs are never imported. Attribute records
					// to the destination actor instead of retaining foreign identities.
					sourceExprs = append(sourceExprs, "?")
					queryArgs = append(queryArgs, actor.ActorID)
				default:
					sourceExprs = append(sourceExprs, quoteSQLiteIdentifier(sourceName))
				}
			}
		}
		if len(destNames) == 0 {
			continue
		}
		// Only import rows that belong to the actor's own workspace in the
		// uploaded backup. A backup file can contain other workspaces; their
		// rows must never be copied into the destination workspace.
		where := ` WHERE workspace_id = (SELECT id FROM import_db.workspaces WHERE id = ?)`
		whereArgs := []any{actor.WorkspaceID}
		if t == "pipeline_stages" {
			where = ` WHERE pipeline_id IN (SELECT id FROM import_db.pipelines WHERE workspace_id = (SELECT id FROM import_db.workspaces WHERE id = ?))`
		}
		statement := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM import_db.%s%s", quoteSQLiteIdentifier(t), strings.Join(destNames, ", "), strings.Join(sourceExprs, ", "), quoteSQLiteIdentifier(t), where)
		if _, err := tx.ExecContext(r.Context(), statement, append(queryArgs, whereArgs...)...); err != nil {
			_ = tx.Rollback()
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				jsonutil.Error(w, http.StatusBadRequest, "invalid_file", "backup contains conflicting record IDs")
				return
			}
			jsonutil.Error(w, http.StatusInternalServerError, "internal_error", fmt.Sprintf("cannot import data into table %s", t))
			return
		}
		importedTables++
	}
	// Verify every restored foreign key stays strictly within actor.WorkspaceID
	// (PRAGMA defer_foreign_keys alone checks global PK existence, not tenant scope).
	if err := validateRestoredWorkspaceLinks(r.Context(), tx, actor.WorkspaceID); err != nil {
		_ = tx.Rollback()
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", err.Error())
		return
	}
	// Commit the whole import
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "import transaction failed")
		return
	}
	// Checkpoint WAL to make it durable and clean
	if _, err := importHandle.ExecContext(r.Context(), "PRAGMA wal_checkpoint(FULL)"); err != nil {
		slog.Warn("backup import WAL checkpoint failed", "error", err)
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{
		"ok":          true,
		"tables":      importedTables,
		"imported_at": time.Now().UTC().Format(time.RFC3339),
	})
}

func validateRestoredWorkspaceLinks(ctx context.Context, tx *sql.Tx, workspaceID string) error {
	checks := []struct {
		table, col, ref string
	}{
		{"contacts", "company_id", "companies"},
		{"leads", "company_id", "companies"},
		{"deals", "pipeline_id", "pipelines"},
		{"deals", "company_id", "companies"},
		{"deals", "primary_contact_id", "contacts"},
		{"deals", "lead_id", "leads"},
		{"tasks", "project_id", "projects"},
		{"projects", "company_id", "companies"},
		{"workflow_executions", "workflow_id", "workflows"},
	}
	for _, chk := range checks {
		if !sqliteTableExists(ctx, tx, "main", chk.table) || !sqliteTableExists(ctx, tx, "main", chk.ref) {
			continue
		}
		var bad int
		q := fmt.Sprintf(
			`SELECT COUNT(*) FROM %s t WHERE t.workspace_id = ? AND t.%s IS NOT NULL AND t.%s <> '' AND NOT EXISTS (SELECT 1 FROM %s r WHERE r.id = t.%s AND r.workspace_id = ?)`,
			quoteSQLiteIdentifier(chk.table), quoteSQLiteIdentifier(chk.col), quoteSQLiteIdentifier(chk.col),
			quoteSQLiteIdentifier(chk.ref), quoteSQLiteIdentifier(chk.col),
		)
		if err := tx.QueryRow(q, workspaceID, workspaceID).Scan(&bad); err != nil {
			return fmt.Errorf("cannot verify workspace references for %s.%s", chk.table, chk.col)
		}
		if bad > 0 {
			return fmt.Errorf("backup contains cross-workspace reference in %s.%s", chk.table, chk.col)
		}
	}
	if sqliteTableExists(ctx, tx, "main", "deals") && sqliteTableExists(ctx, tx, "main", "pipeline_stages") && sqliteTableExists(ctx, tx, "main", "pipelines") {
		var bad int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM deals d WHERE d.workspace_id = ? AND NOT EXISTS (SELECT 1 FROM pipeline_stages s JOIN pipelines p ON p.id = s.pipeline_id WHERE s.id = d.stage_id AND s.pipeline_id = d.pipeline_id AND p.workspace_id = ?)`, workspaceID, workspaceID).Scan(&bad); err != nil {
			return fmt.Errorf("cannot verify deal pipeline stage ownership")
		}
		if bad > 0 {
			return fmt.Errorf("backup contains cross-workspace or mismatched pipeline/stage reference in deals.stage_id")
		}
	}
	for _, tbl := range []string{"tasks", "notes", "activities", "calendar_events", "emails"} {
		if !sqliteTableExists(ctx, tx, "main", tbl) {
			continue
		}
		for relType, refTable := range map[string]string{
			"company": "companies", "companies": "companies",
			"contact": "contacts", "contacts": "contacts",
			"lead": "leads", "leads": "leads",
			"deal": "deals", "deals": "deals",
			"task": "tasks", "tasks": "tasks",
			"project": "projects", "projects": "projects",
		} {
			if !sqliteTableExists(ctx, tx, "main", refTable) {
				continue
			}
			var bad int
			q := fmt.Sprintf(
				`SELECT COUNT(*) FROM %s t WHERE t.workspace_id = ? AND LOWER(COALESCE(t.related_type,'')) = ? AND t.related_id IS NOT NULL AND t.related_id <> '' AND NOT EXISTS (SELECT 1 FROM %s r WHERE r.id = t.related_id AND r.workspace_id = ?)`,
				quoteSQLiteIdentifier(tbl), quoteSQLiteIdentifier(refTable),
			)
			if err := tx.QueryRowContext(ctx, q, workspaceID, relType, workspaceID).Scan(&bad); err != nil {
				return fmt.Errorf("cannot verify polymorphic references for %s", tbl)
			}
			if bad > 0 {
				return fmt.Errorf("backup contains cross-workspace related_id in %s", tbl)
			}
		}
	}
	return nil
}

func sqliteTableExists(ctx context.Context, tx *sql.Tx, schema, table string) bool {
	var exists int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM pragma_table_list WHERE schema=? AND type='table' AND name=?`, schema, table).Scan(&exists)
	return err == nil
}

// dataOnlyRestoreMinColumns are the columns each restored table must expose for
// the import to be meaningful and safe. workspace_id is the one that matters for
// isolation: the row filter selects on it, so a table without it would be copied
// with a NULL scope instead of being rejected.
var dataOnlyRestoreMinColumns = map[string][]string{
	"pipelines":       {"id", "workspace_id"},
	"pipeline_stages": {"id", "pipeline_id"},
	"companies":       {"id", "workspace_id"},
	"contacts":        {"id", "workspace_id"},
	"leads":           {"id", "workspace_id"},
	"deals":           {"id", "workspace_id"},
	"projects":        {"id", "workspace_id"},
	"tasks":           {"id", "workspace_id"},
	"notes":                 {"id", "workspace_id"},
	"activities":            {"id", "workspace_id"},
	"attachments":           {"id", "workspace_id"},
	"saved_views":           {"id", "workspace_id"},
	"calendar_events":       {"id", "workspace_id"},
	"email_templates":       {"id", "workspace_id"},
	"emails":                {"id", "workspace_id"},
	"workflows":             {"id", "workspace_id"},
	"workflow_executions":   {"id", "workspace_id"},
	"integration_sync_logs": {"id", "workspace_id"},
}

// validateImportShape checks the uploaded database's schema, not just the
// presence of tables. Table existence alone lets a crafted file through: the
// import then copies by column name, so a file whose tables lack workspace_id
// would import rows that cannot be scoped to the caller's workspace.
func validateImportShape(ctx context.Context, validateDB *sql.DB) error {
	for table, required := range dataOnlyRestoreMinColumns {
		var present int
		if err := validateDB.QueryRowContext(ctx, `SELECT 1 FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&present); err != nil || present == 0 {
			// A table the backup simply does not contain is skipped by the
			// importer, so only the existence of every table is fatal.
			continue
		}
		columns, err := importTableColumns(ctx, validateDB, table)
		if err != nil {
			return fmt.Errorf("cannot read columns of table %s: %w", table, err)
		}
		have := make(map[string]bool, len(columns))
		for _, c := range columns {
			have[strings.ToLower(c)] = true
		}
		for _, want := range required {
			if !have[want] {
				return fmt.Errorf("table %s is missing required column %s", table, want)
			}
		}
	}
	return nil
}

// importTableColumns lists a table's columns on a pooled connection, which the
// ATTACH-path helpers cannot do because they take a *sql.Tx.
func importTableColumns(ctx context.Context, validateDB *sql.DB, table string) ([]string, error) {
	rows, err := validateDB.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", quoteSQLiteIdentifier(table)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		columns = append(columns, name)
	}
	return columns, rows.Err()
}

func sqliteTableColumns(ctx context.Context, tx *sql.Tx, schema, table string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA %s.table_info(%s)", quoteSQLiteIdentifier(schema), quoteSQLiteIdentifier(table)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns = append(columns, name)
	}
	return columns, rows.Err()
}

func quoteSQLiteIdentifier(identifier string) string {
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}
