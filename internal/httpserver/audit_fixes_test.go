package httpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"crm.local/internal/auth"
	"crm.local/internal/metrics"
	"crm.local/internal/permissions"
	"crm.local/internal/service/search"
)

func TestMailHandlerScopeDeniedReturns403(t *testing.T) {
	h := NewMailHandler(nil)
	rec := httptest.NewRecorder()
	h.handleError(rec, permissions.ErrScopeDenied)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for ErrScopeDenied, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestMailOAuthCallbackRejectsMissingOrMismatchedBindingCookie(t *testing.T) {
	h := NewMailHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mail/oauth/callback?code=abc&state=expected", nil)
	rec := httptest.NewRecorder()
	h.OAuthCallback(rec, req)
	if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "mail_error=") {
		t.Fatalf("expected redirect with mail_error when binding cookie missing, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/mail/oauth/callback?code=abc&state=expected", nil)
	req2.AddCookie(&http.Cookie{Name: "mail_oauth_state", Value: "different"})
	rec2 := httptest.NewRecorder()
	h.OAuthCallback(rec2, req2)
	if rec2.Code != http.StatusFound || !strings.Contains(rec2.Header().Get("Location"), "mail_error=") {
		t.Fatalf("expected redirect with mail_error when binding cookie mismatched, got %d %q", rec2.Code, rec2.Header().Get("Location"))
	}
}

func TestSearchHandlerEmptyQueryAndInvalidEntity(t *testing.T) {
	h := NewSearchHandler(search.New(nil), nil)
	actor := permissions.AuthContext{ActorType: "user", ActorID: "u1", WorkspaceID: "ws1", Scopes: auth.OwnerScopes()}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=", nil)
	req = req.WithContext(auth.WithAuth(req.Context(), actor))
	rec := httptest.NewRecorder()
	h.Search(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on empty query, got %d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if _, ok := payload["results"].([]any); !ok {
		t.Fatalf("expected JSON array for empty results, got %T (%s)", payload["results"], rec.Body.String())
	}

	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=acme&entities=bogus", nil)
	badReq = badReq.WithContext(auth.WithAuth(badReq.Context(), actor))
	badRec := httptest.NewRecorder()
	h.Search(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid entity, got %d (%s)", badRec.Code, badRec.Body.String())
	}
}

func TestLeadHandlerConvertedStatusReturns409(t *testing.T) {
	h := NewLeadHandler(nil, nil)
	for _, msg := range []string{
		"use lead conversion endpoint to convert a lead",
		"lead is unavailable or already converted",
	} {
		rec := httptest.NewRecorder()
		h.handleError(rec, fmt.Errorf("%s", msg))
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 for %q, got %d", msg, rec.Code)
		}
	}
}

func TestMetricsRoutePatternPreservedAcrossContextClone(t *testing.T) {
	reg := metrics.New()
	handler := reg.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloned := r.WithContext(r.Context())
		metrics.SetRoutePattern(cloned.Context(), "GET /api/v1/contacts")
		w.WriteHeader(http.StatusOK)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/contacts", nil))
	scrape := httptest.NewRecorder()
	reg.Handler(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(scrape.Body.String(), `route="GET /api/v1/contacts"`) {
		t.Fatalf("expected route label preserved across WithContext clone, got:\n%s", scrape.Body.String())
	}
}
