package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"crm.local/internal/config"
)

func TestPublicOAuthDCRConnectsMCPWithCSRFAndWorkspaceIsolation(t *testing.T) {
	t.Setenv("CRM_OWNER_EMAIL", "owner@example.com")
	t.Setenv("CRM_OWNER_PASSWORD", "test-password-123")
	t.Setenv("CRM_ENCRYPTION_KEY", strings.Repeat("b2", 32))
	t.Setenv("CRM_OAUTH_SECRET", "test-oauth-signing-secret-0123456789")
	cfg := config.Defaults()
	cfg.Database.Path = filepath.Join(t.TempDir(), "oauth-dcr.db")
	cfg.Security.SessionCookieName = "test_session"
	cfg.Security.SessionCookieSecure = false
	cfg.Security.CSRFEnabled = true
	cfg.Security.OAuthEnabled = true
	cfg.Security.OAuthIssuer = "https://crm.example.com"
	app, err := New(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	handler := app.Handler()

	// 1. Unauthenticated RFC 7591 DCR with no CSRF cookie, extra metadata fields,
	// standard OIDC/offline_access hints, and confidential=true must return 201 public client.
	dcrBody := `{
		"client_name": "External Connector",
		"redirect_uris": ["https://connector.example/oauth/callback"],
		"grant_types": ["authorization_code", "refresh_token"],
		"response_types": ["code"],
		"token_endpoint_auth_method": "none",
		"client_uri": "https://connector.example",
		"software_id": "connector-v1",
		"scope": "companies:read offline_access",
		"confidential": true
	}`
	req := httptest.NewRequest(http.MethodPost, "https://crm.example.com/oauth/register", strings.NewReader(dcrBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("unauthenticated /oauth/register failed: %d %s", w.Code, w.Body.String())
	}
	var reg struct {
		ClientID                string   `json:"client_id"`
		ClientSecret            string   `json:"client_secret"`
		Scope                   string   `json:"scope"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
		ResponseTypes           []string `json:"response_types"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reg); err != nil {
		t.Fatal(err)
	}
	if reg.ClientID == "" || reg.ClientSecret != "" || reg.TokenEndpointAuthMethod != "none" || reg.Scope != "companies:read" {
		t.Fatalf("unexpected DCR response: %+v", reg)
	}

	// Admin scope must still be rejected for unauthenticated DCR.
	badReq := httptest.NewRequest(http.MethodPost, "https://crm.example.com/oauth/register", strings.NewReader(`{"redirect_uris":["https://connector.example/cb"],"scope":"admin:read"}`))
	badReq.Header.Set("Content-Type", "application/json")
	badW := httptest.NewRecorder()
	handler.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusBadRequest {
		t.Fatalf("admin scope accepted on DCR: %d %s", badW.Code, badW.Body.String())
	}

	// Login owner (ws1) and create a company.
	loginAndCreateCompany := func(email, password, company string) *http.Cookie {
		t.Helper()
		lr := httptest.NewRequest(http.MethodPost, "https://crm.example.com/api/v1/auth/login", strings.NewReader(`{"email":"`+email+`","password":"`+password+`"}`))
		lr.Header.Set("Content-Type", "application/json")
		lw := httptest.NewRecorder()
		handler.ServeHTTP(lw, lr)
		if lw.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", lw.Code, lw.Body.String())
		}
		var sess, csrf *http.Cookie
		for _, c := range lw.Result().Cookies() {
			if c.Name == "test_session" {
				sess = c
			}
			if c.Name == "csrf_token" {
				csrf = c
			}
		}
		cr := httptest.NewRequest(http.MethodPost, "https://crm.example.com/api/v1/companies/create", strings.NewReader(`{"name":"`+company+`"}`))
		cr.Header.Set("Content-Type", "application/json")
		cr.AddCookie(sess)
		cr.AddCookie(csrf)
		cr.Header.Set("X-CSRF-Token", csrf.Value)
		cw := httptest.NewRecorder()
		handler.ServeHTTP(cw, cr)
		if cw.Code != http.StatusCreated {
			t.Fatalf("create company failed: %d %s", cw.Code, cw.Body.String())
		}
		return sess
	}
	sess1 := loginAndCreateCompany("owner@example.com", "test-password-123", "Alpha Corp")

	// Also register a second workspace user.
	regUserReq := httptest.NewRequest(http.MethodPost, "https://crm.example.com/api/v1/auth/register", strings.NewReader(`{"name":"Other","email":"other@example.com","password":"other-password-123"}`))
	regUserReq.Header.Set("Content-Type", "application/json")
	regUserW := httptest.NewRecorder()
	handler.ServeHTTP(regUserW, regUserReq)
	if regUserW.Code != http.StatusCreated && regUserW.Code != http.StatusOK {
		t.Fatalf("second user register failed: %d %s", regUserW.Code, regUserW.Body.String())
	}
	sess2 := loginAndCreateCompany("other@example.com", "other-password-123", "Beta Corp")

	// Owner-registered client in ws1 must remain inaccessible to ws2.
	csrfGet := httptest.NewRequest(http.MethodGet, "https://crm.example.com/health", nil)
	csrfW := httptest.NewRecorder()
	handler.ServeHTTP(csrfW, csrfGet)
	var csrfCookie *http.Cookie
	for _, c := range csrfW.Result().Cookies() {
		if c.Name == "csrf_token" {
			csrfCookie = c
		}
	}
	ownedReq := httptest.NewRequest(http.MethodPost, "https://crm.example.com/oauth/register", strings.NewReader(`{"client_name":"Owned","redirect_uris":["https://connector.example/cb"],"scopes":["companies:read"]}`))
	ownedReq.Header.Set("Content-Type", "application/json")
	ownedReq.AddCookie(sess1)
	ownedReq.AddCookie(csrfCookie)
	ownedReq.Header.Set("X-CSRF-Token", csrfCookie.Value)
	ownedW := httptest.NewRecorder()
	handler.ServeHTTP(ownedW, ownedReq)
	if ownedW.Code != http.StatusCreated {
		t.Fatalf("owner register failed: %d %s", ownedW.Code, ownedW.Body.String())
	}
	var ownedReg struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal(ownedW.Body.Bytes(), &ownedReg)

	verifier := "pkce-verifier-012345678901234567890123456789012345"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	crossAuth := httptest.NewRequest(http.MethodGet, "https://crm.example.com/oauth/authorize?client_id="+url.QueryEscape(ownedReg.ClientID)+"&redirect_uri="+url.QueryEscape("https://connector.example/cb")+"&response_type=code&code_challenge="+challenge+"&code_challenge_method=S256", nil)
	crossAuth.AddCookie(sess2)
	crossW := httptest.NewRecorder()
	handler.ServeHTTP(crossW, crossAuth)
	if crossW.Code != http.StatusBadRequest {
		t.Fatalf("ws2 authorized ws1 client: %d %s", crossW.Code, crossW.Body.String())
	}

	// Helper: authorize unbound DCR client, verify missing consent_token returns 403, exchange token, call /mcp.
	consentRe := regexp.MustCompile(`name="consent_token" value="([^"]+)"`)
	authorizeAndList := func(sess *http.Cookie, wantCompany, forbidCompany string) {
		t.Helper()
		q := url.Values{
			"client_id":             {reg.ClientID},
			"redirect_uri":          {"https://connector.example/oauth/callback"},
			"response_type":         {"code"},
			"code_challenge":        {challenge},
			"code_challenge_method": {"S256"},
		}
		getAuthReq := httptest.NewRequest(http.MethodGet, "https://crm.example.com/oauth/authorize?"+q.Encode(), nil)
		getAuthReq.AddCookie(sess)
		getAuthW := httptest.NewRecorder()
		handler.ServeHTTP(getAuthW, getAuthReq)
		if getAuthW.Code != http.StatusOK || !strings.Contains(getAuthW.Body.String(), "companies:read") {
			t.Fatalf("consent screen missing default scope: %d %s", getAuthW.Code, getAuthW.Body.String())
		}
		csp := getAuthW.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "form-action 'self' https://connector.example") || !strings.Contains(csp, "default-src 'none'") {
			t.Fatalf("consent CSP must allow callback origin in form-action: %q", csp)
		}
		m := consentRe.FindStringSubmatch(getAuthW.Body.String())
		if len(m) != 2 {
			t.Fatalf("missing consent_token in HTML")
		}
		var consentCookie *http.Cookie
		for _, c := range getAuthW.Result().Cookies() {
			if c.Name == "oauth_consent" {
				consentCookie = c
			}
		}

		// Missing consent_token must still fail 403.
		badPost := httptest.NewRequest(http.MethodPost, "https://crm.example.com/oauth/authorize", strings.NewReader("decision=approve"))
		badPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		badPost.AddCookie(sess)
		badPostW := httptest.NewRecorder()
		handler.ServeHTTP(badPostW, badPost)
		if badPostW.Code != http.StatusForbidden {
			t.Fatalf("POST /oauth/authorize without consent_token accepted: %d", badPostW.Code)
		}

		form := url.Values{"consent_token": {m[1]}, "decision": {"approve"}}
		postAuth := httptest.NewRequest(http.MethodPost, "https://crm.example.com/oauth/authorize", strings.NewReader(form.Encode()))
		postAuth.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		postAuth.AddCookie(sess)
		postAuth.AddCookie(consentCookie)
		postAuthW := httptest.NewRecorder()
		handler.ServeHTTP(postAuthW, postAuth)
		if postAuthW.Code != http.StatusFound {
			t.Fatalf("approve failed: %d %s", postAuthW.Code, postAuthW.Body.String())
		}
		loc, err := url.Parse(postAuthW.Header().Get("Location"))
		if err != nil || loc.Query().Get("code") == "" {
			t.Fatalf("missing auth code redirect: %q %v", postAuthW.Header().Get("Location"), err)
		}

		// Exchange auth code without CSRF cookie.
		tokForm := url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {loc.Query().Get("code")},
			"redirect_uri":  {"https://connector.example/oauth/callback"},
			"client_id":     {reg.ClientID},
			"code_verifier": {verifier},
		}
		tokReq := httptest.NewRequest(http.MethodPost, "https://crm.example.com/oauth/token", strings.NewReader(tokForm.Encode()))
		tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokW := httptest.NewRecorder()
		handler.ServeHTTP(tokW, tokReq)
		if tokW.Code != http.StatusOK {
			t.Fatalf("token exchange failed: %d %s", tokW.Code, tokW.Body.String())
		}
		var tok struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(tokW.Body.Bytes(), &tok); err != nil || tok.AccessToken == "" {
			t.Fatalf("bad token response: %s %v", tokW.Body.String(), err)
		}

		// Call /mcp with Bearer token and NO CSRF cookie.
		mcpReq := httptest.NewRequest(http.MethodPost, "https://crm.example.com/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"companies.list","arguments":{}}}`))
		mcpReq.Header.Set("Content-Type", "application/json")
		mcpReq.Header.Set("Accept", "application/json, text/event-stream")
		mcpReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		mcpReq.Header.Set("MCP-Protocol-Version", "2025-03-26")
		mcpW := httptest.NewRecorder()
		handler.ServeHTTP(mcpW, mcpReq)
		if mcpW.Code != http.StatusOK || !strings.Contains(mcpW.Body.String(), wantCompany) || strings.Contains(mcpW.Body.String(), forbidCompany) {
			t.Fatalf("unexpected /mcp response for %s: %d %s", wantCompany, mcpW.Code, mcpW.Body.String())
		}
	}
	authorizeAndList(sess1, "Alpha Corp", "Beta Corp")
	authorizeAndList(sess2, "Beta Corp", "Alpha Corp")
}
