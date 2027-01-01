// Package httpserver — REST handlers for authentication.
package httpserver

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"crm.local/internal/auth"
	"crm.local/internal/db"
	"crm.local/internal/jsonutil"
	"crm.local/internal/model"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/uuid"
)

// loginThrottle throttles authentication attempts per identity (email) and per
// source IP, with a coarser global bucket behind both. The previous single
// process-wide limiter doubled as a brute-force defence and a self-DoS: one
// attacker could lock every legitimate user out of logging in.
//
// credentialThrottle is the same mechanism for other credential-returning
// endpoints (API-key reveal and rotate), so those get the same protection the
// password-change path already had.
type credentialThrottle struct {
	mu      sync.Mutex
	byPair  map[string]*trackedLimiter
	byIP    map[string]*trackedLimiter
	byEmail map[string]*trackedLimiter
	global  *rate.Limiter
	lastGC  time.Time
}

type trackedLimiter struct {
	limiter *rate.Limiter
	lastHit time.Time
}

// newLoginThrottle allows 1 attempt/second per (ip, email) and per IP with a burst
// of 5, 5/s (burst 15) per email across separate maps so forged keys cannot evict
// active IP or account buckets, plus 20/s globally.
func newLoginThrottle() *credentialThrottle {
	return &credentialThrottle{
		byPair:  map[string]*trackedLimiter{},
		byIP:    map[string]*trackedLimiter{},
		byEmail: map[string]*trackedLimiter{},
		global:  rate.NewLimiter(20, 40),
	}
}

const maxCredentialThrottleEntries = 10000

func (t *credentialThrottle) limiterIn(bucket map[string]*trackedLimiter, key string, rps float64, burst int) *rate.Limiter {
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.lastGC) > time.Minute || len(bucket) >= maxCredentialThrottleEntries {
		t.lastGC = now
		for k, v := range bucket {
			if now.Sub(v.lastHit) > 15*time.Minute {
				delete(bucket, k)
			}
		}
	}
	e, ok := bucket[key]
	if !ok && len(bucket) >= maxCredentialThrottleEntries {
		var oldestKey string
		var oldestHit time.Time
		for k, v := range bucket {
			if oldestKey == "" || v.lastHit.Before(oldestHit) {
				oldestKey, oldestHit = k, v.lastHit
			}
		}
		if oldestKey != "" {
			delete(bucket, oldestKey)
		}
	}
	if !ok || e.limiter == nil {
		limiter := rate.NewLimiter(rate.Limit(rps), burst)
		bucket[key] = &trackedLimiter{limiter: limiter, lastHit: now}
		return limiter
	}
	e.lastHit = now
	return e.limiter
}

// allow reports whether an attempt may proceed for this identity and peer IP.
// Check per-(ip, identity) and per-IP buckets before a higher per-identity cap
// and the global bucket so a single remote attacker cannot lock out a known email.
func (t *credentialThrottle) allow(identity, peerIP string) bool {
	normalized := strings.ToLower(strings.TrimSpace(identity))
	if !t.limiterIn(t.byPair, peerIP+"|"+normalized, 1, 5).Allow() {
		return false
	}
	if peerIP != "" && !t.limiterIn(t.byIP, peerIP, 1, 5).Allow() {
		return false
	}
	if !t.limiterIn(t.byEmail, normalized, 5, 15).Allow() {
		return false
	}
	return t.global.Allow()
}

// AuthHandler wraps the auth functions for HTTP.
type AuthHandler struct {
	db                *db.DB
	options           auth.SessionOptions
	throttle          *credentialThrottle
	allowRegistration bool
	trustedProxies    []string
	auditRepo         *repository.AdminRepository
	log               *slog.Logger
}

// NewAuthHandler returns a handler for auth endpoints.
func NewAuthHandler(database *db.DB, configured ...auth.SessionOptions) *AuthHandler {
	options := auth.DefaultSessionOptions()
	if len(configured) > 0 {
		options = configured[0]
	}
	return &AuthHandler{db: database, options: options, throttle: newLoginThrottle(), allowRegistration: true}
}

// SetAllowRegistration toggles public POST /api/v1/auth/register.
func (h *AuthHandler) SetAllowRegistration(allow bool) { h.allowRegistration = allow }

// SetTrustedProxies configures trusted proxy IPs/CIDRs for client IP resolution.
func (h *AuthHandler) SetTrustedProxies(proxies []string) { h.trustedProxies = proxies }

// SetAuditLogger wires audit persistence for authentication lifecycle events.
func (h *AuthHandler) SetAuditLogger(repo *repository.AdminRepository, logger *slog.Logger) {
	h.auditRepo = repo
	h.log = logger
}

func (h *AuthHandler) clientIP(r *http.Request) string {
	return security.ClientIP(r, h.trustedProxies)
}

func (h *AuthHandler) auditAuth(r *http.Request, workspaceID, actorID, action string) {
	if h.auditRepo == nil || workspaceID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
	defer cancel()
	actorType := "anonymous"
	if actorID != "" {
		actorType = "user"
	}
	event := &model.AuditLog{
		ID:           uuid.New(),
		WorkspaceID:  workspaceID,
		ActorType:    actorType,
		ActorID:      actorID,
		Action:       action,
		ResourceType: "auth",
		ResourceID:   actorID,
		OldValues:    "{}",
		NewValues:    "{}",
		IPAddress:    h.clientIP(r),
		UserAgent:    truncateUTF8(r.UserAgent(), 512),
		CreatedAt:    time.Now().UTC(),
	}
	if err := h.auditRepo.CreateAuditLog(ctx, event); err != nil && h.log != nil {
		h.log.Error("could not persist auth audit event", "error", err, "action", action)
	}
}

func (h *AuthHandler) lookupUserMeta(ctx context.Context, email string) (userID, workspaceID string) {
	_ = h.db.SQL().QueryRowContext(ctx,
		`SELECT id, workspace_id FROM users WHERE LOWER(email) = ? LIMIT 1`,
		strings.ToLower(strings.TrimSpace(email))).Scan(&userID, &workspaceID)
	return userID, workspaceID
}

// peerIP returns the direct peer address, never a forwarding header, which an
// attacker controls.
func peerIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}

	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}

	if !h.throttle.allow(in.Email, h.clientIP(r)) {
		w.Header().Set("Retry-After", "1")
		jsonutil.Error(w, http.StatusTooManyRequests, "rate_limited", "too many login attempts")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	result, err := auth.LoginWithOptions(r.Context(), h.db, in.Email, in.Password, h.options)
	if err != nil {
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	if !result.Success {
		if _, wsID := h.lookupUserMeta(r.Context(), in.Email); wsID != "" {
			h.auditAuth(r, wsID, "", "auth.login_failed")
		} else if h.log != nil {
			h.log.Warn("auth.login_failed", "reason", "unknown_user", "ip", h.clientIP(r))
		}
		jsonutil.Error(w, http.StatusUnauthorized, "unauthorized", result.Reason)
		return
	}
	if uid, wsID := h.lookupUserMeta(r.Context(), in.Email); wsID != "" {
		h.auditAuth(r, wsID, uid, "auth.login")
	}

	// Set session cookie
	cookie := &http.Cookie{
		Name:     h.options.CookieName,
		Value:    result.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: h.options.SameSite,
		Secure:   h.options.Secure || r.TLS != nil,
		Expires:  result.ExpiresAt,
	}
	http.SetCookie(w, cookie)

	// Session token stays strictly in the HttpOnly cookie.
	jsonutil.Write(w, http.StatusOK, map[string]any{
		"success":    true,
		"expires_at": result.ExpiresAt,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}

	cookie, err := r.Cookie(h.options.CookieName)
	if err == nil {
		if uid, verr := auth.ValidateSession(r.Context(), h.db, cookie.Value); verr == nil && uid != "" {
			var wsID string
			if qerr := h.db.SQL().QueryRowContext(r.Context(), `SELECT workspace_id FROM users WHERE id=?`, uid).Scan(&wsID); qerr == nil {
				h.auditAuth(r, wsID, uid, "auth.logout")
			}
		}
		if err := auth.Logout(r.Context(), h.db, cookie.Value); err != nil {
			jsonutil.Error(w, http.StatusInternalServerError, "logout_failed", "could not invalidate session")
			return
		}
	}

	// Clear session cookie
	clearCookie := &http.Cookie{
		Name:     h.options.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: h.options.SameSite,
		Secure:   h.options.Secure || r.TLS != nil,
		MaxAge:   -1,
	}
	http.SetCookie(w, clearCookie)

	jsonutil.Write(w, http.StatusOK, map[string]any{"success": true})
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.allowRegistration {
		jsonutil.Error(w, http.StatusForbidden, "registration_disabled", "self-registration is disabled on this server")
		return
	}

	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := jsonutil.Decode(r, jsonutil.MaxBodyBytes, &in); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}

	if !h.throttle.allow(in.Email, h.clientIP(r)) {
		w.Header().Set("Retry-After", "1")
		jsonutil.Error(w, http.StatusTooManyRequests, "rate_limited", "too many registration attempts")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	result, err := auth.RegisterWithOptions(r.Context(), h.db, in.Name, in.Email, in.Password, h.options)
	if err != nil {
		log.Printf("register error: %v", err)
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "registration failed")
		return
	}
	if !result.Success {
		jsonutil.Error(w, http.StatusBadRequest, "registration_failed", result.Reason)
		return
	}
	if uid, wsID := h.lookupUserMeta(r.Context(), in.Email); wsID != "" {
		h.auditAuth(r, wsID, uid, "auth.register")
	}

	// Set session cookie (same as login)
	cookie := &http.Cookie{
		Name:     h.options.CookieName,
		Value:    result.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: h.options.SameSite,
		Secure:   h.options.Secure || r.TLS != nil,
		Expires:  result.ExpiresAt,
	}
	http.SetCookie(w, cookie)

	jsonutil.Write(w, http.StatusCreated, map[string]any{
		"success":    true,
		"expires_at": result.ExpiresAt,
	})
}
