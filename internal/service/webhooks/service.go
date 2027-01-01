// Package webhooks implements outgoing webhook management.
package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"crm.local/internal/jobs"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/uuid"
)

// Service provides webhook business logic.
type Service struct {
	repo          *repository.WebhookRepository
	log           *slog.Logger
	encryptionKey string
	requireSealed bool
	allowedCIDRs  []string
	httpTimeout   time.Duration
	maxRespSize   int64
	jobPool       *jobs.Pool
}

// SetJobPool attaches the shared background job pool for asynchronous event delivery.
func (s *Service) SetJobPool(pool *jobs.Pool) { s.jobPool = pool }

// SetNetworkPolicy applies configured outbound CIDR allowlist, timeout, and body limits.
func (s *Service) SetNetworkPolicy(allowedCIDRs []string, timeout time.Duration, maxRespSize int64) {
	s.allowedCIDRs = allowedCIDRs
	if timeout > 0 {
		s.httpTimeout = timeout
	}
	if maxRespSize > 0 {
		s.maxRespSize = maxRespSize
	}
}

// New returns a webhook service.
func New(repo *repository.WebhookRepository, log *slog.Logger) *Service {
	return &Service{repo: repo, log: log}
}

// SetEncryptionKey supplies CRM_ENCRYPTION_KEY. Integration credentials and API
// keys are already sealed with it; the webhook signing secret was stored
// plaintext, so a backup download or a read of the row exposed a credential that
// lets a receiver's verifier be satisfied by an attacker.
func (s *Service) SetEncryptionKey(key string) { s.encryptionKey = key }

// SetRequireSealedSecrets rejects legacy plaintext signing secrets lacking "enc:v1:".
func (s *Service) SetRequireSealedSecrets(require bool) { s.requireSealed = require }

// sealSecret seals a signing secret for storage. Fails closed when CRM_ENCRYPTION_KEY is missing.
func (s *Service) sealSecret(plain string) (string, error) {
	if s.encryptionKey == "" {
		return "", fmt.Errorf("CRM_ENCRYPTION_KEY is required to store webhook signing secrets")
	}
	return security.SealCredentials(plain, s.encryptionKey)
}

// unsealSecret recovers a sealed signing secret (or legacy plaintext row lacking "enc:v1:" prefix
// when requireSealed is false). Returns an error on decrypt failure so ciphertext is never used as an HMAC key.
func (s *Service) unsealSecret(stored string) (string, error) {
	if stored == "" {
		return "", fmt.Errorf("webhook secret is missing")
	}
	if !strings.HasPrefix(stored, "enc:v1:") {
		if s.requireSealed {
			return "", fmt.Errorf("webhook secret must be encrypted (enc:v1:); rotate this webhook secret")
		}
		return stored, nil
	}
	if s.encryptionKey == "" {
		return "", fmt.Errorf("CRM_ENCRYPTION_KEY is required to decrypt webhook secret")
	}
	plain, err := security.UnsealCredentials(stored, s.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("decrypt webhook secret: %w", err)
	}
	return plain, nil
}

// CreateInput is the input for creating a webhook.
type CreateInput struct {
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Secret string   `json:"secret"`
	Status string   `json:"status,omitempty"`
}

// Create creates a webhook.
func (s *Service) Create(ctx context.Context, actor permissions.AuthContext, in CreateInput) (*model.Webhook, error) {
	if err := permissions.Authorize(actor, "webhooks:write"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("name required")
	}
	if strings.TrimSpace(in.URL) == "" {
		return nil, fmt.Errorf("url required")
	}
	if len(in.Events) == 0 {
		return nil, fmt.Errorf("at least one event required")
	}
	if strings.TrimSpace(in.Secret) == "" {
		return nil, fmt.Errorf("secret required")
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if err := validateWebhook(in.Name, in.URL, in.Events, in.Secret, in.Status); err != nil {
		return nil, err
	}
	// SSRF: reject private/loopback targets at write time (test path re-validates at send).
	if err := security.ValidateSSRFURL(in.URL, security.SecurityConfig{SSRFBlockPrivateIPs: true, SSRFAllowedCIDRs: s.allowedCIDRs}); err != nil {
		return nil, fmt.Errorf("webhook URL blocked by SSRF protection: %w", err)
	}

	now := time.Now().UTC()
	eventsJSON, _ := json.Marshal(in.Events)

	// The signing secret is stored sealed: it is a credential that lets anyone
	// holding it produce a signature the receiver will accept, so it must not sit
	// in plaintext where a backup download or direct row read can recover it.
	sealedSecret, err := s.sealSecret(in.Secret)
	if err != nil {
		return nil, fmt.Errorf("seal webhook secret: %w", err)
	}

	webhook := &model.Webhook{
		ID:          uuid.New(),
		WorkspaceID: actor.WorkspaceID,
		Name:        in.Name,
		URL:         in.URL,
		Events:      string(eventsJSON),
		Secret:      sealedSecret,
		Status:      in.Status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.repo.Create(ctx, webhook); err != nil {
		return nil, fmt.Errorf("create webhook: %w", err)
	}

	s.log.Info("webhook created", "id", webhook.ID, "actor", actor.ActorID)
	webhook.Secret = ""
	return webhook, nil
}

// Get returns a webhook by ID.
func (s *Service) Get(ctx context.Context, actor permissions.AuthContext, id string) (*model.Webhook, error) {
	if err := permissions.Authorize(actor, "webhooks:read"); err != nil {
		return nil, err
	}
	webhook, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if webhook == nil || webhook.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	// Never hand the signing secret back to a caller. The model tag json:"-"
	// suppresses it on the wire, but returning the loaded row still puts the
	// (now sealed) value in memory that any code path can log or marshal.
	webhook.Secret = ""
	return webhook, nil
}

// ListInput holds pagination and filter params.
type ListInput struct {
	WorkspaceID string `json:"workspace_id"`
	Query       string `json:"q"`
	Status      string `json:"status"`
	Limit       int    `json:"limit"`
	Offset      int    `json:"offset"`
	Sort        string `json:"sort"`
	Order       string `json:"order"`
}

// List returns a page of webhooks. The signing secret is stripped, matching Get.
func (s *Service) List(ctx context.Context, actor permissions.AuthContext, in ListInput) ([]model.Webhook, error) {
	if err := permissions.Authorize(actor, "webhooks:read"); err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx, repository.WebhookListOptions{
		WorkspaceID: actor.WorkspaceID,
		Query:       in.Query,
		Status:      in.Status,
		Limit:       in.Limit,
		Offset:      in.Offset,
		Sort:        in.Sort,
		Order:       in.Order,
	})
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Secret = ""
	}
	return items, nil
}

// UpdateInput holds updatable fields.
type UpdateInput struct {
	Name   *string  `json:"name,omitempty"`
	URL    *string  `json:"url,omitempty"`
	Events []string `json:"events,omitempty"`
	Secret *string  `json:"secret,omitempty"`
	Status *string  `json:"status,omitempty"`
}

// Update modifies a webhook.
func (s *Service) Update(ctx context.Context, actor permissions.AuthContext, id string, in UpdateInput) (*model.Webhook, error) {
	if err := permissions.Authorize(actor, "webhooks:write"); err != nil {
		return nil, err
	}
	webhook, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if webhook == nil || webhook.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}

	if in.Name != nil {
		webhook.Name = *in.Name
	}
	if in.URL != nil {
		webhook.URL = *in.URL
	}
	if in.Events != nil {
		eventsJSON, _ := json.Marshal(in.Events)
		webhook.Events = string(eventsJSON)
	}
	if in.Secret != nil {
		if strings.TrimSpace(*in.Secret) == "" {
			return nil, fmt.Errorf("secret required")
		}
		// Stored sealed, so a new secret must be sealed too; validation runs on
		// the plaintext the caller supplied, not on the ciphertext.
		sealed, err := s.sealSecret(*in.Secret)
		if err != nil {
			return nil, fmt.Errorf("seal webhook secret: %w", err)
		}
		webhook.Secret = sealed
	}
	// Everything below reads what will be persisted, so work from the plaintext
	// form of the secret for validation.
	secret, err := s.unsealSecret(webhook.Secret)
	if err != nil {
		return nil, fmt.Errorf("unseal webhook secret: %w", err)
	}
	if in.Status != nil {
		webhook.Status = *in.Status
	}

	webhook.UpdatedAt = time.Now().UTC()
	var events []string
	_ = json.Unmarshal([]byte(webhook.Events), &events)
	if err := validateWebhook(webhook.Name, webhook.URL, events, secret, webhook.Status); err != nil {
		return nil, err
	}
	// SSRF: validate on update as well (URL may have changed).
	if err := security.ValidateSSRFURL(webhook.URL, security.SecurityConfig{SSRFBlockPrivateIPs: true, SSRFAllowedCIDRs: s.allowedCIDRs}); err != nil {
		return nil, fmt.Errorf("webhook URL blocked by SSRF protection: %w", err)
	}

	if err := s.repo.Update(ctx, webhook); err != nil {
		return nil, fmt.Errorf("update webhook: %w", err)
	}

	s.log.Info("webhook updated", "id", webhook.ID, "actor", actor.ActorID)
	webhook.Secret = ""
	return webhook, nil
}

func validateWebhook(name, rawURL string, events []string, secret, status string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return &repository.ValidationError{Message: "webhook URL must use HTTP or HTTPS and contain no credentials"}
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(secret) == "" || len(events) == 0 {
		return &repository.ValidationError{Message: "webhook name, secret and events are required"}
	}
	if status != "active" && status != "inactive" && status != "disabled" {
		return &repository.ValidationError{Message: "invalid webhook status"}
	}
	return nil
}

// Archive soft-deletes a webhook.
func (s *Service) Archive(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "webhooks:write"); err != nil {
		return err
	}
	webhook, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if webhook == nil || webhook.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.repo.Archive(ctx, id, now); err != nil {
		return fmt.Errorf("archive webhook: %w", err)
	}

	s.log.Info("webhook archived", "id", id, "actor", actor.ActorID)
	return nil
}

// RecordTrigger records a webhook trigger attempt.
func (s *Service) RecordTrigger(ctx context.Context, id string, success bool, errorMsg string) error {
	return s.repo.RecordTrigger(ctx, id, success, errorMsg)
}

// Dispatch asynchronously delivers a CRM domain event to all enabled webhooks
// in workspaceID subscribed to event (or "*").
func (s *Service) Dispatch(ctx context.Context, workspaceID, event string, data map[string]any) {
	if workspaceID == "" || event == "" {
		return
	}
	hooks, err := s.repo.List(ctx, repository.WebhookListOptions{
		WorkspaceID: workspaceID,
		Status:      "active",
		Limit:       100,
	})
	if err != nil {
		s.log.Warn("list webhooks for dispatch", "workspace_id", workspaceID, "event", event, "error", err)
		return
	}
	for i := range hooks {
		hook := hooks[i]
		if !webhookMatchesEvent(strings.Split(hook.Events, ","), event) {
			continue
		}
		payload := map[string]any{
			"event":   event,
			"webhook": hook.ID,
			"time":    time.Now().UTC().Format(time.RFC3339),
			"data":    data,
		}
		deliver := func(jobCtx context.Context) error {
			if err := s.deliverWebhook(jobCtx, &hook, payload); err != nil {
				s.log.Warn("webhook delivery failed", "id", hook.ID, "event", event, "error", err)
				return err
			}
			return nil
		}
		if s.jobPool != nil {
			if err := s.jobPool.EnqueueErr(ctx, "webhook.deliver", deliver); err != nil {
				s.log.Warn("enqueue webhook delivery failed", "id", hook.ID, "event", event, "error", err)
			}
		} else {
			go func() {
				bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_ = deliver(bgCtx)
			}()
		}
	}
}

func webhookMatchesEvent(subscribed []string, event string) bool {
	for _, ev := range subscribed {
		ev = strings.TrimSpace(ev)
		if ev == "*" || ev == event {
			return true
		}
		if strings.HasSuffix(ev, ".*") && strings.HasPrefix(event, strings.TrimSuffix(ev, "*")) {
			return true
		}
	}
	return false
}

func (s *Service) deliverWebhook(ctx context.Context, webhook *model.Webhook, payload map[string]any) error {
	secConfig := security.SecurityConfig{
		SSRFBlockPrivateIPs: true,
		SSRFAllowedCIDRs:    s.allowedCIDRs,
	}
	if err := security.ValidateSSRFURL(webhook.URL, secConfig); err != nil {
		s.log.Warn("webhook blocked by SSRF protection", "id", webhook.ID, "url", webhook.URL, "error", err)
		return fmt.Errorf("webhook URL blocked by SSRF protection: %w", err)
	}

	timeout := s.httpTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	maxResp := s.maxRespSize
	if maxResp <= 0 {
		maxResp = 1024 * 1024
	}
	client := security.SecureHTTPClient(security.SecureHTTPClientConfig{
		Timeout:         timeout,
		BlockPrivateIPs: true,
		AllowedCIDRs:    s.allowedCIDRs,
		MaxResponseSize: maxResp,
	})

	secret, err := s.unsealSecret(webhook.Secret)
	if err != nil {
		return err
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal webhook payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook.URL, strings.NewReader(string(jsonPayload)))
	if err != nil {
		return fmt.Errorf("create webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "CRM-Webhook/1.0")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(jsonPayload)
	req.Header.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))

	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		_ = s.repo.RecordTrigger(recCtx, webhook.ID, false, err.Error())
		cancel()
		return fmt.Errorf("webhook request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("webhook returned HTTP %d", resp.StatusCode)
		recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		_ = s.repo.RecordTrigger(recCtx, webhook.ID, false, msg)
		cancel()
		return fmt.Errorf("%s", msg)
	}
	recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	_ = s.repo.RecordTrigger(recCtx, webhook.ID, true, "")
	cancel()
	return nil
}

// Test sends a test webhook payload.
func (s *Service) Test(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "webhooks:write"); err != nil {
		return err
	}
	webhook, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if webhook == nil || webhook.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}

	testPayload := map[string]any{
		"event":   "webhook.test",
		"webhook": webhook.ID,
		"time":    time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.deliverWebhook(ctx, webhook, testPayload); err != nil {
		return err
	}
	s.log.Info("webhook test sent", "id", id, "actor", actor.ActorID)
	return nil
}

func (s *Service) ListPage(ctx context.Context, actor permissions.AuthContext, in ListInput) (repository.Page[model.Webhook], error) {
	items, err := s.List(ctx, actor, in)
	if err != nil {
		return repository.Page[model.Webhook]{}, err
	}
	total, err := s.repo.Count(ctx, repository.WebhookListOptions{WorkspaceID: actor.WorkspaceID, Query: in.Query, Status: in.Status})
	if err != nil {
		return repository.Page[model.Webhook]{}, err
	}
	return repository.NewPage(items, total, repository.ClampLimit(in.Limit), max(0, in.Offset)), nil
}
