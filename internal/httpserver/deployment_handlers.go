// Package httpserver — admin proxy handlers for the host-side TORQ updater daemon.
package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"crm.local/internal/jsonutil"
)

const maxUpdaterResponseBytes = 2 << 20 // 2 MiB

// DeploymentHandler proxies authenticated administrator requests to the
// optional host-side torq-updater service.
type DeploymentHandler struct {
	updaterURL     string
	updaterToken   string
	currentVersion string
	currentGitSHA  string
	currentBuildID string
	client         *http.Client
}

// NewDeploymentHandler creates a handler bound to the configured updater URL and token.
func NewDeploymentHandler(updaterURL, updaterToken, version, gitSHA, buildID string) *DeploymentHandler {
	return &DeploymentHandler{
		updaterURL:     strings.TrimRight(strings.TrimSpace(updaterURL), "/"),
		updaterToken:   strings.TrimSpace(updaterToken),
		currentVersion: version,
		currentGitSHA:  gitSHA,
		currentBuildID: buildID,
		client: &http.Client{
			Timeout: 25 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (h *DeploymentHandler) configured() bool {
	return h.updaterURL != "" && h.updaterToken != ""
}

func (h *DeploymentHandler) baseFields() map[string]any {
	return map[string]any{
		"configured":       h.configured(),
		"current_version":  h.currentVersion,
		"current_git_sha":  h.currentGitSHA,
		"current_build_id": h.currentBuildID,
	}
}

// Status returns the current runtime version and updater deployment state/logs.
func (h *DeploymentHandler) Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.configured() {
		jsonutil.Write(w, http.StatusOK, h.baseFields())
		return
	}
	since := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("since")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			since = n
		}
	}
	target := h.updaterURL + "/v1/status?since=" + strconv.Itoa(since)
	statusCode, payload, err := h.doJSON(r, http.MethodGet, target, nil)
	if err != nil {
		jsonutil.Error(w, http.StatusBadGateway, "updater_unreachable", "Updater service is unreachable. Confirm torq-updater is running on the VPS.")
		return
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		jsonutil.Error(w, http.StatusBadGateway, "updater_auth_failed", "Updater service rejected CRM_UPDATER_TOKEN.")
		return
	}
	if statusCode < 200 || statusCode >= 300 {
		jsonutil.Write(w, statusCode, h.mergeError(payload, "Updater status request failed."))
		return
	}
	var merged map[string]any
	if err := json.Unmarshal(payload, &merged); err != nil || merged == nil {
		jsonutil.Error(w, http.StatusBadGateway, "updater_bad_response", "Updater returned an invalid response.")
		return
	}
	merged["configured"] = true
	merged["running_server_version"] = h.currentVersion
	merged["running_server_git_sha"] = h.currentGitSHA
	merged["running_server_build_id"] = h.currentBuildID
	jsonutil.Write(w, http.StatusOK, merged)
}

// Check asks the updater daemon to fetch remote tags/commits without modifying the running app.
func (h *DeploymentHandler) Check(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.configured() {
		jsonutil.Error(w, http.StatusConflict, "updater_not_configured", "One-click updates are not configured. Set CRM_UPDATER_URL and CRM_UPDATER_TOKEN.")
		return
	}
	statusCode, payload, err := h.doJSON(r, http.MethodPost, h.updaterURL+"/v1/check", nil)
	if err != nil {
		jsonutil.Error(w, http.StatusBadGateway, "updater_unreachable", "Updater service is unreachable. Confirm torq-updater is running on the VPS.")
		return
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		jsonutil.Error(w, http.StatusBadGateway, "updater_auth_failed", "Updater service rejected CRM_UPDATER_TOKEN.")
		return
	}
	h.forwardJSON(w, statusCode, payload, "Failed to check for updates.")
}

// Update triggers an asynchronous one-click update on the host updater daemon.
func (h *DeploymentHandler) Update(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if !h.configured() {
		jsonutil.Error(w, http.StatusConflict, "updater_not_configured", "One-click updates are not configured. Set CRM_UPDATER_URL and CRM_UPDATER_TOKEN.")
		return
	}
	var reqBody struct {
		Force bool `json:"force"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&reqBody)
	}
	encoded, _ := json.Marshal(reqBody)
	statusCode, payload, err := h.doJSON(r, http.MethodPost, h.updaterURL+"/v1/update", encoded)
	if err != nil {
		jsonutil.Error(w, http.StatusBadGateway, "updater_unreachable", "Updater service is unreachable. Confirm torq-updater is running on the VPS.")
		return
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		jsonutil.Error(w, http.StatusBadGateway, "updater_auth_failed", "Updater service rejected CRM_UPDATER_TOKEN.")
		return
	}
	h.forwardJSON(w, statusCode, payload, "Failed to start application update.")
}

func (h *DeploymentHandler) doJSON(r *http.Request, method, target string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(r.Context(), method, target, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+h.updaterToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdaterResponseBytes))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, data, nil
}

func (h *DeploymentHandler) forwardJSON(w http.ResponseWriter, statusCode int, payload []byte, fallbackMsg string) {
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil || decoded == nil {
		if statusCode >= 400 {
			jsonutil.Error(w, statusCode, "updater_error", fallbackMsg)
			return
		}
		jsonutil.Error(w, http.StatusBadGateway, "updater_bad_response", "Updater returned an invalid response.")
		return
	}
	if statusCode >= 400 {
		jsonutil.Write(w, statusCode, h.mergeError(payload, fallbackMsg))
		return
	}
	if statusCode == http.StatusOK {
		decoded["configured"] = true
	}
	jsonutil.Write(w, statusCode, decoded)
}

func (h *DeploymentHandler) mergeError(payload []byte, fallback string) map[string]any {
	var obj map[string]any
	if json.Unmarshal(payload, &obj) == nil {
		if msg, ok := obj["error"].(string); ok && strings.TrimSpace(msg) != "" {
			return map[string]any{"error": map[string]any{"code": "updater_error", "message": msg}}
		}
	}
	return map[string]any{"error": map[string]any{"code": "updater_error", "message": fallback}}
}
