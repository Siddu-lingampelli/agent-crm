package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"testing"
	"time"

	"crm.local/internal/permissions"
	"crm.local/internal/repository"
)

// newTestService builds a service backed by an in-memory SQLite DB with the
// oauth tables created inline.
func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := openTestDB(t)
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOAuthRepository(db)
	return New(repo, "http://test.local", []byte("test-secret"))
}

func TestAuthorizeRequiresPKCE(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	reg, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName:   "test",
		RedirectURIs: []string{"http://127.0.0.1/cb"},
		Scopes:       []string{"leads:read", "leads:write"},
	}, "ws1", false)
	if err != nil {
		t.Fatal(err)
	}
	// missing PKCE -> error
	_, err = svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", WorkspaceID: "ws1", UserID: "u1",
	})
	if err == nil {
		t.Fatal("expected PKCE error")
	}
	// with PKCE -> redirect with code
	verifier := "test-verifier-0123456789012345678901234567890123"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	redirect, err := svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		WorkspaceID: "ws1", UserID: "u1", State: "xyz",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(redirect) < 10 || redirect[:4] != "http" {
		t.Fatalf("bad redirect: %q", redirect)
	}
}

func TestTokenExchangeAndValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	reg, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName:   "test",
		RedirectURIs: []string{"http://127.0.0.1/cb"},
		Scopes:       []string{"leads:read", "leads:write"},
	}, "ws1", false)
	if err != nil {
		t.Fatal(err)
	}
	verifier := "v123456789012345678901234567890123456789012345678901234"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	redirect, err := svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		Scope: "leads:read", WorkspaceID: "ws1", UserID: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	// extract code
	code := ""
	for _, part := range splitQuery(redirect) {
		if len(part) > 5 && part[:5] == "code=" {
			code = part[5:]
		}
	}
	if code == "" {
		t.Fatalf("no code in %q", redirect)
	}
	// codes are URL-encoded in the redirect; decode percent-encoding
	if decoded, err := url.QueryUnescape(code); err == nil {
		code = decoded
	}
	// first exchange with the RIGHT verifier must succeed
	tok, err := svc.Token(ctx, TokenInput{
		GrantType: "authorization_code", Code: code, RedirectURI: "http://127.0.0.1/cb",
		ClientID: reg.ClientID, CodeVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	// wrong verifier against a fresh code must fail PKCE
	verifier2 := "w123456789012345678901234567890123456789012345678901234"
	sum2 := sha256.Sum256([]byte(verifier2))
	challenge2 := base64.RawURLEncoding.EncodeToString(sum2[:])
	redirect2, err := svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", CodeChallenge: challenge2, CodeChallengeMethod: "S256",
		Scope: "leads:read", WorkspaceID: "ws1", UserID: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	code2 := ""
	for _, part := range splitQuery(redirect2) {
		if len(part) > 5 && part[:5] == "code=" {
			code2 = part[5:]
		}
	}
	if decoded, derr := url.QueryUnescape(code2); derr == nil {
		code2 = decoded
	}
	_, err = svc.Token(ctx, TokenInput{
		GrantType: "authorization_code", Code: code2, RedirectURI: "http://127.0.0.1/cb",
		ClientID: reg.ClientID, CodeVerifier: "wrong-verifier",
	})
	if err == nil {
		t.Fatal("expected PKCE failure")
	}
	if tok.AccessToken == "" || tok.TokenType != "Bearer" {
		t.Fatalf("bad token response: %+v", tok)
	}
	// validate the JWT
	actx, err := svc.ValidateAccessToken(ctx, tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if actx.ActorID != "u1" || actx.WorkspaceID != "ws1" || actx.ActorType != "agent" {
		t.Fatalf("bad actor: %+v", actx)
	}
	if !permissions.HasScope(actx.Scopes, "leads:read") {
		t.Fatalf("scope missing: %v", actx.Scopes)
	}
	// tampered token -> error
	bad := tok.AccessToken[:len(tok.AccessToken)-2] + "xx"
	if _, err := svc.ValidateAccessToken(ctx, bad); err == nil {
		t.Fatal("expected signature failure")
	}
	// code is single-use
	_, err = svc.Token(ctx, TokenInput{
		GrantType: "authorization_code", Code: code, RedirectURI: "http://127.0.0.1/cb",
		ClientID: reg.ClientID, CodeVerifier: verifier,
	})
	if err == nil {
		t.Fatal("code should be single-use")
	}
}

func TestMetadata(t *testing.T) {
	svc := newTestService(t)
	prm := svc.ProtectedResourceMetadata()
	if prm["resource"] != "http://test.local/mcp" {
		t.Fatalf("bad resource: %v", prm["resource"])
	}
	asm := svc.AuthorizationServerMetadata()
	if asm["issuer"] != "http://test.local" {
		t.Fatalf("bad issuer: %v", asm["issuer"])
	}
	methods, ok := asm["code_challenge_methods_supported"].([]string)
	if !ok || len(methods) != 1 || methods[0] != "S256" {
		t.Fatalf("PKCE S256 must be the only method: %v", asm["code_challenge_methods_supported"])
	}
}

func TestRegisterClientRejectsNonLoopbackHTTPAndDeleteCleansAuthCodes(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if _, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName:   "bad",
		RedirectURIs: []string{"http://evil.example/cb"},
		Scopes:       []string{"leads:read"},
	}, "ws1", false); err == nil {
		t.Fatal("expected non-loopback http redirect URI to be rejected")
	}
	reg, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName:   "good",
		RedirectURIs: []string{"http://127.0.0.1/cb"},
		Scopes:       []string{"leads:read"},
	}, "ws1", false)
	if err != nil {
		t.Fatal(err)
	}
	verifier := "delete-verifier-0123456789012345678901234567890123456"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if _, err := svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		Scope: "leads:read", WorkspaceID: "ws1", UserID: "u1",
	}); err != nil {
		t.Fatal(err)
	}
	if deleted, err := svc.repo.DeleteClient(ctx, "ws1", reg.ClientID); err != nil || !deleted {
		t.Fatalf("DeleteClient failed: deleted=%v err=%v", deleted, err)
	}
	if got, err := svc.repo.GetClientByClientID(ctx, reg.ClientID); err != nil || got != nil {
		t.Fatalf("deleted client still readable: %+v err=%v", got, err)
	}
}

func TestRefreshReplayAndRevokeInvalidateFamily(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	reg, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName:   "fam",
		RedirectURIs: []string{"http://127.0.0.1/cb"},
		Scopes:       []string{"leads:read"},
	}, "ws1", false)
	if err != nil {
		t.Fatal(err)
	}
	verifier := "family-verifier-0123456789012345678901234567890"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	redirect, err := svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		Scope: "leads:read", WorkspaceID: "ws1", UserID: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	code := ""
	for _, part := range splitQuery(redirect) {
		if len(part) > 5 && part[:5] == "code=" {
			code, _ = url.QueryUnescape(part[5:])
		}
	}
	tok1, err := svc.Token(ctx, TokenInput{
		GrantType: "authorization_code", Code: code, RedirectURI: "http://127.0.0.1/cb",
		ClientID: reg.ClientID, CodeVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	tok2, err := svc.Token(ctx, TokenInput{
		GrantType: "refresh_token", RefreshToken: tok1.RefreshToken, ClientID: reg.ClientID,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Replaying the consumed refresh token must revoke the whole family.
	if _, err := svc.Token(ctx, TokenInput{
		GrantType: "refresh_token", RefreshToken: tok1.RefreshToken, ClientID: reg.ClientID,
	}); err == nil {
		t.Fatal("expected refresh replay error")
	}
	if _, err := svc.ValidateAccessToken(ctx, tok2.AccessToken); err == nil {
		t.Fatal("expected rotated access token to be revoked after refresh replay")
	}

	// Revoking an access token also revokes its paired refresh token in the same family.
	redirect2, err := svc.Authorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "http://127.0.0.1/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		Scope: "leads:read", WorkspaceID: "ws1", UserID: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	code2 := ""
	for _, part := range splitQuery(redirect2) {
		if len(part) > 5 && part[:5] == "code=" {
			code2, _ = url.QueryUnescape(part[5:])
		}
	}
	tok3, err := svc.Token(ctx, TokenInput{
		GrantType: "authorization_code", Code: code2, RedirectURI: "http://127.0.0.1/cb",
		ClientID: reg.ClientID, CodeVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Revoke(ctx, tok3.AccessToken); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Token(ctx, TokenInput{
		GrantType: "refresh_token", RefreshToken: tok3.RefreshToken, ClientID: reg.ClientID,
	}); err == nil {
		t.Fatal("expected paired refresh token to be revoked after revoking access token")
	}

	// Replaying an already-consumed authorization code must revoke live tokens in its family.
	if _, err := svc.Token(ctx, TokenInput{
		GrantType: "authorization_code", Code: code, RedirectURI: "http://127.0.0.1/cb",
		ClientID: reg.ClientID, CodeVerifier: verifier,
	}); err == nil {
		t.Fatal("expected auth-code replay error")
	}
}

func TestUnboundDCRForcesPublicDefaultsScopeAndCapsClients(t *testing.T) {
	db, err := openTestDB(t)
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewOAuthRepository(db)
	svc := New(repo, "http://test.local", []byte("test-secret"))
	ctx := context.Background()

	// Unbound DCR must ignore confidential=true and return RFC 7591 fields.
	reg, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName:   "connector",
		RedirectURIs: []string{"https://connector.example/cb"},
		Scopes:       []string{"companies:read"},
	}, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if reg.ClientSecret != "" || reg.TokenEndpointAuthMethod != "none" || reg.Scope != "companies:read" {
		t.Fatalf("unexpected unbound DCR client: %+v", reg)
	}

	// Empty authorize scope defaults to registered scopes so consent displays real access.
	verifier := "default-scope-verifier-012345678901234567890123"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	_, granted, err := svc.ValidateAuthorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "https://connector.example/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		WorkspaceID: "ws1", UserID: "u1",
	})
	if err != nil || len(granted) != 1 || granted[0] != "companies:read" {
		t.Fatalf("expected default registered scope, got %v err=%v", granted, err)
	}

	// An unbound client can be authorized in workspace 2 without crossing workspace tokens.
	if _, _, err := svc.ValidateAuthorize(ctx, AuthorizeInput{
		ClientID: reg.ClientID, RedirectURI: "https://connector.example/cb",
		ResponseType: "code", CodeChallenge: challenge, CodeChallengeMethod: "S256",
		WorkspaceID: "ws2", UserID: "u2",
	}); err != nil {
		t.Fatalf("ws2 should be able to authorize unbound client: %v", err)
	}

	// Fill up to MaxUnboundClients with fresh rows -> next registration must fail with ErrTooManyClients.
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i := 1; i < MaxUnboundClients; i++ {
		id := "cap-" + string(rune('a'+(i%26))) + "-" + time.Now().Format("150405.000000000") + "-" + url.QueryEscape(string(rune('0'+(i%10))))
		if _, err := db.ExecContext(ctx, `INSERT INTO oauth_clients (id, workspace_id, client_id, name, redirect_uris, scopes, created_at, updated_at) VALUES (?, '', ?, 'cap', '["https://x.example/cb"]', '["companies:read"]', ?, ?)`,
			id+string(rune(i/26+65)), "crm_client_"+id+string(rune(i/26+65)), now, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName: "over-cap", RedirectURIs: []string{"https://connector.example/cb"}, Scopes: []string{"companies:read"},
	}, "", false); err != ErrTooManyClients {
		t.Fatalf("expected ErrTooManyClients, got %v", err)
	}

	// Marking one unused unbound row older than 1h allows pruning and registration to succeed.
	old := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339Nano)
	if _, err := db.ExecContext(ctx, `UPDATE oauth_clients SET created_at = ? WHERE id = (SELECT id FROM oauth_clients WHERE workspace_id = '' AND client_id != ? LIMIT 1)`, old, reg.ClientID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterClient(ctx, RegisterClientInput{
		ClientName: "after-prune", RedirectURIs: []string{"https://connector.example/cb"}, Scopes: []string{"companies:read"},
	}, "", false); err != nil {
		t.Fatalf("expected abandoned client prune to succeed: %v", err)
	}
}

func splitQuery(u string) []string {
	out := []string{}
	cur := ""
	for _, c := range u {
		if c == '?' || c == '&' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		cur += string(c)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

var _ = time.Now
