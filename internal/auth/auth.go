// Package auth implements owner bootstrap, password hashing, session cookies
// and CSRF protection. See PRD §10.1.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"crm.local/internal/db"
	"crm.local/internal/permissions"
	"crm.local/internal/uuid"
)

// SessionCookie settings.
type SessionCookie struct {
	Name     string
	HTTPOnly bool
	SameSite string
	Secure   bool
}

// Context key types to avoid collisions with built-in types
type contextKey string

const (
	contextKeyUserID      contextKey = "user_id"
	contextKeyWorkspaceID contextKey = "workspace_id"
)

// DefaultCookie returns the production cookie settings.
func DefaultCookie() SessionCookie {
	return SessionCookie{
		Name:     "crm_session",
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   os.Getenv("CRM_COOKIE_SECURE") == "1",
	}
}

// CookieName is the session cookie name.
const CookieName = "crm_session"

type SessionOptions struct {
	CookieName string
	Secure     bool
	SameSite   http.SameSite
	MaxAge     time.Duration
}

func DefaultSessionOptions() SessionOptions {
	return SessionOptions{CookieName: CookieName, Secure: DefaultCookie().Secure, SameSite: http.SameSiteLaxMode, MaxAge: 24 * time.Hour}
}

// OwnerScopes is the complete scope vocabulary for the single owner release.
func OwnerScopes() []string {
	return strings.Fields("search:read companies:read companies:write contacts:read contacts:write leads:read leads:write deals:read deals:write tasks:read tasks:write projects:read projects:write emails:read emails:write emails:send calendar:read calendar:write workflows:read workflows:write workflows:execute integrations:read integrations:write webhooks:read webhooks:write audit:read audit:write agents:read agents:write dashboard:read settings:read settings:write admin:read admin:write")
}

const actorContextKey contextKey = "authenticated_actor"

func WithAuth(ctx context.Context, actor permissions.AuthContext) context.Context {
	return context.WithValue(ctx, actorContextKey, actor)
}

func FromContext(ctx context.Context) permissions.AuthContext {
	actor, _ := ctx.Value(actorContextKey).(permissions.AuthContext)
	return actor
}

func sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Password hashing uses a modern algorithm. argon2id is preferred when
// available; scrypt is the fallback.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) (bool, error)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// OwnerBootstrap creates the first owner user and workspace. It is a no-op
// if an owner already exists, so it is safe to call on every startup.
func OwnerBootstrap(ctx context.Context, database *db.DB, email, password string) error {
	if database == nil {
		return errors.New("database is nil")
	}
	normalized := normalizeEmail(email)
	if normalized == "" {
		return errors.New("email is required")
	}
	if len(strings.TrimSpace(password)) < 8 || len(password) > 4096 {
		return errors.New("password must be between 8 and 4096 characters")
	}

	return database.Transaction(ctx, func(tx *sql.Tx) error {
		var existing int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&existing); err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}

		hash, err := HashArgon2(password)
		if err != nil {
			return err
		}

		wsID := uuid.New()
		now := time.Now().UTC().Format(time.RFC3339)
		_, err = tx.ExecContext(ctx,
			`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
			wsID, "Default Workspace", now)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, "UPDATE pipelines SET workspace_id = ? WHERE workspace_id = ?", wsID, "ws_default"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO users (id, workspace_id, email, password_hash, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			uuid.New(), wsID, normalized, hash, now, now)
		if err != nil {
			return err
		}

		return nil
	})
}

// LoginResult describes the outcome of a login attempt.
type LoginResult struct {
	Success   bool
	Token     string
	ExpiresAt time.Time
	Reason    string
}

// Login verifies credentials and issues a session token.
func Login(ctx context.Context, database *db.DB, email, password string) (LoginResult, error) {
	return LoginWithOptions(ctx, database, email, password, DefaultSessionOptions())
}

// constant dummy hash used to equalize LoginWithOptions timing when an account does not exist.
const dummyArgon2Hash = "$argon2id$v=19$m=65536,t=1,p=4$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func LoginWithOptions(ctx context.Context, database *db.DB, email, password string, options SessionOptions) (LoginResult, error) {
	var result LoginResult
	if len(password) > 4096 || options.MaxAge <= 0 {
		result.Reason = "invalid credentials"
		return result, nil
	}

	normalized := normalizeEmail(email)
	var hash string
	var userID string
	err := database.SQL().QueryRowContext(ctx,
		`SELECT id, password_hash FROM users WHERE LOWER(email) = ?`, normalized).Scan(&userID, &hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			_, _ = VerifyArgon2Context(ctx, dummyArgon2Hash, password)
			result.Reason = "invalid credentials"
			return result, nil
		}
		return result, fmt.Errorf("lookup user: %w", err)
	}

	ok, err := VerifyArgon2Context(ctx, hash, password)
	if err != nil {
		return result, fmt.Errorf("verify: %w", err)
	}
	if !ok {
		result.Reason = "invalid credentials"
		return result, nil
	}

	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return result, err
	}
	token := hex.EncodeToString(random[:])

	expiresAt := time.Now().UTC().Add(options.MaxAge)
	if _, err := database.SQL().ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return result, fmt.Errorf("clean expired sessions: %w", err)
	}
	_, err = database.SQL().ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		sessionHash(token), userID, expiresAt.Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return result, fmt.Errorf("create session: %w", err)
	}

	result.Success = true
	result.Token = token
	result.ExpiresAt = expiresAt
	return result, nil
}

// ValidateSession returns the user ID for a token, or an error.
func ValidateSession(ctx context.Context, database *db.DB, token string) (string, error) {
	var userID string
	var expiresAt string
	err := database.SQL().QueryRowContext(ctx,
		`SELECT user_id, expires_at FROM sessions WHERE id = ?`, sessionHash(token)).Scan(&userID, &expiresAt)
	if err != nil {
		return "", errors.New("invalid session")
	}

	expiry, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return "", fmt.Errorf("parse expiry: %w", err)
	}
	if time.Now().UTC().After(expiry) {
		return "", errors.New("session expired")
	}

	return userID, nil
}

// Logout invalidates a session token.
func Logout(ctx context.Context, database *db.DB, token string) error {
	_, err := database.SQL().ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", sessionHash(token))
	return err
}

// RegisterResult describes the outcome of a registration attempt.
type RegisterResult struct {
	Success   bool
	Token     string
	ExpiresAt time.Time
	Reason    string
}

// Register creates a new account with its own isolated workspace and
// immediately logs the user in using DefaultSessionOptions().
func Register(ctx context.Context, database *db.DB, name, email, password string) (RegisterResult, error) {
	return RegisterWithOptions(ctx, database, name, email, password, DefaultSessionOptions())
}

// RegisterWithOptions creates a new account with its own isolated workspace and
// immediately logs the user in using options.MaxAge.
func RegisterWithOptions(ctx context.Context, database *db.DB, name, email, password string, options SessionOptions) (RegisterResult, error) {
	var result RegisterResult
	if database == nil {
		return result, errors.New("database is nil")
	}
	if options.MaxAge <= 0 {
		options = DefaultSessionOptions()
	}
	normalizedEmail := normalizeEmail(email)
	if normalizedEmail == "" {
		result.Reason = "email is required"
		return result, nil
	}
	if len(strings.TrimSpace(password)) < 8 {
		result.Reason = "password must be at least 8 characters"
		return result, nil
	}
	if len(password) > 4096 {
		result.Reason = "password must be at most 4096 characters"
		return result, nil
	}
	if !strings.Contains(normalizedEmail, "@") {
		result.Reason = "email looks invalid"
		return result, nil
	}

	hash, err := HashArgon2Context(ctx, password)
	if err != nil {
		return result, fmt.Errorf("hash: %w", err)
	}

	tx, err := database.SQL().BeginTx(ctx, nil)
	if err != nil {
		return result, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() // no-op if committed

	workspaceID := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339)

	// 1) Create workspace
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		workspaceID, strings.TrimSpace(name)+"'s Workspace", now); err != nil {
		return result, fmt.Errorf("create workspace: %w", err)
	}
	log.Printf("register: workspace created id=%s", workspaceID)

	// 2) Seed default pipeline + stages for this workspace
	pipelineID := "pipeline_default_" + workspaceID
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO pipelines (id, workspace_id, name, is_default, created_at, updated_at)
		 VALUES (?, ?, ?, 1, ?, ?)`,
		pipelineID, workspaceID, "Default Pipeline", now, now); err != nil {
		return result, fmt.Errorf("seed pipeline: %w", err)
	}
	log.Printf("register: pipeline created id=%s", pipelineID)
	stageIDs := []string{"discovery", "proposal", "negotiation", "won", "lost"}
	stageNames := []string{"Discovery", "Proposal", "Negotiation", "Won", "Lost"}
	stageProbs := []int{20, 50, 75, 100, 0}
	stageCats := []string{"open", "open", "open", "won", "lost"}
	for i := range stageIDs {
		stageID := "stage_" + stageIDs[i] + "_" + workspaceID
		pos := i + 1
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO pipeline_stages (id, pipeline_id, name, position, probability, category, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			stageID, pipelineID, stageNames[i], pos, stageProbs[i], stageCats[i], now); err != nil {
			return result, fmt.Errorf("seed stage %s: %w", stageIDs[i], err)
		}
	}

	// 3) Create user
	userID := uuid.New()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, workspace_id, email, display_name, password_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, workspaceID, normalizedEmail, strings.TrimSpace(name), hash, now, now); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			result.Reason = "an account with this email already exists"
			return result, nil
		}
		return result, fmt.Errorf("create user: %w", err)
	}

	// 4) Create session
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return result, err
	}
	token := hex.EncodeToString(random[:])
	expiresAt := time.Now().UTC().Add(options.MaxAge)
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM sessions WHERE expires_at <= ?", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return result, fmt.Errorf("clean sessions: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		sessionHash(token), userID, expiresAt.Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339)); err != nil {
		return result, fmt.Errorf("create session: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("commit: %w", err)
	}

	result.Success = true
	result.Token = token
	result.ExpiresAt = expiresAt
	return result, nil
}

// SessionMiddleware creates middleware that validates session cookies.
// Requests with an Authorization: Bearer header are passed through to allow
// token-based auth (API keys, OAuth JWT) to be handled by the endpoint.
func SessionMiddleware(db *db.DB, log *slog.Logger, configured ...SessionOptions) func(http.Handler) http.Handler {
	options := DefaultSessionOptions()
	if len(configured) > 0 {
		options = configured[0]
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only MCP endpoints validate Bearer tokens or return RFC 9728 OAuth
			// discovery challenges themselves; all other REST routes must establish
			// a verified user session cookie.
			isMCPEndpoint := r.URL.Path == "/mcp" || r.URL.Path == "/api/v1/mcp"
			if isMCPEndpoint {
				if authHeader := r.Header.Get("Authorization"); authHeader != "" && strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
					next.ServeHTTP(w, r)
					return
				}
			}

			cookie, err := r.Cookie(options.CookieName)
			if err != nil {
				if isMCPEndpoint {
					next.ServeHTTP(w, r)
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			userID, err := ValidateSession(r.Context(), db, cookie.Value)
			if err != nil {
				if isMCPEndpoint {
					// Let handleMCP issue the RFC 9728 WWW-Authenticate 401 challenge.
					next.ServeHTTP(w, r)
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			// Fetch workspace_id from users table
			var workspaceID string
			err = db.SQL().QueryRowContext(r.Context(),
				`SELECT workspace_id FROM users WHERE id = ?`, userID).Scan(&workspaceID)
			if err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), contextKeyUserID, userID)
			ctx = context.WithValue(ctx, contextKeyWorkspaceID, workspaceID)
			ctx = WithAuth(ctx, permissions.AuthContext{ActorType: "user", ActorID: userID, WorkspaceID: workspaceID, Scopes: OwnerScopes()})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetAuth extracts auth context from request.
func GetAuth(r *http.Request) permissions.AuthContext {
	if actor := FromContext(r.Context()); actor.ActorID != "" {
		return actor
	}
	if ctx := r.Context(); ctx != nil {
		if userID, ok := ctx.Value(contextKeyUserID).(string); ok {
			var workspaceID string
			if wsID, ok := ctx.Value(contextKeyWorkspaceID).(string); ok {
				workspaceID = wsID
			} else {
				return permissions.AuthContext{}
			}
			return permissions.AuthContext{
				ActorType:   "user",
				ActorID:     userID,
				WorkspaceID: workspaceID,
				Scopes:      OwnerScopes(),
			}
		}
	}
	return permissions.AuthContext{}
}
