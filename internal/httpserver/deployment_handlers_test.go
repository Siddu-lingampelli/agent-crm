package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeploymentHandlerUnconfigured(t *testing.T) {
	h := NewDeploymentHandler("", "", "0.1.0", "abcdef1", "dev")

	rec := httptest.NewRecorder()
	h.Status(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/deployment/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["configured"] != false || body["current_version"] != "0.1.0" {
		t.Fatalf("unexpected body: %+v", body)
	}

	rec = httptest.NewRecorder()
	h.Update(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/deployment/update", strings.NewReader(`{}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("unconfigured update status = %d, want 409", rec.Code)
	}
}

func TestDeploymentHandlerProxiesWithBearerAndForwardsConflict(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	var sawAuth, sawSince string
	updater := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		sawSince = r.URL.Query().Get("since")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/status":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"running":false,"current_version":"v0.1.0","logs":[],"next_since":4}`))
		case "/v1/update":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"an update is already in progress"}`))
		}
	}))
	defer updater.Close()

	h := NewDeploymentHandler(updater.URL, token, "0.1.0", "1111111", "build-1")

	rec := httptest.NewRecorder()
	h.Status(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/deployment/status?since=4", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if sawAuth != "Bearer "+token || sawSince != "4" {
		t.Fatalf("bad proxy forwarding: auth=%q since=%q", sawAuth, sawSince)
	}
	if strings.Contains(rec.Body.String(), token) {
		t.Fatalf("response leaked updater token")
	}

	rec = httptest.NewRecorder()
	h.Update(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/deployment/update", strings.NewReader(`{"force":true}`)))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already in progress") {
		t.Fatalf("expected 409 forwarded error, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestDeploymentHandlerSummaryOmitsLogsAndHistory(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	updater := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"running":false,"update_available":true,"current_version":"v0.1.0","logs":[{"index":0,"text":"x"}],"history":[{"id":"h1"}],"next_since":1}`))
	}))
	defer updater.Close()

	h := NewDeploymentHandler(updater.URL, token, "0.1.0", "1111111", "build-1")
	rec := httptest.NewRecorder()
	h.Status(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/deployment/status?summary=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("summary status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, hasLogs := body["logs"]; hasLogs {
		t.Fatalf("summary should omit logs")
	}
	if _, hasHistory := body["history"]; hasHistory {
		t.Fatalf("summary should omit history")
	}
	if body["update_available"] != true {
		t.Fatalf("expected update_available=true, got %+v", body)
	}
}
