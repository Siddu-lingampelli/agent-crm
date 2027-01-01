package httpserver

import (
	"bytes"
	"crm.local/internal/auth"
	"crm.local/internal/db"
	"crm.local/internal/jsonutil"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/security"
	"crm.local/internal/service/oauth"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type pendingConsent struct {
	input     oauth.AuthorizeInput
	expiresAt time.Time
}

type OAuthHandler struct {
	svc               *oauth.Service
	db                *db.DB
	sessionCookieName string
	cookieSecure      bool
	throttle          *credentialThrottle
	trustedProxies    []string
	consentMu         sync.Mutex
	consents          map[string]pendingConsent
}

func NewOAuthHandler(svc *oauth.Service, database *db.DB) *OAuthHandler {
	return &OAuthHandler{svc: svc, db: database, sessionCookieName: auth.CookieName, throttle: newLoginThrottle(), consents: map[string]pendingConsent{}}
}

func (h *OAuthHandler) saveConsent(token string, in oauth.AuthorizeInput) {
	now := time.Now()
	h.consentMu.Lock()
	defer h.consentMu.Unlock()
	if h.consents == nil {
		h.consents = map[string]pendingConsent{}
	}
	for k, v := range h.consents {
		if now.After(v.expiresAt) {
			delete(h.consents, k)
		}
	}
	if len(h.consents) >= 1024 {
		// Evict oldest-expiring entry so memory stays bounded.
		var oldestKey string
		var oldestExp time.Time
		for k, v := range h.consents {
			if oldestKey == "" || v.expiresAt.Before(oldestExp) {
				oldestKey, oldestExp = k, v.expiresAt
			}
		}
		delete(h.consents, oldestKey)
	}
	h.consents[token] = pendingConsent{input: in, expiresAt: now.Add(10 * time.Minute)}
}

func (h *OAuthHandler) consumeConsent(token string) (oauth.AuthorizeInput, bool) {
	now := time.Now()
	h.consentMu.Lock()
	defer h.consentMu.Unlock()
	p, ok := h.consents[token]
	if !ok {
		return oauth.AuthorizeInput{}, false
	}
	delete(h.consents, token)
	if now.After(p.expiresAt) {
		return oauth.AuthorizeInput{}, false
	}
	return p.input, true
}

// SetTrustedProxies configures trusted proxies for token-endpoint throttling.
func (h *OAuthHandler) SetTrustedProxies(proxies []string) { h.trustedProxies = proxies }

// SetSessionCookieConfig configures the session cookie name and Secure flag
// used by the interactive OAuth consent endpoint.
func (h *OAuthHandler) SetSessionCookieConfig(name string, secure bool) {
	if strings.TrimSpace(name) != "" {
		h.sessionCookieName = strings.TrimSpace(name)
	}
	h.cookieSecure = secure
}

func writeJSON(w http.ResponseWriter, status int, v any) { jsonutil.Write(w, status, v) }

// oauthError writes an OAuth error response. It goes through jsonutil.Write so
// that code and description are JSON-escaped: building the body by string
// concatenation meant any future error that echoes caller input would become an
// injection, since providers and clients parse this body as JSON.
func oauthError(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, map[string]any{"error": code, "error_description": desc})
}

// WellKnownProtectedResource serves /.well-known/oauth-protected-resource (RFC 9728).
func (h *OAuthHandler) WellKnownProtectedResource(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, h.svc.ProtectedResourceMetadata())
}

// WellKnownAuthorizationServer serves /.well-known/oauth-authorization-server (RFC 8414).
func (h *OAuthHandler) WellKnownAuthorizationServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, h.svc.AuthorizationServerMetadata())
}

// Register handles POST /oauth/register — dynamic client registration (RFC 7591).
// Authenticated owner registrations stay bound to the owner's workspace and may
// request confidential credentials. Unauthenticated MCP connectors receive a
// rate-limited, capped public PKCE-only client whose workspace is bound only
// after an owner logs in and approves access on /oauth/authorize.
func (h *OAuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		oauthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := h.resolveSessionActor(r)
	isOwner := actor.ActorType == "user" && actor.ActorID != ""
	if !isOwner {
		ip := security.ClientIP(r, h.trustedProxies)
		if !h.throttle.allow("register", ip) {
			w.Header().Set("Retry-After", "1")
			oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many registration requests")
			return
		}
	}
	var in struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
		Scopes       []string `json:"scopes"`
		Scope        string   `json:"scope"`
		Confidential bool     `json:"confidential"`
	}
	if err := decodeDCRJSON(r, &in); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}
	in.ClientName = strings.TrimSpace(in.ClientName)
	if in.ClientName == "" {
		in.ClientName = "MCP client"
	}
	scopes := in.Scopes
	if len(scopes) == 0 && strings.TrimSpace(in.Scope) != "" {
		scopes = strings.Fields(in.Scope)
	}
	if !isOwner && len(scopes) > 0 {
		// Ignore standard OIDC/OAuth hint scopes sent by external MCP connectors;
		// admin:* and unknown custom scopes remain rejected by RegisterClient.
		filtered := make([]string, 0, len(scopes))
		for _, sc := range scopes {
			switch sc {
			case "openid", "profile", "email", "offline_access":
				continue
			default:
				filtered = append(filtered, sc)
			}
		}
		scopes = filtered
	}
	// default scopes: read-only CRM access
	if len(scopes) == 0 {
		scopes = []string{"search:read", "companies:read", "contacts:read", "leads:read", "tasks:read", "calendar:read"}
	}
	workspaceID := ""
	confidential := false
	if isOwner {
		workspaceID = actor.WorkspaceID
		confidential = in.Confidential
	}
	reg, err := h.svc.RegisterClient(r.Context(), oauth.RegisterClientInput{
		ClientName:   in.ClientName,
		RedirectURIs: in.RedirectURIs,
		Scopes:       scopes,
	}, workspaceID, confidential)
	if err != nil {
		if errors.Is(err, oauth.ErrTooManyClients) {
			oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", err.Error())
			return
		}
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, reg)
}

// decodeDCRJSON accepts standard RFC 7591 extension metadata fields (grant_types,
// response_types, token_endpoint_auth_method, client_uri, software_id, etc.)
// while keeping the body-size cap and single-JSON-value check from jsonutil.Decode.
func decodeDCRJSON(r *http.Request, v any) error {
	data, err := io.ReadAll(io.LimitReader(r.Body, jsonutil.MaxBodyBytes+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > jsonutil.MaxBodyBytes {
		return jsonutil.ErrTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("body must contain exactly one JSON value")
	}
	return nil
}

var oauthConsentTmpl = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Authorize client — TORQ</title>
<style>body{font-family:system-ui,-apple-system,sans-serif;background:#f4f4f4;color:#1c1c1c;margin:0;padding:24px;display:grid;min-height:100vh;place-items:center}
.card{max-width:460px;width:100%;background:#fff;border:1px solid rgba(28,28,28,.16);border-radius:6px;padding:28px}
h1{font-size:22px;margin:0 0 8px}p{font-size:14px;color:rgba(28,28,28,.7);line-height:1.5}
ul{margin:12px 0 20px;padding-left:18px;font-family:monospace;font-size:12px}
.actions{display:flex;gap:10px;margin-top:20px}
button{flex:1;height:42px;border-radius:4px;font-weight:600;font-size:13px;cursor:pointer;border:1px solid rgba(28,28,28,.2)}
.approve{background:#ff5a1f;border-color:#ff5a1f;color:#fff}.deny{background:#fff;color:#1c1c1c}</style></head>
<body><div class="card"><h1>Authorize {{.ClientName}}</h1>
<p>This client is requesting access to your TORQ workspace (redirecting to <code>{{.RedirectURI}}</code>):</p>
<ul>{{range .Scopes}}<li>{{.}}</li>{{else}}<li>No CRM scopes requested</li>{{end}}</ul>
<form method="POST" action="/oauth/authorize">
<input type="hidden" name="consent_token" value="{{.ConsentToken}}">
<input type="hidden" name="client_id" value="{{.ClientID}}">
<input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
<input type="hidden" name="response_type" value="{{.ResponseType}}">
<input type="hidden" name="scope" value="{{.Scope}}">
<input type="hidden" name="state" value="{{.State}}">
<input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
<input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}">
<div class="actions">
<button type="submit" name="decision" value="deny" class="deny">Deny</button>
<button type="submit" name="decision" value="approve" class="approve">Approve access</button>
</div></form></div></body></html>`))

func (h *OAuthHandler) resolveSessionActor(r *http.Request) permissions.AuthContext {
	actor := auth.GetAuth(r)
	if actor.ActorID != "" {
		return actor
	}
	cookieName := h.sessionCookieName
	if cookieName == "" {
		cookieName = auth.CookieName
	}
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return actor
	}
	userID, verr := auth.ValidateSession(r.Context(), h.db, c.Value)
	if verr != nil || userID == "" {
		return actor
	}
	var wsID string
	if qerr := h.db.SQL().QueryRowContext(r.Context(),
		`SELECT workspace_id FROM users WHERE id = ?`, userID).Scan(&wsID); qerr != nil {
		return actor
	}
	return permissions.AuthContext{ActorType: "user", ActorID: userID, WorkspaceID: wsID, Scopes: auth.OwnerScopes()}
}

// Authorize handles GET/POST /oauth/authorize — renders an explicit consent
// screen on GET and issues an authorization code only on CSRF-verified POST.
func (h *OAuthHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := h.resolveSessionActor(r)
	if actor.ActorType != "user" || actor.ActorID == "" {
		loginURL := "/login?next=" + url.QueryEscape(r.URL.RequestURI())
		http.Redirect(w, r, loginURL, http.StatusFound)
		return
	}

	if r.Method == http.MethodGet {
		q := r.URL.Query()
		in := oauth.AuthorizeInput{
			ClientID:            q.Get("client_id"),
			RedirectURI:         q.Get("redirect_uri"),
			ResponseType:        q.Get("response_type"),
			Scope:               q.Get("scope"),
			State:               q.Get("state"),
			CodeChallenge:       q.Get("code_challenge"),
			CodeChallengeMethod: q.Get("code_challenge_method"),
			WorkspaceID:         actor.WorkspaceID,
			UserID:              actor.ActorID,
		}
		client, granted, err := h.svc.ValidateAuthorize(r.Context(), in)
		if err != nil {
			oauthError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			oauthError(w, http.StatusInternalServerError, "server_error", "unable to initialize consent")
			return
		}
		consentToken := hex.EncodeToString(raw[:])
		h.saveConsent(consentToken, in)
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_consent",
			Value:    consentToken,
			Path:     "/oauth/authorize",
			MaxAge:   600,
			HttpOnly: true,
			Secure:   h.cookieSecure || r.TLS != nil,
			SameSite: http.SameSiteLaxMode,
		})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		// Chromium enforces form-action across 302 redirects after a form POST;
		// allow only 'self' plus the validated OAuth callback origin (no JS allowed).
		formAction := "'self'"
		if origin := redirectOrigin(in.RedirectURI); origin != "" {
			formAction += " " + origin
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action "+formAction)
		_ = oauthConsentTmpl.Execute(w, map[string]any{
			"ClientName":          client.Name,
			"Scopes":              granted,
			"ConsentToken":        consentToken,
			"ClientID":            in.ClientID,
			"RedirectURI":         in.RedirectURI,
			"ResponseType":        in.ResponseType,
			"Scope":               in.Scope,
			"State":               in.State,
			"CodeChallenge":       in.CodeChallenge,
			"CodeChallengeMethod": in.CodeChallengeMethod,
		})
		return
	}

	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "invalid form submission")
		return
	}
	consentCookie, err := r.Cookie("oauth_consent")
	formToken := r.PostForm.Get("consent_token")
	if err != nil || consentCookie.Value == "" || len(consentCookie.Value) != len(formToken) ||
		subtle.ConstantTimeCompare([]byte(consentCookie.Value), []byte(formToken)) != 1 {
		oauthError(w, http.StatusForbidden, "access_denied", "invalid or expired consent token")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_consent",
		Value:    "",
		Path:     "/oauth/authorize",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure || r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})

	in, ok := h.consumeConsent(consentCookie.Value)
	if !ok || in.WorkspaceID != actor.WorkspaceID || in.UserID != actor.ActorID {
		oauthError(w, http.StatusForbidden, "access_denied", "invalid or expired consent token")
		return
	}
	if r.PostForm.Get("decision") != "approve" {
		if _, _, err := h.svc.ValidateAuthorize(r.Context(), in); err != nil {
			oauthError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		sep := "?"
		if strings.Contains(in.RedirectURI, "?") {
			sep = "&"
		}
		denyURL := in.RedirectURI + sep + "error=access_denied"
		if in.State != "" {
			denyURL += "&state=" + url.QueryEscape(in.State)
		}
		http.Redirect(w, r, denyURL, http.StatusFound)
		return
	}

	redirect, err := h.svc.Authorize(r.Context(), in)
	if err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	http.Redirect(w, r, redirect, http.StatusFound)
}

func redirectOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	origin := u.Scheme + "://" + u.Host
	if strings.ContainsAny(origin, " ;,\r\n\"'") {
		return ""
	}
	return origin
}

// Token handles POST /oauth/token — authorization_code (PKCE) or refresh_token grants.
func (h *OAuthHandler) Token(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "bad form")
		return
	}
	// client auth: Authorization: Basic base64(client_id:client_secret) or form fields
	clientID, clientSecret := r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	if clientID == "" {
		if u, p, ok := r.BasicAuth(); ok {
			clientID, clientSecret = u, p
		}
	}
	ip := security.ClientIP(r, h.trustedProxies)
	throttleKey := "oauth"
	if len(clientID) <= 128 && strings.HasPrefix(clientID, "crm_client_") {
		throttleKey = "oauth:" + clientID
	}
	if !h.throttle.allow(throttleKey, ip) {
		w.Header().Set("Retry-After", "1")
		oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many token requests")
		return
	}
	resp, err := h.svc.Token(r.Context(), oauth.TokenInput{
		GrantType:    r.PostForm.Get("grant_type"),
		Code:         r.PostForm.Get("code"),
		RedirectURI:  r.PostForm.Get("redirect_uri"),
		ClientID:     clientID,
		ClientSecret: clientSecret,
		CodeVerifier: r.PostForm.Get("code_verifier"),
		RefreshToken: r.PostForm.Get("refresh_token"),
	})
	if err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_grant", err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, http.StatusOK, resp)
}

// Revoke handles POST /oauth/revoke (RFC 7009).
func (h *OAuthHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	_ = r.ParseForm()
	clientID, clientSecret := r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	if clientID == "" {
		if u, p, ok := r.BasicAuth(); ok {
			clientID, clientSecret = u, p
		}
	}
	ip := security.ClientIP(r, h.trustedProxies)
	if !h.throttle.allow("revoke:"+clientID, ip) {
		w.Header().Set("Retry-After", "1")
		oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many revoke requests")
		return
	}
	token := r.PostForm.Get("token")
	if token != "" {
		if err := h.svc.RevokeWithClientAuth(r.Context(), token, clientID, clientSecret); err != nil {
			oauthError(w, http.StatusUnauthorized, "invalid_client", "client authentication required")
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

// ListClients returns the OAuth clients registered in the caller's workspace.
func (h *OAuthHandler) ListClients(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "admin:read"); err != nil {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator")
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	out, err := h.svc.ListClients(r.Context(), actor.WorkspaceID, limit)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to list clients")
		return
	}
	if out == nil {
		out = []model.OAuthClient{}
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"items": out})
}

// DeleteClient removes an OAuth client registered in the caller's workspace.
func (h *OAuthHandler) DeleteClient(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "admin:write"); err != nil {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_request", "client id is required")
		return
	}
	deleted, err := h.svc.DeleteClient(r.Context(), actor.WorkspaceID, id)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to delete client")
		return
	}
	if !deleted {
		jsonutil.Error(w, http.StatusNotFound, "not_found", "OAuth client not found")
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"deleted": true})
}

// DeleteAccessToken revokes (or permanently deletes with ?action=delete) an access token in the caller's workspace.
func (h *OAuthHandler) DeleteAccessToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "admin:write"); err != nil {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator")
		return
	}
	hashPrefix := strings.TrimSpace(r.PathValue("hash"))
	if hashPrefix == "" {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_request", "token hash is required")
		return
	}
	hardDelete := strings.EqualFold(r.URL.Query().Get("action"), "delete")
	updated, err := h.svc.RevokeOrDeleteAccessToken(r.Context(), actor.WorkspaceID, hashPrefix, hardDelete)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to update access token")
		return
	}
	if !updated {
		jsonutil.Error(w, http.StatusNotFound, "not_found", "access token not found")
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"deleted": hardDelete, "revoked": true})
}

// ListAccessTokens returns issued access tokens for the caller's workspace.
// The raw token value is never exposed; only the hash prefix for identification.
func (h *OAuthHandler) ListAccessTokens(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if err := permissions.Authorize(actor, "admin:read"); err != nil {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "requires an administrator")
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	out, err := h.svc.ListAccessTokens(r.Context(), actor.WorkspaceID, limit)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to list access tokens")
		return
	}
	if out == nil {
		out = []model.OAuthAccessToken{}
	}
	// Never return the raw token hash — replace with a short prefix for display.
	for i := range out {
		out[i].TokenHash = prefix(out[i].TokenHash, 12)
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{"items": out})
}

func prefix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// BearerToken extracts a bearer token from the Authorization header.
func BearerToken(r *http.Request) string {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		// distinguish JWT (3 segments) from opaque API key
		if strings.Count(parts[1], ".") == 2 {
			return parts[1]
		}
		_ = base64.RawURLEncoding // keep import if unused paths change
		return parts[1]
	}
	return ""
}

// IsJWT reports whether a bearer token looks like a JWT.
func IsJWT(token string) bool { return strings.Count(token, ".") == 2 }

var _ = subtle.ConstantTimeCompare // reserved for future constant-time checks
var _ = auth.FromContext
