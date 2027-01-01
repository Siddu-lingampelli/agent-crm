package mail

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/security"
	"crm.local/internal/uuid"
)

// OAuthSettingsCategory stores workspace-level sealed OAuth mail client credentials.
const OAuthSettingsCategory = "mail_oauth"

// OAuthAppConfig is the safe, secret-redacted OAuth client configuration returned to the UI.
type OAuthAppConfig struct {
	Provider            string `json:"provider"`
	ClientID            string `json:"client_id"`
	HasClientSecret     bool   `json:"has_client_secret"`
	Source              string `json:"source"` // workspace | env | none
	Configured          bool   `json:"configured"`
	RedirectURI         string `json:"redirect_uri"`
	PublicURLConfigured bool   `json:"public_url_configured"`
}

// ProviderSummary is the public provider status used by the Inbox connect picker.
type ProviderSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
}

type storedOAuthApp struct {
	ClientID           string `json:"client_id"`
	ClientSecretSealed string `json:"client_secret_sealed"`
}

// Provider describes a supported OAuth mail provider.
type Provider struct {
	ID               string // google
	Name             string // Google
	AuthEndpoint     string
	TokenEndpoint    string
	UserInfoEndpoint string // optional override (tests)
	IMAPHost         string
	IMAPPort         int
	Scopes           []string
	ClientID         string // from env CRM_MAIL_OAUTH_<ID>_CLIENT_ID
	ClientSecret     string // from env CRM_MAIL_OAUTH_<ID>_CLIENT_SECRET
	Configured       bool
}

// providerList is the mutable provider registry (overridable in tests).
var providerList = []Provider{
	{
		ID:            "google",
		Name:          "Google (Gmail)",
		AuthEndpoint:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenEndpoint: "https://oauth2.googleapis.com/token",
		IMAPHost:      "imap.gmail.com",
		IMAPPort:      993,
		Scopes:        []string{"https://mail.google.com/", "openid", "email"},
	},
}

// Providers returns the OAuth mail providers with env configuration applied.
func Providers() []Provider {
	out := make([]Provider, len(providerList))
	copy(out, providerList)
	for i := range out {
		if out[i].ClientID == "" {
			out[i].ClientID = envOr("CRM_MAIL_OAUTH_" + strings.ToUpper(out[i].ID) + "_CLIENT_ID")
		}
		if out[i].ClientSecret == "" {
			out[i].ClientSecret = envOr("CRM_MAIL_OAUTH_" + strings.ToUpper(out[i].ID) + "_CLIENT_SECRET")
		}
	}
	return out
}

func envOr(key string) string { return strings.TrimSpace(os.Getenv(key)) }

// ProviderByID returns a provider by id, with Configured set from env.
func ProviderByID(id string) (Provider, bool) {
	for _, p := range Providers() {
		p.Configured = p.ClientID != "" && p.ClientSecret != ""
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// SetProvidersForTest replaces the provider registry (tests only).
func SetProvidersForTest(ps []Provider) func() {
	old := providerList
	providerList = ps
	return func() { providerList = old }
}

func (s *Service) loadStoredOAuthApp(ctx context.Context, workspaceID, providerID string) (*storedOAuthApp, error) {
	if s.settings == nil || strings.TrimSpace(workspaceID) == "" {
		return nil, nil
	}
	setting, err := s.settings.GetSetting(ctx, workspaceID, OAuthSettingsCategory, providerID)
	if err != nil || setting == nil || strings.TrimSpace(setting.Value) == "" {
		return nil, err
	}
	var stored storedOAuthApp
	if err := json.Unmarshal([]byte(setting.Value), &stored); err != nil {
		return nil, fmt.Errorf("invalid stored oauth settings for %q: %w", providerID, err)
	}
	return &stored, nil
}

// resolveProvider resolves provider config, preferring workspace-saved sealed credentials over env vars.
func (s *Service) resolveProvider(ctx context.Context, workspaceID, providerID string) (Provider, string, bool) {
	p, ok := ProviderByID(providerID)
	if !ok {
		return Provider{}, "none", false
	}
	source := "none"
	if p.ClientID != "" && p.ClientSecret != "" {
		source = "env"
	}
	stored, err := s.loadStoredOAuthApp(ctx, workspaceID, providerID)
	if err != nil {
		if s.log != nil {
			s.log.Warn("failed to load workspace mail oauth config", "provider", providerID, "error", err)
		}
		return p, source, true
	}
	if stored != nil && strings.TrimSpace(stored.ClientID) != "" && strings.TrimSpace(stored.ClientSecretSealed) != "" {
		secret, unsealErr := security.UnsealCredentials(stored.ClientSecretSealed, s.cfg.EncryptionKey)
		if unsealErr != nil {
			if s.log != nil {
				s.log.Warn("failed to unseal workspace mail oauth client secret", "provider", providerID, "error", unsealErr)
			}
			return p, source, true
		}
		p.ClientID = strings.TrimSpace(stored.ClientID)
		p.ClientSecret = strings.TrimSpace(secret)
		p.Configured = p.ClientID != "" && p.ClientSecret != ""
		if p.Configured {
			return p, "workspace", true
		}
	}
	return p, source, true
}

// ListProvidersForWorkspace returns supported OAuth mail providers with workspace/env readiness.
func (s *Service) ListProvidersForWorkspace(ctx context.Context, actor permissions.AuthContext) ([]ProviderSummary, error) {
	if _, err := s.ListConnections(ctx, actor); err != nil {
		return nil, err
	}
	out := make([]ProviderSummary, 0, len(providerList))
	for _, base := range providerList {
		p, _, _ := s.resolveProvider(ctx, actor.WorkspaceID, base.ID)
		out = append(out, ProviderSummary{ID: p.ID, Name: p.Name, Configured: p.Configured})
	}
	return out, nil
}

// GetOAuthConfig returns the masked OAuth client configuration for a workspace.
func (s *Service) GetOAuthConfig(ctx context.Context, actor permissions.AuthContext, providerID string) (*OAuthAppConfig, error) {
	if err := permissions.Authorize(actor, "integrations:read"); err != nil {
		return nil, err
	}
	providerID = strings.ToLower(strings.TrimSpace(providerID))
	if providerID == "" {
		providerID = "google"
	}
	p, source, ok := s.resolveProvider(ctx, actor.WorkspaceID, providerID)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", providerID)
	}
	publicConfigured := strings.TrimSpace(s.cfg.TrackingBaseURL) != ""
	redirectURI := ""
	if publicConfigured {
		redirectURI = s.RedirectURI()
	}
	return &OAuthAppConfig{
		Provider:            p.ID,
		ClientID:            p.ClientID,
		HasClientSecret:     p.ClientSecret != "",
		Source:              source,
		Configured:          p.Configured,
		RedirectURI:         redirectURI,
		PublicURLConfigured: publicConfigured,
	}, nil
}

// SaveOAuthConfig seals and persists a workspace's OAuth client credentials.
// Leaving clientSecret blank preserves the already-saved workspace secret.
func (s *Service) SaveOAuthConfig(ctx context.Context, actor permissions.AuthContext, providerID, clientID, clientSecret string) (*OAuthAppConfig, error) {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return nil, err
	}
	if s.settings == nil {
		return nil, fmt.Errorf("workspace settings storage is not configured")
	}
	providerID = strings.ToLower(strings.TrimSpace(providerID))
	if providerID == "" {
		providerID = "google"
	}
	if _, ok := ProviderByID(providerID); !ok {
		return nil, fmt.Errorf("unknown provider %q", providerID)
	}
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	if clientID == "" {
		return nil, fmt.Errorf("client_id is required")
	}
	if strings.ContainsAny(clientID, " \t\r\n") || strings.ContainsAny(clientSecret, " \t\r\n") {
		return nil, fmt.Errorf("invalid OAuth credentials: must not contain whitespace")
	}

	existing, err := s.settings.GetSetting(ctx, actor.WorkspaceID, OAuthSettingsCategory, providerID)
	if err != nil {
		return nil, err
	}
	var sealed string
	if clientSecret != "" {
		if strings.TrimSpace(s.cfg.EncryptionKey) == "" {
			return nil, fmt.Errorf("CRM_ENCRYPTION_KEY is required to store OAuth client secrets")
		}
		sealed, err = security.SealCredentials(clientSecret, s.cfg.EncryptionKey)
		if err != nil {
			return nil, fmt.Errorf("seal oauth client secret: %w", err)
		}
	} else if existing != nil {
		var prev storedOAuthApp
		if json.Unmarshal([]byte(existing.Value), &prev) == nil && strings.TrimSpace(prev.ClientSecretSealed) != "" {
			sealed = prev.ClientSecretSealed
		}
	}
	if sealed == "" {
		return nil, fmt.Errorf("client_secret is required")
	}

	encoded, err := json.Marshal(storedOAuthApp{
		ClientID:           clientID,
		ClientSecretSealed: sealed,
	})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if existing == nil {
		if err := s.settings.CreateSetting(ctx, &model.Setting{
			ID:          uuid.New(),
			WorkspaceID: actor.WorkspaceID,
			Category:    OAuthSettingsCategory,
			Key:         providerID,
			Value:       string(encoded),
			Description: "Sealed mail OAuth client credentials",
			CreatedAt:   now,
			UpdatedAt:   now,
		}); err != nil {
			return nil, err
		}
	} else {
		existing.Value = string(encoded)
		existing.UpdatedAt = now
		if err := s.settings.UpdateSetting(ctx, existing); err != nil {
			return nil, err
		}
	}
	return s.GetOAuthConfig(ctx, actor, providerID)
}

// DeleteOAuthConfig removes saved workspace OAuth credentials (env fallback remains if set).
func (s *Service) DeleteOAuthConfig(ctx context.Context, actor permissions.AuthContext, providerID string) error {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return err
	}
	if s.settings == nil {
		return fmt.Errorf("workspace settings storage is not configured")
	}
	providerID = strings.ToLower(strings.TrimSpace(providerID))
	if providerID == "" {
		providerID = "google"
	}
	if _, ok := ProviderByID(providerID); !ok {
		return fmt.Errorf("unknown provider %q", providerID)
	}
	return s.settings.DeleteSetting(ctx, actor.WorkspaceID, OAuthSettingsCategory, providerID)
}

// RedirectBaseURL is where the provider sends the user back: <CRM_PUBLIC_URL>/mail/oauth/callback.
func (s *Service) RedirectURI() string {
	base := strings.TrimRight(s.cfg.TrackingBaseURL, "/")
	return base + "/api/v1/mail/oauth/callback"
}

// BeginConnectHandoff creates a short-lived single-use CRM handoff URL for MCP clients
// so the browser visits /api/v1/mail/oauth/start to receive the mail_oauth_state cookie
// before redirecting to the provider.
func (s *Service) BeginConnectHandoff(ctx context.Context, actor permissions.AuthContext, providerID string) (string, error) {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return "", err
	}
	base := strings.TrimRight(strings.TrimSpace(s.cfg.TrackingBaseURL), "/")
	if base == "" {
		return "", fmt.Errorf("CRM_PUBLIC_URL must be configured before connecting OAuth mail")
	}
	providerID = strings.ToLower(strings.TrimSpace(providerID))
	if providerID == "" {
		providerID = "google"
	}
	p, _, ok := s.resolveProvider(ctx, actor.WorkspaceID, providerID)
	if !ok {
		return "", fmt.Errorf("unknown provider %q", providerID)
	}
	if !p.Configured {
		return "", fmt.Errorf("provider %q is not configured (add Client ID & Secret in Settings or set CRM_MAIL_OAUTH_%s_CLIENT_ID/SECRET)", providerID, strings.ToUpper(providerID))
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	s.mu.Lock()
	if s.handoffs == nil {
		s.handoffs = map[string]oauthHandoff{}
	}
	now := time.Now()
	for k, v := range s.handoffs {
		if now.After(v.expiresAt) {
			delete(s.handoffs, k)
		}
	}
	if len(s.handoffs) >= 1000 {
		s.mu.Unlock()
		return "", fmt.Errorf("too many pending OAuth handoffs; try again shortly")
	}
	s.handoffs[token] = oauthHandoff{
		workspaceID: actor.WorkspaceID,
		userID:      actor.ActorID,
		provider:    p.ID,
		expiresAt:   now.Add(10 * time.Minute),
	}
	s.mu.Unlock()
	return base + "/api/v1/mail/oauth/start?token=" + url.QueryEscape(token), nil
}

// ConsumeConnectHandoff validates and consumes a single-use MCP handoff token
// belonging to the authenticated caller's workspace.
func (s *Service) ConsumeConnectHandoff(workspaceID, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", fmt.Errorf("invalid or expired handoff token")
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.handoffs[token]
	if !ok || now.After(entry.expiresAt) || entry.workspaceID != workspaceID {
		delete(s.handoffs, token)
		return "", fmt.Errorf("invalid or expired handoff token")
	}
	delete(s.handoffs, token)
	return entry.provider, nil
}

// BeginConnect creates a single-use state row with PKCE S256 and returns the provider's authorization URL.
func (s *Service) BeginConnect(ctx context.Context, actor permissions.AuthContext, providerID string) (string, error) {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return "", err
	}
	return s.beginConnectAuthorized(ctx, actor.WorkspaceID, actor.ActorID, providerID)
}

func (s *Service) beginConnectAuthorized(ctx context.Context, workspaceID, userID, providerID string) (string, error) {
	if strings.TrimSpace(s.cfg.TrackingBaseURL) == "" {
		return "", fmt.Errorf("CRM_PUBLIC_URL must be configured before connecting OAuth mail")
	}
	p, _, ok := s.resolveProvider(ctx, workspaceID, providerID)
	if !ok {
		return "", fmt.Errorf("unknown provider %q", providerID)
	}
	if !p.Configured {
		return "", fmt.Errorf("provider %q is not configured (add Client ID & Secret in Settings or set CRM_MAIL_OAUTH_%s_CLIENT_ID/SECRET)", providerID, strings.ToUpper(providerID))
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	state := base64.RawURLEncoding.EncodeToString(raw)
	verifierRaw := make([]byte, 32)
	if _, err := rand.Read(verifierRaw); err != nil {
		return "", err
	}
	verifier := base64.RawURLEncoding.EncodeToString(verifierRaw)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	verifierSealed := ""
	if s.cfg.EncryptionKey != "" {
		sealed, err := security.SealCredentials(verifier, s.cfg.EncryptionKey)
		if err != nil {
			return "", fmt.Errorf("seal oauth pkce verifier: %w", err)
		}
		verifierSealed = sealed
	}
	st := &model.MailOAuthState{
		State:              state,
		WorkspaceID:        workspaceID,
		Provider:           p.ID,
		CreatedBy:          userID,
		CodeVerifierSealed: verifierSealed,
		ExpiresAt:          time.Now().UTC().Add(10 * time.Minute),
	}
	if err := s.repo.CreateOAuthState(ctx, st); err != nil {
		return "", err
	}
	if verifierSealed == "" {
		s.mu.Lock()
		if s.verifiers == nil {
			s.verifiers = map[string]pkceEntry{}
		}
		now := time.Now()
		for k, v := range s.verifiers {
			if now.After(v.expiresAt) {
				delete(s.verifiers, k)
			}
		}
		if len(s.verifiers) >= 1000 {
			s.mu.Unlock()
			return "", fmt.Errorf("too many pending OAuth connections; try again shortly")
		}
		s.verifiers[state] = pkceEntry{verifier: verifier, expiresAt: now.Add(10 * time.Minute)}
		s.mu.Unlock()
	}

	q := url.Values{}
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", s.RedirectURI())
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	return p.AuthEndpoint + "?" + q.Encode(), nil
}

// tokenResponse is the OAuth token endpoint payload.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

// ResolveState returns the workspace, user and provider bound to a pending state
// (used by the public OAuth callback).
func (s *Service) ResolveState(ctx context.Context, state string) (workspaceID, userID, provider string, err error) {
	return s.repo.ResolveOAuthState(ctx, state)
}

// CompleteConnect exchanges the code, fetches the user's email, seals tokens, and creates the connection.
func (s *Service) CompleteConnect(ctx context.Context, workspaceID, userID, providerID, state, code string) (*model.MailConnection, error) {
	if code == "" {
		return nil, fmt.Errorf("missing code")
	}
	st, err := s.repo.ConsumeOAuthState(ctx, state, workspaceID)
	if err != nil {
		return nil, err
	}
	if st.Provider != providerID {
		return nil, fmt.Errorf("state/provider mismatch")
	}
	p, _, _ := s.resolveProvider(ctx, workspaceID, providerID)
	if !p.Configured {
		return nil, fmt.Errorf("provider %q is not configured", providerID)
	}

	form := url.Values{}
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", s.RedirectURI())
	form.Set("grant_type", "authorization_code")
	codeVerifier := ""
	if st.CodeVerifierSealed != "" {
		plain, uerr := security.UnsealCredentials(st.CodeVerifierSealed, s.cfg.EncryptionKey)
		if uerr != nil {
			return nil, fmt.Errorf("unseal oauth pkce verifier: %w", uerr)
		}
		codeVerifier = plain
	} else {
		s.mu.Lock()
		pkce, hasPKCE := s.verifiers[state]
		delete(s.verifiers, state)
		s.mu.Unlock()
		if hasPKCE {
			codeVerifier = pkce.verifier
		}
	}
	if codeVerifier == "" {
		return nil, fmt.Errorf("missing PKCE verifier for OAuth state")
	}
	form.Set("code_verifier", codeVerifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tok tokenResponse
	if err := json.Unmarshal(body, &tok); err != nil || resp.StatusCode != 200 || tok.AccessToken == "" {
		if tok.Error != "" {
			return nil, fmt.Errorf("provider rejected code: %s: %s", tok.Error, tok.ErrorDesc)
		}
		return nil, fmt.Errorf("token exchange failed (HTTP %d)", resp.StatusCode)
	}

	// Resolve the account email address from the provider userinfo endpoint.
	email := strings.TrimSpace(s.fetchUserEmail(ctx, p, tok.AccessToken))
	if email == "" {
		return nil, fmt.Errorf("could not determine mailbox email address from %s", p.ID)
	}

	// Seal tokens.
	payload, _ := json.Marshal(model.OAuthTokens{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		TokenType:    tok.TokenType,
		Expiry:       time.Now().UTC().Add(time.Duration(tok.ExpiresIn) * time.Second).Format(time.RFC3339),
		Scope:        tok.Scope,
	})
	sealed, err := security.SealCredentials(string(payload), s.cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("seal oauth tokens: %w", err)
	}

	now := time.Now().UTC()
	name := p.Name
	if email != "" {
		name = email
	}
	c := &model.MailConnection{
		ID:               uuid.New(),
		WorkspaceID:      workspaceID,
		Name:             name,
		Provider:         mapProviderID(providerID),
		EmailAddress:     email,
		IMAPHost:         p.IMAPHost,
		IMAPPort:         p.IMAPPort,
		UseTLS:           true,
		Username:         email, // XOAUTH2/Bearer uses the email as the user
		AuthMode:         "oauth",
		OAuthProvider:    p.ID,
		OAuthSealed:      sealed,
		Mailbox:          "INBOX",
		Enabled:          true,
		PollIntervalSecs: int(s.cfg.PollInterval.Seconds()),
		CreatedBy:        userID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.repo.CreateConnection(ctx, c); err != nil {
		return nil, err
	}
	c.PasswordSealed = ""
	c.OAuthSealed = ""
	return c, nil
}

func mapProviderID(id string) string {
	if id == "google" {
		return "gmail"
	}
	return id
}

// fetchUserEmail asks the provider who the token belongs to.
func (s *Service) fetchUserEmail(ctx context.Context, p Provider, accessToken string) string {
	endpoint := p.UserInfoEndpoint
	useGmailFallback := endpoint == "" && p.ID == "google"
	if useGmailFallback {
		endpoint = "https://www.googleapis.com/oauth2/v2/userinfo"
	}
	if endpoint != "" {
		if email := s.fetchJSONEmail(ctx, endpoint, accessToken); email != "" {
			return email
		}
	}
	// Fallback works with https://mail.google.com/ even if the token predates the email scope.
	if useGmailFallback {
		return s.fetchJSONEmail(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/profile", accessToken)
	}
	return ""
}

func (s *Service) fetchJSONEmail(ctx context.Context, endpoint, accessToken string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Email        string `json:"email"`
		EmailAddress string `json:"emailAddress"`
		Mail         string `json:"mail"`
		UPN          string `json:"userPrincipalName"`
	}
	if json.Unmarshal(body, &out) != nil {
		return ""
	}
	if out.Email != "" {
		return out.Email
	}
	if out.EmailAddress != "" {
		return out.EmailAddress
	}
	if out.Mail != "" {
		return out.Mail
	}
	return out.UPN
}

// RefreshAccessToken exchanges the refresh token for a new access token and re-seals.
// Acquires the per-connection lock; callers already holding lockConnection use refreshAccessTokenLocked.
func (s *Service) RefreshAccessToken(ctx context.Context, c *model.MailConnection) error {
	unlock := s.lockConnection(c.ID)
	defer unlock()
	return s.refreshAccessTokenLocked(ctx, c)
}

func (s *Service) refreshAccessTokenLocked(ctx context.Context, c *model.MailConnection) error {
	toks, err := s.unsealOAuth(c)
	if err != nil {
		return err
	}
	if toks.RefreshToken == "" {
		return fmt.Errorf("no refresh token stored")
	}
	p, _, ok := s.resolveProvider(ctx, c.WorkspaceID, c.OAuthProvider)
	if !ok || strings.TrimSpace(p.TokenEndpoint) == "" {
		return fmt.Errorf("provider %q is not supported for token refresh; reconnect this inbox with a supported provider", c.OAuthProvider)
	}
	form := url.Values{}
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	form.Set("refresh_token", toks.RefreshToken)
	form.Set("grant_type", "refresh_token")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tok tokenResponse
	if err := json.Unmarshal(body, &tok); err != nil || resp.StatusCode != 200 || tok.AccessToken == "" {
		return fmt.Errorf("refresh failed (HTTP %d)", resp.StatusCode)
	}
	if tok.RefreshToken != "" {
		toks.RefreshToken = tok.RefreshToken
	}
	toks.AccessToken = tok.AccessToken
	toks.Expiry = time.Now().UTC().Add(time.Duration(tok.ExpiresIn) * time.Second).Format(time.RFC3339)
	payload, _ := json.Marshal(toks)
	sealed, err := security.SealCredentials(string(payload), s.cfg.EncryptionKey)
	if err != nil {
		return err
	}
	c.OAuthSealed = sealed
	return s.repo.UpdateConnectionOAuthTokens(ctx, c.WorkspaceID, c.ID, sealed)
}

// unsealOAuth decrypts the stored token bundle.
func (s *Service) unsealOAuth(c *model.MailConnection) (*model.OAuthTokens, error) {
	if c.OAuthSealed == "" {
		return nil, fmt.Errorf("no oauth tokens stored")
	}
	raw, err := security.UnsealCredentials(c.OAuthSealed, s.cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	var t model.OAuthTokens
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return nil, fmt.Errorf("bad token payload: %w", err)
	}
	return &t, nil
}

// accessToken returns a valid access token, refreshing if expired or near expiry.
func (s *Service) accessToken(ctx context.Context, c *model.MailConnection) (string, error) {
	unlock := s.lockConnection(c.ID)
	defer unlock()
	return s.accessTokenLocked(ctx, c)
}

func (s *Service) accessTokenLocked(ctx context.Context, c *model.MailConnection) (string, error) {
	toks, err := s.unsealOAuth(c)
	if err != nil {
		return "", err
	}
	if toks.Expiry != "" {
		if exp, perr := time.Parse(time.RFC3339, toks.Expiry); perr == nil {
			if time.Until(exp) < 2*time.Minute {
				if err := s.refreshAccessTokenLocked(ctx, c); err != nil {
					return "", fmt.Errorf("token refresh: %w", err)
				}
				toks, err = s.unsealOAuth(c)
				if err != nil {
					return "", err
				}
			}
		}
	}
	return toks.AccessToken, nil
}

func (s *Service) httpClient() *http.Client {
	if s.cfg.HTTPClient != nil {
		return s.cfg.HTTPClient
	}
	blockPrivate := s.cfg.BlockPrivateHosts == nil || *s.cfg.BlockPrivateHosts
	return security.SecureHTTPClient(security.SecureHTTPClientConfig{
		Timeout:         20 * time.Second,
		BlockPrivateIPs: blockPrivate,
		MaxResponseSize: 2 * 1024 * 1024,
	})
}
