// Package oauth implements OAuth 2.1 + PKCE for the CRM MCP endpoint:
// dynamic client registration, authorization-code flow with mandatory PKCE,
// HMAC-signed JWT access tokens, and RFC 9728 protected-resource metadata.
package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"crm.local/internal/model"
	"crm.local/internal/oauthscopes"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/uuid"
)

const (
	// CodeTTL is how long an authorization code lives.
	CodeTTL = 10 * time.Minute
	// AccessTokenTTL is how long an access token lives.
	AccessTokenTTL = time.Hour
	// MaxUnboundClients caps unauthenticated RFC 7591 DCR client registrations.
	MaxUnboundClients = 500
)

// ErrTooManyClients is returned when unauthenticated DCR hits MaxUnboundClients.
var ErrTooManyClients = errors.New("too many dynamically registered clients; try again later")

// Service issues and validates OAuth tokens for MCP.
type Service struct {
	repo     *repository.OAuthRepository
	issuer   string // base URL, e.g. http://127.0.0.1:8080
	secret   []byte // HMAC key for access-token JWTs
	codeTTL  time.Duration
	tokenTTL time.Duration
}

// New creates the OAuth service. issuer is the public base URL of the app;
// secret is the HMAC signing key (generate once, keep stable across restarts).
func New(repo *repository.OAuthRepository, issuer string, secret []byte) *Service {
	return &Service{repo: repo, issuer: strings.TrimRight(issuer, "/"), secret: secret, codeTTL: CodeTTL, tokenTTL: AccessTokenTTL}
}

func randString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashString(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// --- Dynamic Client Registration (RFC 7591) ---

type RegisterClientInput struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
	Scopes       []string `json:"scopes"`
	WorkspaceID  string   `json:"-"` // set by caller
}

type RegisteredClient struct {
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"` // confidential client only
	ClientIDIssuedAt        int64    `json:"client_id_issued_at,omitempty"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	Scopes                  []string `json:"scopes"`
	Scope                   string   `json:"scope,omitempty"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types,omitempty"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// RegisterClient registers a new OAuth client. The client is public (PKCE-only)
// unless registerSecret is true.
func (s *Service) RegisterClient(ctx context.Context, in RegisterClientInput, workspaceID string, confidential bool) (*RegisteredClient, error) {
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > 20 {
		return nil, fmt.Errorf("redirect_uris must contain 1 to 20 entries")
	}
	if len(in.ClientName) > 200 {
		return nil, fmt.Errorf("client_name must be at most 200 characters")
	}
	for _, rawURI := range in.RedirectURIs {
		u, err := url.Parse(rawURI)
		if err != nil || u.Scheme == "" || u.Host == "" || u.Fragment != "" || u.User != nil {
			return nil, fmt.Errorf("invalid redirect_uri %q", rawURI)
		}
		scheme := strings.ToLower(u.Scheme)
		switch scheme {
		case "https":
		case "http":
			// OAuth 2.1 / RFC 8252: plain HTTP redirect URIs are restricted to loopback.
			host := strings.ToLower(u.Hostname())
			ip := net.ParseIP(host)
			if host != "localhost" && !(ip != nil && ip.IsLoopback()) {
				return nil, fmt.Errorf("http redirect_uri must use localhost or a loopback IP (%q)", rawURI)
			}
		default:
			return nil, fmt.Errorf("unsupported redirect_uri scheme %q", u.Scheme)
		}
	}
	validScopes := oauthscopes.All()
	for _, sc := range in.Scopes {
		if sc == "admin:read" || sc == "admin:write" {
			return nil, fmt.Errorf("scope %q cannot be delegated to OAuth clients", sc)
		}
		if !slices.Contains(validScopes, sc) {
			return nil, fmt.Errorf("unsupported scope %q", sc)
		}
	}
	if in.WorkspaceID == "" {
		in.WorkspaceID = workspaceID
	}
	if workspaceID == "" {
		// Unauthenticated RFC 7591 clients are always public (PKCE-only) and bounded.
		confidential = false
		ok, err := s.repo.EnsureUnboundClientCapacity(ctx, MaxUnboundClients)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrTooManyClients
		}
	}
	now := time.Now().UTC()
	clientID := "crm_client_" + randString(16)
	out := &RegisteredClient{
		ClientID:         clientID,
		ClientIDIssuedAt: now.Unix(),
		ClientName:       in.ClientName,
		RedirectURIs:     in.RedirectURIs,
		Scopes:           in.Scopes,
		Scope:            strings.Join(in.Scopes, " "),
		GrantTypes:       []string{"authorization_code", "refresh_token"},
		ResponseTypes:    []string{"code"},
	}
	c := &model.OAuthClient{
		ID:           uuid.New(),
		WorkspaceID:  workspaceID,
		ClientID:     clientID,
		Name:         in.ClientName,
		RedirectURIs: in.RedirectURIs,
		Scopes:       in.Scopes,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if confidential {
		secret := randString(32)
		h := hashString(secret)
		c.ClientSecretHash = &h
		out.ClientSecret = secret
		out.TokenEndpointAuthMethod = "client_secret_basic"
	} else {
		out.TokenEndpointAuthMethod = "none" // public client, PKCE required
	}
	if err := s.repo.CreateClient(ctx, c); err != nil {
		return nil, err
	}
	return out, nil
}

// --- Authorization endpoint ---

type AuthorizeInput struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	Scope               string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	WorkspaceID         string
	UserID              string
}

// ValidateAuthorize validates an authorization request and returns the matched
// client and normalized granted scopes without issuing an authorization code.
func (s *Service) ValidateAuthorize(ctx context.Context, in AuthorizeInput) (*model.OAuthClient, []string, error) {
	client, err := s.repo.GetClientByClientID(ctx, in.ClientID)
	if err != nil {
		return nil, nil, err
	}
	if client == nil || (client.WorkspaceID != "" && client.WorkspaceID != in.WorkspaceID) {
		return nil, nil, fmt.Errorf("unknown client_id")
	}
	if !slices.Contains(client.RedirectURIs, in.RedirectURI) {
		return nil, nil, fmt.Errorf("redirect_uri not registered")
	}
	if in.ResponseType != "code" {
		return nil, nil, fmt.Errorf("unsupported response_type")
	}
	if !isValidPKCEChallenge(in.CodeChallenge) || !strings.EqualFold(in.CodeChallengeMethod, "S256") {
		return nil, nil, fmt.Errorf("PKCE code_challenge (S256) required")
	}
	want := strings.Fields(in.Scope)
	granted := []string{}
	if len(want) == 0 {
		// Default to the client's registered scopes when omitted; consent UI displays every scope.
		granted = slices.Clone(client.Scopes)
	} else {
		allowed := map[string]bool{}
		for _, sc := range client.Scopes {
			allowed[sc] = true
		}
		for _, sc := range want {
			if allowed[sc] {
				granted = append(granted, sc)
			}
		}
	}
	return client, granted, nil
}

// Authorize validates an authorization request and returns the redirect URL
// carrying a fresh code. PKCE (S256) is mandatory.
func (s *Service) Authorize(ctx context.Context, in AuthorizeInput) (redirectURL string, err error) {
	_, granted, err := s.ValidateAuthorize(ctx, in)
	if err != nil {
		return "", err
	}
	code := randString(32)
	now := time.Now().UTC()
	ac := &model.OAuthAuthorizationCode{
		Code:                code,
		FamilyID:            uuid.New(),
		ClientID:            in.ClientID,
		WorkspaceID:         in.WorkspaceID,
		UserID:              in.UserID,
		RedirectURI:         in.RedirectURI,
		CodeChallenge:       in.CodeChallenge,
		CodeChallengeMethod: "S256",
		Scopes:              granted,
		ExpiresAt:           now.Add(s.codeTTL),
		CreatedAt:           now,
	}
	if err := s.repo.CreateAuthorizationCode(ctx, ac); err != nil {
		return "", err
	}
	sep := "?"
	if strings.Contains(in.RedirectURI, "?") {
		sep = "&"
	}
	u := in.RedirectURI + sep + "code=" + url.QueryEscape(code)
	if in.State != "" {
		u += "&state=" + url.QueryEscape(in.State)
	}
	return u, nil
}

// --- Token endpoint ---

type TokenInput struct {
	GrantType    string
	Code         string
	RedirectURI  string
	ClientID     string
	ClientSecret string
	CodeVerifier string
	RefreshToken string
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"` // "Bearer" (JWT per RFC 9068)
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

// Token exchanges an authorization code (with PKCE verification) or a refresh
// token for a signed JWT access token.
func (s *Service) Token(ctx context.Context, in TokenInput) (*TokenResponse, error) {
	switch in.GrantType {
	case "authorization_code":
		return s.exchangeCode(ctx, in)
	case "refresh_token":
		return s.refresh(ctx, in)
	default:
		return nil, fmt.Errorf("unsupported grant_type")
	}
}

func (s *Service) verifyClient(ctx context.Context, clientID, secret string) (*model.OAuthClient, error) {
	client, err := s.repo.GetClientByClientID(ctx, clientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, fmt.Errorf("invalid client")
	}
	if client.ClientSecretHash != nil {
		if secret == "" || !hmac.Equal([]byte(hashString(secret)), []byte(*client.ClientSecretHash)) {
			return nil, fmt.Errorf("invalid client")
		}
	}
	return client, nil
}

func (s *Service) exchangeCode(ctx context.Context, in TokenInput) (*TokenResponse, error) {
	if _, err := s.verifyClient(ctx, in.ClientID, in.ClientSecret); err != nil {
		return nil, err
	}
	ac, err := s.repo.ConsumeAuthorizationCode(ctx, in.Code, in.ClientID)
	if err != nil {
		return nil, fmt.Errorf("invalid_grant: %v", err)
	}
	if ac.RedirectURI != in.RedirectURI {
		return nil, fmt.Errorf("invalid_grant: redirect_uri mismatch")
	}
	// PKCE verify: RFC 7636 verifier bounds + base64url(sha256(verifier)) == challenge
	if !isValidPKCEVerifier(in.CodeVerifier) {
		return nil, fmt.Errorf("invalid_grant: invalid code_verifier")
	}
	sum := sha256.Sum256([]byte(in.CodeVerifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if !hmac.Equal([]byte(computed), []byte(ac.CodeChallenge)) {
		return nil, fmt.Errorf("invalid_grant: PKCE verification failed")
	}
	familyID := ac.FamilyID
	if familyID == "" {
		familyID = uuid.New()
	}
	return s.issueTokens(ctx, ac.ClientID, ac.WorkspaceID, ac.UserID, ac.Scopes, familyID)
}

func isValidPKCEVerifier(v string) bool {
	if len(v) < 43 || len(v) > 128 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~') {
			return false
		}
	}
	return true
}

func isValidPKCEChallenge(v string) bool {
	if len(v) != 43 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (s *Service) refresh(ctx context.Context, in TokenInput) (*TokenResponse, error) {
	if _, err := s.verifyClient(ctx, in.ClientID, in.ClientSecret); err != nil {
		return nil, err
	}
	old, err := s.repo.ConsumeRefreshToken(ctx, hashString(in.RefreshToken), in.ClientID)
	if err != nil {
		return nil, fmt.Errorf("invalid_grant: %v", err)
	}
	familyID := old.FamilyID
	if familyID == "" {
		familyID = uuid.New()
	}
	return s.issueTokens(ctx, old.ClientID, old.WorkspaceID, old.UserID, old.Scopes, familyID)
}

func (s *Service) issueTokens(ctx context.Context, clientID, workspaceID, userID string, scopes []string, familyID string) (*TokenResponse, error) {
	now := time.Now().UTC()
	claims := map[string]any{
		"iss":          s.issuer,
		"sub":          userID,
		"aud":          s.issuer + "/mcp",
		"iat":          now.Unix(),
		"exp":          now.Add(s.tokenTTL).Unix(),
		"jti":          uuid.New(),
		"scope":        strings.Join(scopes, " "),
		"client_id":    clientID,
		"workspace_id": workspaceID,
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	body := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	jwt := body + "." + sig

	tok := &model.OAuthAccessToken{
		TokenHash:   hashString(jwt),
		TokenType:   "access",
		FamilyID:    familyID,
		ClientID:    clientID,
		WorkspaceID: workspaceID,
		UserID:      userID,
		Scopes:      scopes,
		ExpiresAt:   now.Add(s.tokenTTL),
		CreatedAt:   now,
	}
	if err := s.repo.CreateAccessToken(ctx, tok); err != nil {
		return nil, err
	}
	refresh := randString(32)
	rtok := &model.OAuthAccessToken{
		TokenHash:   hashString(refresh),
		TokenType:   "refresh",
		FamilyID:    familyID,
		ClientID:    clientID,
		WorkspaceID: workspaceID,
		UserID:      userID,
		Scopes:      scopes,
		ExpiresAt:   now.Add(30 * 24 * time.Hour),
		CreatedAt:   now,
	}
	if err := s.repo.CreateAccessToken(ctx, rtok); err != nil {
		return nil, err
	}
	return &TokenResponse{
		AccessToken:  jwt,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.tokenTTL.Seconds()),
		RefreshToken: refresh,
		Scope:        strings.Join(scopes, " "),
	}, nil
}

// --- Token validation for /mcp (RFC 9068 JWT profile) ---

// ValidateAccessToken verifies a JWT access token and returns the actor context.
func (s *Service) ValidateAccessToken(ctx context.Context, raw string) (*permissions.AuthContext, error) {
	actx, _, err := s.ValidateAccessTokenWithClient(ctx, raw)
	return actx, err
}

// ValidateAccessTokenWithClient verifies a JWT access token and returns both actor context and client_id.
func (s *Service) ValidateAccessTokenWithClient(ctx context.Context, raw string) (*permissions.AuthContext, string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, "", fmt.Errorf("malformed token")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, "", fmt.Errorf("invalid token header")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "HS256" || (hdr.Typ != "" && !strings.EqualFold(hdr.Typ, "JWT")) {
		return nil, "", fmt.Errorf("unsupported token header")
	}
	body := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return nil, "", fmt.Errorf("invalid signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, "", fmt.Errorf("invalid token encoding")
	}
	var claims struct {
		Sub         string `json:"sub"`
		Iss         string `json:"iss"`
		Aud         string `json:"aud"`
		Iat         int64  `json:"iat"`
		Exp         int64  `json:"exp"`
		Scope       string `json:"scope"`
		ClientID    string `json:"client_id"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, "", fmt.Errorf("invalid claims")
	}
	if claims.Iss != s.issuer || claims.Aud != s.issuer+"/mcp" {
		return nil, "", fmt.Errorf("invalid issuer/audience")
	}
	nowUnix := time.Now().Unix()
	if nowUnix >= claims.Exp || (claims.Iat > 0 && claims.Iat > nowUnix+60) {
		return nil, "", fmt.Errorf("token expired")
	}
	// ensure the token is still tracked (not revoked) and is an access token
	stored, err := s.repo.GetAccessToken(ctx, hashString(raw))
	if err != nil {
		return nil, "", err
	}
	if stored == nil || (stored.TokenType != "" && stored.TokenType != "access") {
		return nil, "", fmt.Errorf("invalid access token")
	}
	// OAuth 2.1 tokens represent delegated AI/MCP clients, never direct human
	// approval sessions, so human-only email approval gates remain enforced.
	return &permissions.AuthContext{
		ActorType:   "agent",
		ActorID:     claims.Sub,
		WorkspaceID: claims.WorkspaceID,
		Scopes:      strings.Fields(claims.Scope),
	}, claims.ClientID, nil
}

// Revoke invalidates a token by value.
func (s *Service) Revoke(ctx context.Context, raw string) error {
	return s.repo.RevokeAccessToken(ctx, hashString(raw))
}

// RevokeWithClientAuth authenticates confidential clients before revoking (RFC 7009).
func (s *Service) RevokeWithClientAuth(ctx context.Context, raw, clientID, clientSecret string) error {
	tokenHash := hashString(raw)
	tok, err := s.repo.GetAccessTokenAny(ctx, tokenHash)
	if err != nil || tok == nil {
		// RFC 7009: revoking unknown/already-revoked tokens is a no-op success.
		return nil
	}
	client, err := s.repo.GetClientByClientID(ctx, tok.ClientID)
	if err != nil {
		return err
	}
	if client != nil && client.ClientSecretHash != nil {
		if clientID != client.ClientID || clientSecret == "" || !hmac.Equal([]byte(hashString(clientSecret)), []byte(*client.ClientSecretHash)) {
			return fmt.Errorf("invalid client")
		}
	}
	return s.repo.RevokeAccessToken(ctx, tokenHash)
}

// --- Listing (admin/MCP-connections UI) ---

// ListClients returns the OAuth clients registered for a workspace.
func (s *Service) ListClients(ctx context.Context, workspaceID string, limit int) ([]model.OAuthClient, error) {
	return s.repo.ListClients(ctx, workspaceID, limit)
}

// ListAccessTokens returns issued access tokens for a workspace. The raw token
// value is never returned — only the hash prefix, which is enough to identify
// a credential without exposing it.
func (s *Service) ListAccessTokens(ctx context.Context, workspaceID string, limit int) ([]model.OAuthAccessToken, error) {
	return s.repo.ListAccessTokens(ctx, workspaceID, limit)
}

// DeleteClient removes an OAuth client (and its issued tokens) in a workspace.
func (s *Service) DeleteClient(ctx context.Context, workspaceID, idOrClientID string) (bool, error) {
	return s.repo.DeleteClient(ctx, workspaceID, idOrClientID)
}

// RevokeOrDeleteAccessToken revokes or permanently deletes an access token by hash prefix.
func (s *Service) RevokeOrDeleteAccessToken(ctx context.Context, workspaceID, hashPrefix string, hardDelete bool) (bool, error) {
	return s.repo.RevokeOrDeleteAccessTokenByPrefix(ctx, workspaceID, hashPrefix, hardDelete)
}

// --- RFC 9728 protected resource metadata ---

// ProtectedResourceMetadata returns the /.well-known/oauth-protected-resource document.
func (s *Service) ProtectedResourceMetadata() map[string]any {
	return map[string]any{
		"resource":                 s.issuer + "/mcp",
		"authorization_servers":    []string{s.issuer},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         oauthscopes.All(),
		"resource_documentation":   s.issuer + "/docs/mcp",
	}
}

// AuthorizationServerMetadata returns the /.well-known/oauth-authorization-server document.
func (s *Service) AuthorizationServerMetadata() map[string]any {
	return map[string]any{
		"issuer":                                s.issuer,
		"authorization_endpoint":                s.issuer + "/oauth/authorize",
		"token_endpoint":                        s.issuer + "/oauth/token",
		"registration_endpoint":                 s.issuer + "/oauth/register",
		"revocation_endpoint":                   s.issuer + "/oauth/revoke",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "none"},
	}
}
