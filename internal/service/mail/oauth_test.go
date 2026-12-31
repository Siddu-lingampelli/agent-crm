package mail

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/security"
)

// mockProviderServer emulates the provider's token + userinfo endpoints.
func mockProviderServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", 400)
			return
		}
		if r.PostForm.Get("grant_type") == "authorization_code" && r.PostForm.Get("code") != "good-code" {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_grant","error_description":"bad code"}`)
			return
		}
		if r.PostForm.Get("grant_type") == "refresh_token" && r.PostForm.Get("refresh_token") != "rt-1" {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"at-1","refresh_token":"rt-1","token_type":"Bearer","expires_in":3600,"scope":"mail"}`)
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-1" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"email":"oauth-user@example.com"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newOAuthTestService(t *testing.T, db *sql.DB, base string) *Service {
	t.Helper()
	repo := repository.NewMailRepository(db)
	allow := false // tests use mock hosts; skip SSRF host blocking
	return New(repo, nil, nil, Config{
		TrackingBaseURL:   base,
		EncryptionKey:     testKey,
		PollInterval:      time.Minute,
		FetchLimit:        10,
		BlockPrivateHosts: &allow,
	}, slog.Default())
}

func TestOAuthConnectFlow(t *testing.T) {
	db := openTestDB(t)
	mock := mockProviderServer(t)
	restore := SetProvidersForTest([]Provider{{
		ID:               "google",
		Name:             "Google (Gmail)",
		AuthEndpoint:     mock.URL + "/auth",
		TokenEndpoint:    mock.URL + "/token",
		UserInfoEndpoint: mock.URL + "/userinfo",
		IMAPHost:         "imap.gmail.com",
		IMAPPort:         993,
		Scopes:           []string{"https://mail.google.com/"},
		ClientID:         "cid",
		ClientSecret:     "csecret",
	}})
	defer restore()

	svc := newOAuthTestService(t, db, "http://crm.test")
	ctx := context.Background()

	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"integrations:write"}}
	// 1) begin connect -> authorization URL contains state + client_id + redirect_uri + PKCE
	authURL, err := svc.BeginConnect(ctx, actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	state := q.Get("state")
	if state == "" || q.Get("client_id") != "cid" || q.Get("redirect_uri") != "http://crm.test/api/v1/mail/oauth/callback" {
		t.Fatalf("bad auth url: %s", authURL)
	}
	if q.Get("scope") != "https://mail.google.com/" || q.Get("access_type") != "offline" {
		t.Fatalf("bad scope/access_type: %s", authURL)
	}
	if q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("missing PKCE S256 params: %s", authURL)
	}

	// 2) unconfigured provider must error
	if _, err := svc.BeginConnect(ctx, actor, "microsoft"); err == nil {
		t.Fatal("expected error for unconfigured provider")
	}

	// 3) complete with bad code -> provider error surfaces
	if _, err := svc.CompleteConnect(ctx, "ws1", "u1", "google", state, "bad-code"); err == nil {
		t.Fatal("expected invalid_grant error")
	}
	// note: the failed attempt consumed the state, so re-begin
	authURL, err = svc.BeginConnect(ctx, actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	state = mustState(t, authURL)

	// 4) complete with good code -> connection created with sealed tokens
	conn, err := svc.CompleteConnect(ctx, "ws1", "u1", "google", state, "good-code")
	if err != nil {
		t.Fatal(err)
	}
	if conn.AuthMode != "oauth" || conn.OAuthProvider != "google" || conn.Provider != "gmail" {
		t.Fatalf("bad connection: %+v", conn)
	}
	if conn.EmailAddress != "oauth-user@example.com" {
		t.Fatalf("email not resolved: %q", conn.EmailAddress)
	}
	if conn.IMAPHost != "imap.gmail.com" || !conn.UseTLS || !conn.Enabled {
		t.Fatalf("imap defaults wrong: %+v", conn)
	}
	if conn.OAuthSealed != "" || conn.PasswordSealed != "" {
		t.Fatal("secrets leaked in response")
	}

	// 5) state is single-use: replay must fail
	if _, err := svc.CompleteConnect(ctx, "ws1", "u1", "google", state, "good-code"); err == nil {
		t.Fatal("state replay succeeded")
	}

	// 6) tokens are sealed at rest and unseal to the right values
	stored, err := svc.repo.GetConnection(ctx, conn.ID)
	if err != nil || stored == nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.OAuthSealed, "enc:v1:") {
		t.Fatalf("oauth tokens not sealed: %q", stored.OAuthSealed)
	}
	toks, err := svc.unsealOAuth(stored)
	if err != nil || toks.AccessToken != "at-1" || toks.RefreshToken != "rt-1" {
		t.Fatalf("unseal failed: %v %+v", err, toks)
	}

	// 7) accessToken returns the token; refresh rotates it
	tok, err := svc.accessToken(ctx, stored)
	if err != nil || tok != "at-1" {
		t.Fatalf("accessToken: %v %q", err, tok)
	}
	if err := svc.RefreshAccessToken(ctx, stored); err != nil {
		t.Fatal(err)
	}
	stored2, _ := svc.repo.GetConnection(ctx, conn.ID)
	toks2, err := svc.unsealOAuth(stored2)
	if err != nil || toks2.AccessToken != "at-1" || toks2.RefreshToken != "rt-1" {
		t.Fatalf("refresh did not persist: %v %+v", err, toks2)
	}
}

func mustState(t *testing.T, authURL string) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	s := u.Query().Get("state")
	if s == "" {
		t.Fatal("no state in url")
	}
	return s
}

func TestOAuthStateWorkspaceIsolation(t *testing.T) {
	db := openTestDB(t)
	svc := newOAuthTestService(t, db, "http://crm.test")
	ctx := context.Background()
	// seed a state directly for ws1
	st := mustCreateState(t, svc, "ws1", "u1", "google")
	// ws2 must not resolve it
	if _, _, _, err := svc.ResolveState(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.repo.ConsumeOAuthState(ctx, st, "ws2"); err == nil {
		t.Fatal("cross-workspace state consumption succeeded")
	}
}

func mustCreateState(t *testing.T, svc *Service, ws, user, provider string) string {
	t.Helper()
	state := "test-state-0123456789"
	err := svc.repo.CreateOAuthState(context.Background(), &model.MailOAuthState{
		State: state, WorkspaceID: ws, Provider: provider, CreatedBy: user,
		ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

var _ = permissions.AuthContext{}
var _ = security.SealCredentials

// TestRefreshFailsClearlyForUnsupportedProvider is the regression test for a
// token refresh against a provider that is no longer supported. The old code
// looked the provider up, ignored the "not found" result, and POSTed to an
// empty token endpoint — a confusing network error instead of a clear one.
func TestRefreshFailsClearlyForUnsupportedProvider(t *testing.T) {
	db := openTestDB(t)
	// Point the registry at the mock so a supported provider would succeed;
	// only the unsupported id must be exercised here.
	restore := SetProvidersForTest([]Provider{{
		ID:            "google",
		Name:          "Google (Gmail)",
		AuthEndpoint:  "http://127.0.0.1/auth",
		TokenEndpoint: "http://127.0.0.1/token",
		ClientID:      "cid",
		ClientSecret:  "csecret",
	}})
	defer restore()

	svc := newOAuthTestService(t, db, "http://crm.test")

	payload, _ := json.Marshal(model.OAuthTokens{
		AccessToken:  "stale",
		RefreshToken: "rt-1",
		// Expired, so any refresh attempt would fire before the token is used.
		Expiry: time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
	})
	sealed, err := security.SealCredentials(string(payload), testKey)
	if err != nil {
		t.Fatal(err)
	}
	conn := &model.MailConnection{
		ID:           "conn-legacy",
		WorkspaceID:  "ws1",
		EmailAddress: "legacy@example.com",
		IMAPHost:     "outlook.office365.com",
		IMAPPort:     993,
		AuthMode:     "oauth",
		// A provider id that is no longer in the registry.
		OAuthProvider: "microsoft",
		OAuthSealed:   sealed,
		Username:      "legacy@example.com",
	}

	err = svc.RefreshAccessToken(context.Background(), conn)
	if err == nil {
		t.Fatal("expected refresh to fail for an unsupported provider")
	}
	// The error must name the provider, not a bare connection failure.
	if !strings.Contains(err.Error(), "microsoft") {
		t.Fatalf("error = %v, want it to name the unsupported provider", err)
	}
	if strings.Contains(err.Error(), "unsupported protocol scheme") {
		t.Fatalf("error = %v — the empty token endpoint was still dialled", err)
	}

	// accessToken must surface the same failure rather than returning a stale token.
	if _, err := svc.accessToken(context.Background(), conn); err == nil {
		t.Fatal("expected accessToken to fail instead of returning the stale token")
	}
}

// TestResolveStateReturnsProvider is the regression test for the OAuth callback
// reading the provider from a query param that nothing ever sends. The provider
// redirects to /mail/oauth/callback with only code and state, so the provider
// must come from the state row the callback already has to look up.
func TestResolveStateReturnsProvider(t *testing.T) {
	db := openTestDB(t)
	svc := newOAuthTestService(t, db, "http://crm.test")
	ctx := context.Background()
	st := mustCreateState(t, svc, "ws1", "u1", "google")

	wsID, userID, provider, err := svc.ResolveState(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if wsID != "ws1" || userID != "u1" {
		t.Fatalf("workspace/user = %q/%q, want ws1/u1", wsID, userID)
	}
	// The provider is what the callback previously had no way to obtain.
	if provider != "google" {
		t.Fatalf("provider = %q, want google", provider)
	}
	if _, err := svc.repo.ConsumeOAuthState(ctx, st, "ws2"); err == nil {
		t.Fatal("cross-workspace state consumption succeeded")
	}
}

func TestIsAuthErrorDoesNotMatchNetworkErrors(t *testing.T) {
	if isAuthError(fmt.Errorf("dial tcp: lookup imap.example.com: no such host")) {
		t.Fatal("network DNS error was misclassified as auth error")
	}
	if !isAuthError(fmt.Errorf("NO [AUTHENTICATIONFAILED] invalid credentials")) {
		t.Fatal("explicit IMAP auth failure was not classified as auth error")
	}
}

func TestWorkspaceOAuthConfigSaveResolveDelete(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS settings (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		category TEXT NOT NULL,
		key TEXT NOT NULL,
		value TEXT NOT NULL DEFAULT '',
		description TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(workspace_id, category, key)
	)`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CRM_MAIL_OAUTH_GOOGLE_CLIENT_ID", "")
	t.Setenv("CRM_MAIL_OAUTH_GOOGLE_CLIENT_SECRET", "")

	mock := mockProviderServer(t)
	restore := SetProvidersForTest([]Provider{{
		ID:               "google",
		Name:             "Google (Gmail)",
		AuthEndpoint:     mock.URL + "/auth",
		TokenEndpoint:    mock.URL + "/token",
		UserInfoEndpoint: mock.URL + "/userinfo",
		IMAPHost:         "imap.gmail.com",
		IMAPPort:         993,
		Scopes:           []string{"https://mail.google.com/"},
	}})
	defer restore()

	svc := newOAuthTestService(t, db, "https://crm.example.com")
	svc.SetSettingsRepo(repository.NewAdminRepository(db))
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"integrations:read", "integrations:write"}}
	ctx := context.Background()

	initial, err := svc.GetOAuthConfig(ctx, actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	if initial.Configured || initial.Source != "none" || !initial.PublicURLConfigured || initial.RedirectURI != "https://crm.example.com/api/v1/mail/oauth/callback" {
		t.Fatalf("unexpected initial config: %+v", initial)
	}

	saved, err := svc.SaveOAuthConfig(ctx, actor, "google", "google-client-id.apps.googleusercontent.com", "super-secret-value")
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Configured || saved.Source != "workspace" || !saved.HasClientSecret || saved.ClientID != "google-client-id.apps.googleusercontent.com" {
		t.Fatalf("unexpected saved config: %+v", saved)
	}

	// Verify DB row stores sealed ciphertext, never plaintext.
	rawSetting, err := svc.settings.GetSetting(ctx, "ws1", OAuthSettingsCategory, "google")
	if err != nil || rawSetting == nil {
		t.Fatalf("setting not stored: %v", err)
	}
	if strings.Contains(rawSetting.Value, "super-secret-value") || !strings.Contains(rawSetting.Value, "enc:v1:") {
		t.Fatalf("client secret was not sealed in settings row: %s", rawSetting.Value)
	}

	// Blank secret preserves the previously stored sealed secret.
	updated, err := svc.SaveOAuthConfig(ctx, actor, "google", "updated-id.apps.googleusercontent.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ClientID != "updated-id.apps.googleusercontent.com" || !updated.Configured || !updated.HasClientSecret {
		t.Fatalf("updating client ID without secret broke config: %+v", updated)
	}
	p, source, ok := svc.resolveProvider(ctx, "ws1", "google")
	if !ok || source != "workspace" || p.ClientSecret != "super-secret-value" {
		t.Fatalf("resolveProvider failed to preserve secret: source=%q secret=%q", source, p.ClientSecret)
	}

	// BeginConnect uses the saved workspace client ID.
	authURL, err := svc.BeginConnect(ctx, actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	if u.Query().Get("client_id") != "updated-id.apps.googleusercontent.com" {
		t.Fatalf("BeginConnect did not use workspace client ID: %s", authURL)
	}

	// Workspace isolation: ws2 does not see ws1 credentials.
	other := permissions.AuthContext{ActorType: "user", ActorID: "u2", WorkspaceID: "ws2", Scopes: []string{"integrations:read"}}
	ws2Cfg, err := svc.GetOAuthConfig(ctx, other, "google")
	if err != nil {
		t.Fatal(err)
	}
	if ws2Cfg.Configured {
		t.Fatalf("workspace isolation broken: ws2 saw ws1 config: %+v", ws2Cfg)
	}

	// Delete removes saved override.
	if err := svc.DeleteOAuthConfig(ctx, actor, "google"); err != nil {
		t.Fatal(err)
	}
	after, err := svc.GetOAuthConfig(ctx, actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	if after.Configured || after.Source != "none" {
		t.Fatalf("expected unconfigured after delete: %+v", after)
	}
}

func TestOAuthConnectHandoffSingleUseAndWorkspaceScoped(t *testing.T) {
	db := openTestDB(t)
	mock := mockProviderServer(t)
	restore := SetProvidersForTest([]Provider{{
		ID:               "google",
		Name:             "Google (Gmail)",
		AuthEndpoint:     mock.URL + "/auth",
		TokenEndpoint:    mock.URL + "/token",
		UserInfoEndpoint: mock.URL + "/userinfo",
		IMAPHost:         "imap.gmail.com",
		IMAPPort:         993,
		Scopes:           []string{"https://mail.google.com/"},
		ClientID:         "cid",
		ClientSecret:     "csecret",
	}})
	defer restore()

	svc := newOAuthTestService(t, db, "https://crm.example.com")
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"integrations:write"}}
	handoffURL, err := svc.BeginConnectHandoff(context.Background(), actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(handoffURL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/api/v1/mail/oauth/start" {
		t.Fatalf("unexpected handoff path: %q", u.Path)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatalf("missing handoff token in %q", handoffURL)
	}
	if _, err := svc.ConsumeConnectHandoff("ws2", token); err == nil {
		t.Fatal("expected cross-workspace handoff consumption to fail")
	}
	handoffURL2, err := svc.BeginConnectHandoff(context.Background(), actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	u2, _ := url.Parse(handoffURL2)
	token2 := u2.Query().Get("token")
	provider, err := svc.ConsumeConnectHandoff("ws1", token2)
	if err != nil || provider != "google" {
		t.Fatalf("ConsumeConnectHandoff failed: provider=%q err=%v", provider, err)
	}
	if _, err := svc.ConsumeConnectHandoff("ws1", token2); err == nil {
		t.Fatal("expected handoff token to be single-use")
	}
}

func TestGoogleProviderRequestsEmailScope(t *testing.T) {
	p, ok := ProviderByID("google")
	if !ok {
		t.Fatal("google provider missing")
	}
	want := map[string]bool{"https://mail.google.com/": false, "openid": false, "email": false}
	for _, s := range p.Scopes {
		if _, exists := want[s]; exists {
			want[s] = true
		}
	}
	for scope, found := range want {
		if !found {
			t.Fatalf("google provider missing scope %q (got %v)", scope, p.Scopes)
		}
	}
}

func TestCompleteConnectRejectsEmptyEmail(t *testing.T) {
	db := openTestDB(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"at-1","refresh_token":"rt-1","token_type":"Bearer","expires_in":3600,"scope":"mail"}`)
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	restore := SetProvidersForTest([]Provider{{
		ID:               "google",
		Name:             "Google (Gmail)",
		AuthEndpoint:     srv.URL + "/auth",
		TokenEndpoint:    srv.URL + "/token",
		UserInfoEndpoint: srv.URL + "/userinfo",
		IMAPHost:         "imap.gmail.com",
		IMAPPort:         993,
		Scopes:           []string{"https://mail.google.com/", "openid", "email"},
		ClientID:         "cid",
		ClientSecret:     "csecret",
	}})
	defer restore()

	svc := newOAuthTestService(t, db, "http://crm.test")
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: []string{"integrations:write"}}
	authURL, err := svc.BeginConnect(context.Background(), actor, "google")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteConnect(context.Background(), "ws1", "u1", "google", mustState(t, authURL), "code"); err == nil {
		t.Fatal("expected empty email from userinfo to fail instead of saving a blank mailbox")
	}
}
