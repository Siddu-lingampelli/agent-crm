// Package email implements email sending, drafts, history, and provider abstraction.
package email

import (
	"context"
	"crm.local/internal/jobs"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"sync"
	"time"

	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/uuid"
)

// SMTPConfig holds SMTP server configuration.
type SMTPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	UseTLS   bool   `json:"use_tls"`
}

// Tracker is implemented by the mail service to add engagement tracking
// (open pixel + click redirects) to outbound emails at send time.
type Tracker interface {
	EnsureTracking(ctx context.Context, workspaceID, emailID string) (string, error)
	SetAllowedClickTargets(ctx context.Context, emailID string, targets []string) error
	InjectPixel(bodyHTML, token string) string
	RewriteLinks(token, bodyHTML string) string
}

// Service provides email business logic.
type Service struct {
	repo         *repository.EmailRepository
	log          *slog.Logger
	smtpConfig   *SMTPConfig
	approvalReq  bool
	mu           sync.RWMutex
	jobPool      *jobs.Pool
	tracker      Tracker
	smtpResolver func(context.Context, string) (*SMTPConfig, error)
	allowedCIDRs []string
}

// SetAllowedCIDRs configures merged SSRF-allowlisted CIDRs for SMTP dials.
func (s *Service) SetAllowedCIDRs(cidrs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowedCIDRs = append([]string(nil), cidrs...)
}

// RecoverStuck marks orphaned sending rows failed on startup.
func (s *Service) RecoverStuck(ctx context.Context) {
	if n, err := s.repo.RecoverStuckSending(ctx); err != nil {
		s.log.Warn("recover stuck sending emails failed", "error", err)
	} else if n > 0 {
		s.log.Warn("recovered stuck sending emails", "count", n)
	}
}

// StartPoller drains queued outbound emails onto the job pool so approved rows
// survive restarts or transient enqueue gaps.
func (s *Service) StartPoller(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.drainQueued(ctx)
			}
		}
	}()
}

func (s *Service) drainQueued(ctx context.Context) {
	s.mu.RLock()
	pool := s.jobPool
	s.mu.RUnlock()
	if pool == nil {
		return
	}
	queued, err := s.repo.ListQueued(ctx, 25)
	if err != nil {
		s.log.Warn("list queued emails failed", "error", err)
		return
	}
	for i := range queued {
		if ctx.Err() != nil {
			return
		}
		em := queued[i]
		if err := s.enqueueEmail(ctx, &em); err != nil {
			s.log.Debug("queued email enqueue skipped", "id", em.ID, "error", err)
		}
	}
}

// New returns an email service.
func New(repo *repository.EmailRepository, log *slog.Logger) *Service {
	return &Service{
		repo:        repo,
		log:         log,
		approvalReq: true, // Require human approval for agent-generated emails
	}
}

// SetSMTPConfig configures the SMTP connection.
func (s *Service) SetSMTPConfig(cfg SMTPConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.smtpConfig = &cfg
}

// SetSMTPResolver configures a workspace-aware fallback when no server-wide
// SMTP settings are present (for example, using a connected Gmail inbox).
func (s *Service) SetSMTPResolver(resolve func(context.Context, string) (*SMTPConfig, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.smtpResolver = resolve
}

// GetSMTPConfig returns the current SMTP configuration (without password).
func (s *Service) GetSMTPConfig() *SMTPConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.smtpConfig == nil {
		return nil
	}
	return &SMTPConfig{
		Host:     s.smtpConfig.Host,
		Port:     s.smtpConfig.Port,
		Username: s.smtpConfig.Username,
		From:     s.smtpConfig.From,
		UseTLS:   s.smtpConfig.UseTLS,
	}
}

// CreateDraft creates an email draft.
func (s *Service) CreateDraft(ctx context.Context, actor permissions.AuthContext, in CreateDraftInput) (*model.Email, error) {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.To) == "" {
		return nil, fmt.Errorf("recipient required")
	}
	if strings.TrimSpace(in.Subject) == "" {
		return nil, fmt.Errorf("subject required")
	}
	if strings.TrimSpace(in.Body) == "" && strings.TrimSpace(in.BodyHTML) == "" {
		return nil, fmt.Errorf("body required")
	}

	now := time.Now().UTC()
	email := &model.Email{
		ID:          uuid.New(),
		WorkspaceID: actor.WorkspaceID,
		To:          in.To,
		CC:          in.CC,
		BCC:         in.BCC,
		Subject:     in.Subject,
		Body:        in.Body,
		BodyHTML:    in.BodyHTML,
		Status:      "draft",
		Provider:    "smtp",
		RelatedType: in.RelatedType,
		RelatedID:   in.RelatedID,
		CreatedBy:   actor.ActorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.repo.Create(ctx, email); err != nil {
		return nil, fmt.Errorf("create draft: %w", err)
	}

	// Engagement tracking: mint the per-email token now (when the HTML body is
	// present) so the tracking row exists even if the later send fails, and the
	// UI can show the open/click links immediately.
	if t := s.trackerSnapshot(); t != nil && strings.TrimSpace(email.BodyHTML) != "" {
		if _, terr := t.EnsureTracking(ctx, email.WorkspaceID, email.ID); terr != nil {
			s.log.Warn("tracking setup failed", "email", email.ID, "error", terr)
		}
	}

	s.log.Info("email draft created", "id", email.ID, "actor", actor.ActorID)
	return email, nil
}

// CreateDraftInput is the input for creating an email draft.
type CreateDraftInput struct {
	To          string `json:"to"`
	CC          string `json:"cc,omitempty"`
	BCC         string `json:"bcc,omitempty"`
	Subject     string `json:"subject"`
	Body        string `json:"body,omitempty"`
	BodyHTML    string `json:"body_html,omitempty"`
	RelatedType string `json:"related_type,omitempty"`
	RelatedID   string `json:"related_id,omitempty"`
}

// Get returns an email by ID.
func (s *Service) Get(ctx context.Context, actor permissions.AuthContext, id string) (*model.Email, error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return nil, err
	}
	email, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if email == nil || email.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	return email, nil
}

// List returns a page of emails.
func (s *Service) List(ctx context.Context, actor permissions.AuthContext, in ListInput) (repository.Page[model.Email], error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return repository.Page[model.Email]{}, err
	}
	return s.repo.List(ctx, repository.EmailListOptions{
		WorkspaceID: actor.WorkspaceID,
		Query:       in.Query,
		Status:      in.Status,
		RelatedType: in.RelatedType,
		RelatedID:   in.RelatedID,
		Limit:       in.Limit,
		Offset:      in.Offset,
		Sort:        in.Sort,
		Order:       in.Order,
	})
}

// ListInput holds pagination and filter params.
type ListInput struct {
	Query       string `json:"q"`
	WorkspaceID string `json:"workspace_id"`
	Status      string `json:"status"`
	RelatedType string `json:"related_type"`
	RelatedID   string `json:"related_id"`
	Limit       int    `json:"limit"`
	Offset      int    `json:"offset"`
	Sort        string `json:"sort"`
	Order       string `json:"order"`
}

// Update modifies an email (draft only).
func (s *Service) Update(ctx context.Context, actor permissions.AuthContext, id string, in UpdateInput) (*model.Email, error) {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return nil, err
	}
	email, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if email == nil || email.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	if email.Status != "draft" {
		return nil, fmt.Errorf("can only update drafts")
	}

	applyUpdate(email, in)
	email.UpdatedAt = time.Now().UTC()

	if err := s.repo.Update(ctx, email); err != nil {
		return nil, fmt.Errorf("update email: %w", err)
	}

	s.log.Info("email draft updated", "id", email.ID, "actor", actor.ActorID)
	return email, nil
}

// UpdateInput holds updatable fields.
type UpdateInput struct {
	To       *string `json:"to,omitempty"`
	CC       *string `json:"cc,omitempty"`
	BCC      *string `json:"bcc,omitempty"`
	Subject  *string `json:"subject,omitempty"`
	Body     *string `json:"body,omitempty"`
	BodyHTML *string `json:"body_html,omitempty"`
}

// Delete removes a draft email.
func (s *Service) Delete(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return err
	}
	email, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if email == nil || email.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}
	if email.Status != "draft" {
		return fmt.Errorf("can only delete drafts")
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete email: %w", err)
	}

	s.log.Info("email draft deleted", "id", id, "actor", actor.ActorID)
	return nil
}

// Approve approves a draft for sending (human approval for agent-generated).
func (s *Service) Approve(ctx context.Context, actor permissions.AuthContext, id string) (*model.Email, error) {
	if err := permissions.Authorize(actor, "emails:send"); err != nil {
		return nil, err
	}
	if actor.ActorType != "user" {
		return nil, permissions.ErrScopeDenied
	}
	email, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if email == nil || email.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	if email.Status != "draft" {
		return nil, fmt.Errorf("can only approve drafts")
	}

	now := time.Now().UTC()
	email.Status = "queued"
	email.ApprovedBy = actor.ActorID
	email.ApprovedAt = &now
	email.UpdatedAt = now

	queued, err := s.repo.QueueForSending(ctx, email)
	if err != nil {
		return nil, err
	}
	if !queued {
		return nil, &repository.ValidationError{Message: "email is already queued or sending"}
	}

	if s.jobPool != nil {
		if err := s.enqueueEmail(ctx, email); err != nil {
			email.Status = "draft"
			email.ApprovedBy = ""
			email.ApprovedAt = nil
			email.UpdatedAt = time.Now().UTC()
			revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			_ = s.repo.Update(revertCtx, email)
			cancel()
			return nil, err
		}
	}

	s.log.Info("email approved", "id", email.ID, "actor", actor.ActorID)
	return email, nil
}

// Send queues an email for immediate sending (requires approval if agent-generated).
func (s *Service) Send(ctx context.Context, actor permissions.AuthContext, id string) (*model.Email, error) {
	if err := permissions.Authorize(actor, "emails:send"); err != nil {
		return nil, err
	}
	email, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if email == nil || email.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	if email.Status != "draft" && email.Status != "queued" {
		return nil, fmt.Errorf("can only send draft or queued emails")
	}

	// Check if approval is required
	if s.approvalReq && actor.ActorType == "agent" && email.ApprovedAt == nil {
		return nil, fmt.Errorf("email requires human approval before sending")
	}

	now := time.Now().UTC()
	wasDraft := email.Status == "draft"
	email.Status = "queued"
	if email.ApprovedAt == nil {
		email.ApprovedBy = actor.ActorID
		email.ApprovedAt = &now
	}
	email.UpdatedAt = now

	if wasDraft {
		queued, err := s.repo.QueueForSending(ctx, email)
		if err != nil {
			return nil, err
		}
		if !queued {
			return nil, &repository.ValidationError{Message: "email is already queued or sending"}
		}
	}

	if err := s.enqueueEmail(ctx, email); err != nil {
		if wasDraft {
			email.Status = "draft"
			email.ApprovedBy = ""
			email.ApprovedAt = nil
			email.UpdatedAt = time.Now().UTC()
			revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			_ = s.repo.Update(revertCtx, email)
			cancel()
		}
		return nil, err
	}

	s.log.Info("email queued for sending", "id", email.ID, "actor", actor.ActorID)
	return email, nil
}

// sendEmail sends the email via SMTP.
func (s *Service) sendEmail(ctx context.Context, email *model.Email) {
	cfg, err := s.smtpConfigFor(ctx, email.WorkspaceID)
	if err != nil {
		// Resolver errors (e.g. "needs SMTP OAuth support") are permanent
		// configuration problems, not transient send failures: record the
		// error without burning a retry so the email stays requeueable.
		s.markConfigFailed(ctx, email, err.Error())
		return
	}
	if cfg == nil {
		s.markConfigFailed(ctx, email, "SMTP not configured. Connect a supported inbox or configure CRM_SMTP_HOST.")
		return
	}

	claimed, err := s.repo.ClaimForSending(ctx, email.ID)
	if err != nil || !claimed {
		return
	}
	email.Status = "sending"

	if err := s.doSend(ctx, email, cfg); err != nil {
		s.markFailed(ctx, email, err.Error())
		return
	}

	now := time.Now().UTC()
	email.Status = "sent"
	email.SentAt = &now
	email.FailedAt = nil
	email.ErrorMessage = ""
	email.UpdatedAt = now
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.Update(updateCtx, email); err != nil {
		s.log.Error("failed to update email status to sent", "error", err)
	}

	s.log.Info("email sent successfully", "id", email.ID)
}

// doSend performs the actual SMTP send.
func (s *Service) doSend(ctx context.Context, email *model.Email, cfg *SMTPConfig) error {
	if cfg == nil {
		return fmt.Errorf("SMTP not configured")
	}
	from := cfg.From
	if from == "" {
		from = cfg.Username
	}
	if err := validateHeaders(from, email.To, email.CC, email.BCC, email.Subject); err != nil {
		return err
	}
	to := parseAddresses(email.To)
	cc := parseAddresses(email.CC)
	bcc := parseAddresses(email.BCC)
	recipients := append(append(to, cc...), bcc...)
	// SSRF guard: resolve+validate once and dial the validated address, the
	// same policy as the IMAP path. Without this, a configured SMTP host that
	// resolves to a private/loopback address (or rebinds after validation)
	// would receive the mailbox credentials over PLAIN auth.
	conn, err := security.DialOutboundContext(ctx, "tcp", cfg.Host, cfg.Port, s.blockPrivateSMTP(), s.smtpAllowedCIDRs(), 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline := time.Now().Add(30 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	baseConn := conn
	stop := context.AfterFunc(ctx, func() { _ = baseConn.Close() })
	defer stop()
	tlsConfig := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	if cfg.UseTLS {
		secured := tls.Client(conn, tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return err
		}
		conn = secured
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if !cfg.UseTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP server must support TLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return err
		}
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return err
	}
	if err := client.Mail(sender.Address); err != nil {
		return err
	}
	for _, recipient := range recipients {
		address, err := mail.ParseAddress(recipient)
		if err != nil {
			return err
		}
		if err := client.Rcpt(address.Address); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	bodyHTML := email.BodyHTML
	if t := s.trackerSnapshot(); t != nil && bodyHTML != "" {
		if tok, terr := t.EnsureTracking(ctx, email.WorkspaceID, email.ID); terr == nil && tok != "" {
			// Record the real link targets first: the click-tracking endpoint
			// only redirects to URLs the recipient could actually click.
			if serr := t.SetAllowedClickTargets(ctx, email.ID, security.ExtractLinkTargets(bodyHTML)); serr != nil {
				s.log.Warn("tracking target allowlist not recorded", "email", email.ID, "error", serr)
			}
			bodyHTML = t.RewriteLinks(tok, bodyHTML)
			bodyHTML = t.InjectPixel(bodyHTML, tok)
		}
	}
	if _, err := writer.Write([]byte(buildMessage(from, to, cc, email.Subject, email.Body, bodyHTML))); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// markFailed marks an email as failed with retry logic.
func (s *Service) markFailed(ctx context.Context, email *model.Email, errMsg string) {
	email.RetryCount++
	markFailedStatus(email, errMsg)
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.Update(updateCtx, email); err != nil {
		s.log.Error("failed to update email status to failed", "error", err)
	}
}

// markConfigFailed records a permanent configuration error (no SMTP config,
// unsupported OAuth-only inbox) without incrementing RetryCount, so the
// email remains eligible for RetryFailed once the configuration is fixed.
func (s *Service) markConfigFailed(ctx context.Context, email *model.Email, errMsg string) {
	markFailedStatus(email, errMsg)
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.Update(updateCtx, email); err != nil {
		s.log.Error("failed to update email status to failed", "error", err)
	}
}

func markFailedStatus(email *model.Email, errMsg string) {
	email.ErrorMessage = errMsg
	email.FailedAt = ptrTime(time.Now().UTC())
	email.UpdatedAt = time.Now().UTC()
	email.Status = "failed"
}

// blockPrivateSMTP reports whether SMTP dials must reject private/loopback
// hosts. Mirrors the mail service's CRM_MAIL_ALLOW_PRIVATE_HOSTS opt-out so
// local development against a stub SMTP server keeps working.
func (s *Service) blockPrivateSMTP() bool {
	return os.Getenv("CRM_MAIL_ALLOW_PRIVATE_HOSTS") != "1"
}

// smtpAllowedCIDRs returns the SSRF allowlist for SMTP dials, preferring the
// merged allowlist injected from app config and falling back to env.
func (s *Service) smtpAllowedCIDRs() []string {
	s.mu.RLock()
	injected := append([]string(nil), s.allowedCIDRs...)
	s.mu.RUnlock()
	if len(injected) > 0 {
		return injected
	}
	var out []string
	for _, envKey := range []string{"CRM_SECURITY_SSRF_ALLOWED_CIDRS", "CRM_SECURITY_HTTP_CLIENT_ALLOWED_CIDRS"} {
		raw := strings.TrimSpace(os.Getenv(envKey))
		for part := range strings.SplitSeq(raw, ",") {
			if cidr := strings.TrimSpace(part); cidr != "" {
				out = append(out, cidr)
			}
		}
	}
	return out
}

// RetryFailed retries failed emails.
func (s *Service) RetryFailed(ctx context.Context, actor permissions.AuthContext) (int, error) {
	if err := permissions.Authorize(actor, "emails:send"); err != nil {
		return 0, err
	}

	emails, err := s.repo.ListFailed(ctx, actor.WorkspaceID)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, email := range emails {
		if email.RetryCount < 3 {
			if actor.ActorType == "agent" && email.ApprovedAt == nil {
				continue
			}
			email.Status = "queued"
			email.UpdatedAt = time.Now().UTC()
			queued, err := s.repo.QueueRetry(ctx, email.ID)
			if err != nil || !queued {
				continue
			}
			if err := s.enqueueEmail(ctx, &email); err != nil {
				email.Status = "failed"
				email.ErrorMessage = err.Error()
				email.UpdatedAt = time.Now().UTC()
				cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
				_ = s.repo.Update(cleanupCtx, &email)
				cancel()
				continue
			}
			count++
		}
	}

	return count, nil
}

// CreateTemplate creates an email template.
func (s *Service) CreateTemplate(ctx context.Context, actor permissions.AuthContext, in CreateTemplateInput) (*model.EmailTemplate, error) {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("name required")
	}
	if strings.TrimSpace(in.Subject) == "" {
		return nil, fmt.Errorf("subject required")
	}

	now := time.Now().UTC()
	template := &model.EmailTemplate{
		ID:          uuid.New(),
		WorkspaceID: actor.WorkspaceID,
		Name:        in.Name,
		Subject:     in.Subject,
		Body:        in.Body,
		BodyHTML:    in.BodyHTML,
		CreatedBy:   actor.ActorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.repo.CreateTemplate(ctx, template); err != nil {
		return nil, fmt.Errorf("create template: %w", err)
	}

	s.log.Info("email template created", "id", template.ID, "actor", actor.ActorID)
	return template, nil
}

// CreateTemplateInput is the input for creating an email template.
type CreateTemplateInput struct {
	Name     string `json:"name"`
	Subject  string `json:"subject"`
	Body     string `json:"body,omitempty"`
	BodyHTML string `json:"body_html,omitempty"`
}

// GetTemplate returns an email template by ID.
func (s *Service) GetTemplate(ctx context.Context, actor permissions.AuthContext, id string) (*model.EmailTemplate, error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return nil, err
	}
	template, err := s.repo.GetTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	if template == nil || template.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	return template, nil
}

// ListTemplates returns a page of email templates.
func (s *Service) ListTemplates(ctx context.Context, actor permissions.AuthContext) ([]model.EmailTemplate, error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return nil, err
	}
	return s.repo.ListTemplates(ctx, actor.WorkspaceID)
}

// ApplyTemplate applies a template to create a draft.
func (s *Service) ApplyTemplate(ctx context.Context, actor permissions.AuthContext, templateID string, in ApplyTemplateInput) (*model.Email, error) {
	template, err := s.GetTemplate(ctx, actor, templateID)
	if err != nil {
		return nil, err
	}

	return s.CreateDraft(ctx, actor, CreateDraftInput{
		To:          in.To,
		CC:          in.CC,
		BCC:         in.BCC,
		Subject:     template.Subject,
		Body:        template.Body,
		BodyHTML:    template.BodyHTML,
		RelatedType: in.RelatedType,
		RelatedID:   in.RelatedID,
	})
}

// ApplyTemplateInput is the input for applying a template.
type ApplyTemplateInput struct {
	To          string `json:"to"`
	CC          string `json:"cc,omitempty"`
	BCC         string `json:"bcc,omitempty"`
	RelatedType string `json:"related_type,omitempty"`
	RelatedID   string `json:"related_id,omitempty"`
}

func applyUpdate(email *model.Email, in UpdateInput) {
	if in.To != nil {
		email.To = *in.To
	}
	if in.CC != nil {
		email.CC = *in.CC
	}
	if in.BCC != nil {
		email.BCC = *in.BCC
	}
	if in.Subject != nil {
		email.Subject = *in.Subject
	}
	if in.Body != nil {
		email.Body = *in.Body
	}
	if in.BodyHTML != nil {
		email.BodyHTML = *in.BodyHTML
	}
}

// UpdateTemplate updates an email template.
func (s *Service) UpdateTemplate(ctx context.Context, actor permissions.AuthContext, id string, in UpdateTemplateInput) (*model.EmailTemplate, error) {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return nil, err
	}
	template, err := s.repo.GetTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	if template == nil || template.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}

	if in.Name != nil {
		template.Name = *in.Name
	}
	if in.Subject != nil {
		template.Subject = *in.Subject
	}
	if in.Body != nil {
		template.Body = *in.Body
	}
	if in.BodyHTML != nil {
		template.BodyHTML = *in.BodyHTML
	}
	template.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateTemplate(ctx, template); err != nil {
		return nil, fmt.Errorf("update template: %w", err)
	}

	s.log.Info("email template updated", "id", template.ID, "actor", actor.ActorID)
	return template, nil
}

// UpdateTemplateInput holds updatable fields for a template.
type UpdateTemplateInput struct {
	Name     *string `json:"name,omitempty"`
	Subject  *string `json:"subject,omitempty"`
	Body     *string `json:"body,omitempty"`
	BodyHTML *string `json:"body_html,omitempty"`
}

// ArchiveTemplate deletes an email template.
func (s *Service) ArchiveTemplate(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return err
	}
	template, err := s.repo.GetTemplate(ctx, id)
	if err != nil {
		return err
	}
	if template == nil || template.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}

	if err := s.repo.DeleteTemplate(ctx, id); err != nil {
		return fmt.Errorf("delete template: %w", err)
	}

	s.log.Info("email template archived", "id", id, "actor", actor.ActorID)
	return nil
}

func parseAddresses(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parsed, err := mail.ParseAddressList(s)
	if err == nil {
		result := make([]string, 0, len(parsed))
		for _, a := range parsed {
			result = append(result, a.Address)
		}
		return result
	}
	parts := strings.Split(s, ",")
	var result []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			result = append(result, p)
		}
	}
	return result
}

func encodeQP(s string) string {
	var b strings.Builder
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return b.String()
}

func buildMessage(from string, to, cc []string, subject, body, bodyHTML string) string {
	var msg strings.Builder
	msg.WriteString("From: ")
	msg.WriteString(from)
	msg.WriteString("\r\nTo: ")
	msg.WriteString(strings.Join(to, ", "))
	msg.WriteString("\r\n")
	if len(cc) > 0 {
		msg.WriteString("Cc: ")
		msg.WriteString(strings.Join(cc, ", "))
		msg.WriteString("\r\n")
	}
	msg.WriteString("Subject: ")
	msg.WriteString(mime.QEncoding.Encode("UTF-8", subject))
	msg.WriteString("\r\nMIME-Version: 1.0\r\n")

	if bodyHTML != "" {
		var boundaryBuf [16]byte
		_, _ = rand.Read(boundaryBuf[:])
		boundary := "torq-" + hex.EncodeToString(boundaryBuf[:])
		msg.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary))
		msg.WriteString("--" + boundary + "\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		msg.WriteString(encodeQP(body))
		msg.WriteString("\r\n\r\n--" + boundary + "\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		msg.WriteString(encodeQP(bodyHTML))
		msg.WriteString("\r\n\r\n--" + boundary + "--\r\n")
	} else {
		msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		msg.WriteString(encodeQP(body))
		msg.WriteString("\r\n")
	}

	return msg.String()
}

func ptrTime(t time.Time) *time.Time {
	return new(t)
}
func (s *Service) SetJobPool(pool *jobs.Pool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobPool = pool
}

// SetTracker attaches the engagement tracker used at send time.
func (s *Service) SetTracker(t Tracker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tracker = t
}

func (s *Service) trackerSnapshot() Tracker {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tracker
}
func (s *Service) smtpSnapshot() *SMTPConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.smtpConfig == nil {
		return nil
	}
	copy := *s.smtpConfig
	return &copy
}

func (s *Service) smtpConfigFor(ctx context.Context, workspaceID string) (*SMTPConfig, error) {
	if cfg := s.smtpSnapshot(); cfg != nil {
		return cfg, nil
	}
	s.mu.RLock()
	resolve := s.smtpResolver
	s.mu.RUnlock()
	if resolve == nil {
		return nil, nil
	}
	return resolve(ctx, workspaceID)
}

func (s *Service) enqueueEmail(ctx context.Context, email *model.Email) error {
	if s.jobPool == nil {
		return fmt.Errorf("email worker pool unavailable")
	}
	copy := *email
	return s.jobPool.Enqueue(ctx, "send_email", func(jobCtx context.Context) { s.sendEmail(jobCtx, &copy) })
}
func validateHeaders(from, to, cc, bcc, subject string) error {
	for _, value := range []string{from, to, cc, bcc, subject} {
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("email headers must not contain newlines")
		}
	}
	for _, value := range []string{from, to, cc, bcc} {
		if value == "" {
			continue
		}
		addresses, err := mail.ParseAddressList(value)
		if err != nil || len(addresses) > 100 {
			return fmt.Errorf("invalid email address list")
		}
	}
	return nil
}
