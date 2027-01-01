// Package httpserver — REST handlers for mail connections, inbox and tracking.
package httpserver

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"crm.local/internal/jsonutil"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/service/mail"
)

// MailHandler wraps the mail service for HTTP.
type MailHandler struct {
	svc *mail.Service
	// syncMu/syncing keep at most one manual poll per workspace in flight, so a
	// client cannot spawn unbounded polling goroutines without blocking other tenants.
	syncMu       sync.Mutex
	syncing      map[string]bool
	cookieSecure bool
}

// SetCookieSecure marks the mail OAuth binding cookie Secure on HTTPS/non-local deployments.
func (h *MailHandler) SetCookieSecure(secure bool) { h.cookieSecure = secure }

// NewMailHandler returns a handler for mail endpoints.
func NewMailHandler(svc *mail.Service) *MailHandler { return &MailHandler{svc: svc} }

func (h *MailHandler) handleError(w http.ResponseWriter, err error) {
	if writeKnownServiceError(w, err) {
		return
	}
	msg := err.Error()
	switch {
	case msg == "not found":
		jsonutil.Error(w, http.StatusNotFound, "not_found", "not found")
	case strings.Contains(msg, "not supported for token refresh"):
		// A stored connection whose provider is no longer supported: the user can
		// act on this (reconnect with a supported provider), so it must reach them
		// rather than collapsing into a generic 500.
		jsonutil.Error(w, http.StatusBadRequest, "reconnect_required", msg)
	case strings.Contains(msg, "not configured") || strings.Contains(msg, "unknown provider") ||
		strings.Contains(msg, "required") || strings.Contains(msg, "invalid") || strings.Contains(msg, "missing") ||
		strings.Contains(msg, "blocked") || strings.Contains(msg, "port must be"):
		jsonutil.Error(w, http.StatusBadRequest, "validation_failed", msg)
	case strings.Contains(msg, "unauthorized") || strings.Contains(msg, "forbidden"):
		jsonutil.Error(w, http.StatusForbidden, "forbidden", msg)
	default:
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

// ---------- connections ----------

func (h *MailHandler) ListConnections(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	out, err := h.svc.ListConnections(r.Context(), getAuth(r))
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"items": out})
}

func (h *MailHandler) CreateConnection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var in mail.CreateConnectionInput
	if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	out, err := h.svc.CreateConnection(r.Context(), getAuth(r), in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusCreated, out)
}

// HandleConnection routes GET/PATCH/DELETE for one connection.
func (h *MailHandler) HandleConnection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		jsonutil.Error(w, http.StatusBadRequest, "missing_id", "id required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		out, err := h.svc.GetConnection(r.Context(), getAuth(r), id)
		if err != nil {
			h.handleError(w, err)
			return
		}
		jsonutil.Write(w, http.StatusOK, out)
	case http.MethodPatch:
		var in mail.UpdateConnectionInput
		if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
			jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
			return
		}
		out, err := h.svc.UpdateConnection(r.Context(), getAuth(r), id, in)
		if err != nil {
			h.handleError(w, err)
			return
		}
		jsonutil.Write(w, http.StatusOK, out)
	case http.MethodDelete:
		if err := h.svc.DeleteConnection(r.Context(), getAuth(r), id); err != nil {
			h.handleError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *MailHandler) TestConnection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	id := r.PathValue("id")
	if err := h.svc.TestConnection(r.Context(), getAuth(r), id); err != nil {
		h.handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SyncNow triggers an immediate poll of enabled connections in the caller's workspace.
func (h *MailHandler) SyncNow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "emails:send"); err != nil {
		h.handleError(w, err)
		return
	}
	// Single-flight: without this, one caller looping this endpoint spawns an
	// unbounded number of detached goroutines all polling the same mailboxes.
	if !h.beginSync(actor.WorkspaceID) {
		jsonutil.Error(w, http.StatusConflict, "sync_in_progress", "a sync is already running")
		return
	}
	// Run tracked by mail.Service so graceful shutdown cancels and waits before closing SQLite.
	h.svc.TriggerWorkspaceSync(actor.WorkspaceID, func() {
		h.endSync(actor.WorkspaceID)
	})
	jsonutil.Write(w, http.StatusOK, map[string]any{"ok": true, "actor": actor.ActorID})
}

// beginSync/endSync enforce one in-flight poll per workspace, mirroring the MCP tool's guard.
func (h *MailHandler) beginSync(workspaceID string) bool {
	h.syncMu.Lock()
	defer h.syncMu.Unlock()
	if h.syncing == nil {
		h.syncing = make(map[string]bool)
	}
	if h.syncing[workspaceID] {
		return false
	}
	h.syncing[workspaceID] = true
	return true
}

func (h *MailHandler) endSync(workspaceID string) {
	h.syncMu.Lock()
	defer h.syncMu.Unlock()
	delete(h.syncing, workspaceID)
}

// ---------- inbox ----------

func (h *MailHandler) ListInbound(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	q := r.URL.Query()
	opts := repository.InboundListOptions{
		ConnectionID: q.Get("connection_id"),
		Query:        q.Get("q"),
		RelatedType:  q.Get("related_type"),
		RelatedID:    q.Get("related_id"),
	}
	if v := q.Get("is_read"); v != "" {
		b := v == "1" || v == "true"
		opts.IsRead = &b
	}
	if v := q.Get("is_archived"); v != "" {
		b := v == "1" || v == "true"
		opts.IsArchived = &b
	}
	if v := q.Get("has_media"); v == "1" || v == "true" {
		opts.HasMedia = true
	}
	var ok bool
	if opts.Limit, opts.Offset, ok = parseLimitOffset(w, r); !ok {
		return
	}
	page, err := h.svc.ListInbound(r.Context(), getAuth(r), opts)
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusOK, page)
}

// HandleInbound routes GET/PATCH for one inbound message.
func (h *MailHandler) HandleInbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		jsonutil.Error(w, http.StatusBadRequest, "missing_id", "id required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		out, err := h.svc.GetInbound(r.Context(), getAuth(r), id)
		if err != nil {
			h.handleError(w, err)
			return
		}
		jsonutil.Write(w, http.StatusOK, out)
	case http.MethodPatch:
		var in mail.UpdateInboundFlagsInput
		if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
			jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
			return
		}
		out, err := h.svc.UpdateInboundFlags(r.Context(), getAuth(r), id, in)
		if err != nil {
			h.handleError(w, err)
			return
		}
		jsonutil.Write(w, http.StatusOK, out)
	default:
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

// ---------- tracking (public, token-authenticated) ----------

// pixel is a 1x1 transparent GIF.
var pixelGIF = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
	0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00, 0x00,
	0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02, 0x44,
	0x01, 0x00, 0x3b,
}

// TrackOpen handles GET /t/o/{token}.gif — records an open and returns the pixel.
func (h *MailHandler) TrackOpen(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(r.PathValue("token"), ".gif")
	if token == "" {
		http.NotFound(w, r)
		return
	}
	_ = h.svc.RecordEvent(r.Context(), token, "open", "", clientIP(r), r.UserAgent())
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, private")
	w.Header().Set("Pragma", "no-cache")
	_, _ = w.Write(pixelGIF)
}

// TrackClick handles GET /t/c/{token}?u=<target> — records a click and redirects.
func (h *MailHandler) TrackClick(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	target := r.URL.Query().Get("u")
	lowerTarget := strings.ToLower(target)
	if target == "" || !(strings.HasPrefix(lowerTarget, "http://") || strings.HasPrefix(lowerTarget, "https://")) {
		http.Error(w, "bad target", http.StatusBadRequest)
		return
	}
	if err := h.svc.RecordEvent(r.Context(), token, "click", target, clientIP(r), r.UserAgent()); err != nil {
		// Recording fails for an unknown token or a target that was not a link
		// in this email; either way do not redirect, so the endpoint cannot be
		// used as an open redirector on a trusted domain.
		http.Error(w, "unknown tracking link", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// TrackingStats handles GET /api/v1/emails/{id}/tracking (protected).
func (h *MailHandler) TrackingStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	id := r.PathValue("id")
	t, events, err := h.svc.GetTracking(r.Context(), getAuth(r), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"tracking": t, "events": events})
}

// ---------- OAuth "connect" flow (HubSpot/Salesforce style) ----------

// ListOAuthProviders returns which mail providers are configured for the caller's workspace.
func (h *MailHandler) ListOAuthProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	out, err := h.svc.ListProvidersForWorkspace(r.Context(), getAuth(r))
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"providers": out})
}

// GetOAuthConfig returns masked OAuth client configuration for a mail provider.
func (h *MailHandler) GetOAuthConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	out, err := h.svc.GetOAuthConfig(r.Context(), getAuth(r), r.URL.Query().Get("provider"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusOK, out)
}

// SaveOAuthConfig saves sealed workspace OAuth client ID/secret for a mail provider.
func (h *MailHandler) SaveOAuthConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var in struct {
		Provider     string `json:"provider"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	out, err := h.svc.SaveOAuthConfig(r.Context(), getAuth(r), in.Provider, in.ClientID, in.ClientSecret)
	if err != nil {
		h.handleError(w, err)
		return
	}
	jsonutil.Write(w, http.StatusOK, out)
}

// DeleteOAuthConfig removes saved workspace OAuth client credentials.
func (h *MailHandler) DeleteOAuthConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if err := h.svc.DeleteOAuthConfig(r.Context(), getAuth(r), r.URL.Query().Get("provider")); err != nil {
		h.handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// StartOAuthHandoff consumes a single-use MCP handoff token in an authenticated
// browser session, binds the mail_oauth_state cookie, and redirects to the provider.
func (h *MailHandler) StartOAuthHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		h.handleError(w, err)
		return
	}
	provider, err := h.svc.ConsumeConnectHandoff(actor.WorkspaceID, r.URL.Query().Get("token"))
	if err != nil {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape("Invalid or expired OAuth handoff link"), http.StatusFound)
		return
	}
	authURL, err := h.svc.BeginConnect(r.Context(), actor, provider)
	if err != nil {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape(safeMailOAuthError(err)), http.StatusFound)
		return
	}
	if parsed, perr := url.Parse(authURL); perr == nil {
		if st := parsed.Query().Get("state"); st != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     "mail_oauth_state",
				Value:    st,
				Path:     "/api/v1/mail/oauth/callback",
				MaxAge:   600,
				HttpOnly: true,
				Secure:   h.cookieSecure || r.TLS != nil,
				SameSite: http.SameSiteLaxMode,
			})
		}
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// BeginOAuthConnect starts the connect flow: returns the provider's authorization URL.
// The SPA opens it in a popup/new tab; the provider redirects to /api/v1/mail/oauth/callback.
func (h *MailHandler) BeginOAuthConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		h.handleError(w, err)
		return
	}
	var in struct {
		Provider string `json:"provider"`
	}
	if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	authURL, err := h.svc.BeginConnect(r.Context(), actor, in.Provider)
	if err != nil {
		h.handleError(w, err)
		return
	}
	if parsed, perr := url.Parse(authURL); perr == nil {
		if st := parsed.Query().Get("state"); st != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     "mail_oauth_state",
				Value:    st,
				Path:     "/api/v1/mail/oauth/callback",
				MaxAge:   600,
				HttpOnly: true,
				Secure:   h.cookieSecure || r.TLS != nil,
				SameSite: http.SameSiteLaxMode,
			})
		}
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"authorization_url": authURL, "provider": in.Provider})
}

// OAuthCallback handles the provider redirect (NoAuth route; state row + browser cookie guard CSRF).
// On success it creates the connection and redirects back to the SPA inbox with a flag.
func (h *MailHandler) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	bindCookie, bindErr := r.Cookie("mail_oauth_state")
	http.SetCookie(w, &http.Cookie{
		Name:     "mail_oauth_state",
		Value:    "",
		Path:     "/api/v1/mail/oauth/callback",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure || r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape(safeProviderOAuthError(e)), http.StatusFound)
		return
	}
	code, state := q.Get("code"), q.Get("state")
	if code == "" || state == "" {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape("missing code/state"), http.StatusFound)
		return
	}
	if bindErr != nil || bindCookie.Value == "" || len(bindCookie.Value) != len(state) ||
		subtle.ConstantTimeCompare([]byte(bindCookie.Value), []byte(state)) != 1 {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape("Invalid or expired OAuth state"), http.StatusFound)
		return
	}
	// The state row is bound to the workspace and provider that started the flow.
	// We need both to complete; look them up from the state row itself (public
	// route). Google redirects back with only code and state, so the provider
	// cannot be read from the query string.
	wsID, userID, provider, err := h.svc.ResolveState(r.Context(), state)
	if err != nil {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape(safeMailOAuthError(err)), http.StatusFound)
		return
	}
	conn, err := h.svc.CompleteConnect(r.Context(), wsID, userID, provider, state, code)
	if err != nil {
		http.Redirect(w, r, "/inbox?mail_error="+url.QueryEscape(safeMailOAuthError(err)), http.StatusFound)
		return
	}
	http.Redirect(w, r, "/inbox?mail_connected="+url.QueryEscape(conn.Name), http.StatusFound)
}

func safeProviderOAuthError(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "access_denied":
		return "Authorization was cancelled"
	case "invalid_client", "unauthorized_client":
		return "Mail provider client configuration is invalid"
	case "temporarily_unavailable", "server_error":
		return "Mail provider is temporarily unavailable"
	default:
		return "Mail authorization failed"
	}
}

func safeMailOAuthError(err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "expired"):
		return "OAuth session expired; please try connecting again"
	case strings.Contains(msg, "not found") || strings.Contains(msg, "state"):
		return "Invalid or expired OAuth state"
	case strings.Contains(msg, "not configured") || strings.Contains(msg, "unknown provider"):
		return "Mail provider is not configured"
	case strings.Contains(msg, "email address"):
		return "Could not read your email address from the provider; ensure the Gmail API is enabled and reconnect"
	default:
		return "Mail authorization failed"
	}
}

// clientIP returns the caller's network identity for a public, unauthenticated
// tracking request. It uses only the socket peer address and ignores
// X-Forwarded-For: these endpoints are reachable by anyone, so honouring the
// header let any caller dictate the IP persisted on email-tracking events.
// This matches security.getClientIP and the login throttle's peerIP, which
// already ignore the header for the same reason.
//
// Consequence for proxied deployments: tracking events now record the proxy's
// address rather than the end client's. Recovering the real client IP requires an
// explicit trusted-proxy allowlist, which is a deployment configuration decision
// rather than something to infer from an unauthenticated request header.
func clientIP(r *http.Request) string {
	return remoteHost(r.RemoteAddr)
}

func remoteHost(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.Trim(remoteAddr, "[]")
	}
	return strings.Trim(host, "[]")
}
