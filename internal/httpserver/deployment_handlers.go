// Package httpserver — admin proxy handlers for the host-side TORQ updater daemon.
package httpserver

import (
	"bytes"
	"encoding/json"
	"errors"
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
	releaseFeed    *ReleaseFeed
	client         *http.Client
}

// SetReleaseFeed attaches the cached GitHub Releases + CHANGELOG.md feed.
func (h *DeploymentHandler) SetReleaseFeed(feed *ReleaseFeed) { h.releaseFeed = feed }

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
	fields := map[string]any{
		"configured":       h.configured(),
		"current_version":  h.currentVersion,
		"current_git_sha":  h.currentGitSHA,
		"current_build_id": h.currentBuildID,
	}
	h.mergeReleaseFields(fields, false)
	return fields
}

func (h *DeploymentHandler) mergeReleaseFields(dst map[string]any, summary bool) {
	if h.releaseFeed == nil {
		return
	}
	snap := h.releaseFeed.Snapshot()
	dst["github_repo"] = snap.GitHubRepo
	dst["releases_last_checked_at"] = snap.LastCheckedAt
	if snap.CheckError != "" {
		dst["releases_error"] = snap.CheckError
	}
	if snap.LatestRelease != nil {
		dst["latest_release"] = snap.LatestRelease
	}
	if existing, _ := dst["update_available"].(bool); existing || snap.UpdateAvailable {
		dst["update_available"] = true
	} else {
		dst["update_available"] = false
	}
	if !summary {
		dst["changelog"] = snap.Changelog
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
	summary := r.URL.Query().Get("summary") == "1"
	if summary {
		since = 0
	}
	target := h.updaterURL + "/v1/status?since=" + strconv.Itoa(since)
	statusCode, payload, err := h.doJSON(r, http.MethodGet, target, nil)
	if err != nil {
		if summary {
			fields := h.baseFields()
			fields["updater_error"] = "Updater service is unreachable."
			jsonutil.Write(w, http.StatusOK, fields)
			return
		}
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
	if summary {
		delete(merged, "logs")
		delete(merged, "history")
	}
	h.mergeReleaseFields(merged, summary)
	jsonutil.Write(w, http.StatusOK, merged)
}

// Check asks the updater daemon and GitHub Releases feed to refresh without modifying the running app.
func (h *DeploymentHandler) Check(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if h.releaseFeed != nil {
		_ = h.releaseFeed.Refresh(r.Context(), true)
	}
	if !h.configured() {
		if h.releaseFeed != nil {
			jsonutil.Write(w, http.StatusOK, h.baseFields())
			return
		}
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
	var decoded map[string]any
	if statusCode >= 200 && statusCode < 300 && json.Unmarshal(payload, &decoded) == nil && decoded != nil {
		decoded["configured"] = true
		decoded["running_server_version"] = h.currentVersion
		decoded["running_server_git_sha"] = h.currentGitSHA
		decoded["running_server_build_id"] = h.currentBuildID
		h.mergeReleaseFields(decoded, false)
		jsonutil.Write(w, statusCode, decoded)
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
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if err := dec.Decode(&reqBody); err != nil && !errors.Is(err, io.EOF) {
			jsonutil.Error(w, http.StatusBadRequest, "invalid_body", "invalid JSON body")
			return
		} else if err == nil {
			var trailing any
			if terr := dec.Decode(&trailing); terr != nil && !errors.Is(terr, io.EOF) {
				jsonutil.Error(w, http.StatusBadRequest, "invalid_body", "unexpected trailing data")
				return
			}
		}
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
