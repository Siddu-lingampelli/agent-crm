// Package mail implements inbox connections (IMAP), inbound message
// ingestion with automatic contact/lead linking, and outbound email
// engagement tracking (opens, clicks, delivery, bounces).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	netmail "net/mail"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/emersion/go-message"
	sasl "github.com/emersion/go-sasl"

	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/service/email"
	"crm.local/internal/uuid"
)

// Config controls the mail service.
type Config struct {
	// TrackingBaseURL is the public base used to build tracking URLs and the
	// OAuth redirect URI (e.g. https://crm.example.com). Defaults to CRM_PUBLIC_URL.
	TrackingBaseURL string
	// EncryptionKey is CRM_ENCRYPTION_KEY (hex, 32 bytes) used to unseal IMAP passwords and OAuth tokens.
	EncryptionKey string
	// PollInterval is the default background poll interval.
	PollInterval time.Duration
	// FetchLimit caps messages fetched per poll cycle per connection.
	FetchLimit int
	// HTTPClient is used for OAuth token/userinfo calls; defaults to a 20s client.
	HTTPClient *http.Client
	// BlockPrivateHosts rejects IMAP hosts resolving to private/loopback/link-local IPs (SSRF).
	// Defaults to true; CRM_MAIL_ALLOW_PRIVATE_HOSTS=1 opts out (local dev only).
	BlockPrivateHosts *bool
	// AllowedCIDRs exempts specific networks from the private-host block (dev/testing).
	AllowedCIDRs []string
	// InsecureSkipTLSVerify disables IMAP server certificate verification.
	// Defaults to false; CRM_MAIL_INSECURE_SKIP_VERIFY=1 opts out (local dev
	// only, e.g. testing against a stub with a self-signed certificate).
	InsecureSkipTLSVerify bool
}

type connLockEntry struct {
	mu   sync.Mutex
	refs int
}

// Service provides mail connection, inbox and tracking logic.
type Service struct {
	repo     *repository.MailRepository
	settings *repository.AdminRepository
	contacts *repository.ContactRepository
	leads    *repository.LeadRepository
	log      *slog.Logger
	cfg      Config

	mu        sync.Mutex
	started   bool
	stopping  bool
	pollCtx   context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	connLocks map[string]*connLockEntry
	verifiers map[string]pkceEntry
	handoffs  map[string]oauthHandoff
}

type pkceEntry struct {
	verifier  string
	expiresAt time.Time
}

type oauthHandoff struct {
	workspaceID string
	userID      string
	provider    string
	expiresAt   time.Time
}

// SetSettingsRepo attaches the workspace settings repository used for sealed mail OAuth credentials.
func (s *Service) SetSettingsRepo(r *repository.AdminRepository) { s.settings = r }

// New returns a mail service.
func New(repo *repository.MailRepository, contacts *repository.ContactRepository, leads *repository.LeadRepository, cfg Config, log *slog.Logger) *Service {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 60 * time.Second
	}
	if cfg.FetchLimit <= 0 {
		cfg.FetchLimit = 50
	}
	if cfg.TrackingBaseURL == "" {
		cfg.TrackingBaseURL = os.Getenv("CRM_PUBLIC_URL")
	}
	cfg.TrackingBaseURL = strings.TrimRight(strings.TrimSpace(cfg.TrackingBaseURL), "/")
	// SSRF protection on by default; CRM_MAIL_ALLOW_PRIVATE_HOSTS=1 opts out (local dev only).
	if cfg.BlockPrivateHosts == nil {
		b := os.Getenv("CRM_MAIL_ALLOW_PRIVATE_HOSTS") != "1"
		cfg.BlockPrivateHosts = &b
	}
	if !cfg.InsecureSkipTLSVerify {
		cfg.InsecureSkipTLSVerify = os.Getenv("CRM_MAIL_INSECURE_SKIP_VERIFY") == "1"
	}
	return &Service{repo: repo, contacts: contacts, leads: leads, cfg: cfg, log: log, connLocks: map[string]*connLockEntry{}, verifiers: map[string]pkceEntry{}}
}

func (s *Service) lockConnection(id string) func() {
	s.mu.Lock()
	if s.connLocks == nil {
		s.connLocks = map[string]*connLockEntry{}
	}
	entry, ok := s.connLocks[id]
	if !ok {
		entry = &connLockEntry{}
		s.connLocks[id] = entry
	}
	entry.refs++
	s.mu.Unlock()
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		s.mu.Lock()
		entry.refs--
		if entry.refs == 0 && s.connLocks[id] == entry {
			delete(s.connLocks, id)
		}
		s.mu.Unlock()
	}
}

// Start launches the background inbox poller. Safe to call once.
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	ctx, cancel := context.WithCancel(ctx)
	s.pollCtx = ctx
	s.cancel = cancel
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		s.pollLoop(ctx)
	}()
}

// TriggerWorkspaceSync runs PollWorkspace tracked by Stop()'s context and WaitGroup.
func (s *Service) TriggerWorkspaceSync(workspaceID string, done func()) {
	s.mu.Lock()
	ctx := s.pollCtx
	if !s.started && ctx == nil {
		// Still allow one-off sync before Start() is called in tests, but skip once Stop() begins.
		if s.stopping {
			s.mu.Unlock()
			if done != nil {
				done()
			}
			return
		}
		ctx = context.Background()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		if done != nil {
			defer done()
		}
		s.PollWorkspace(ctx, workspaceID)
	}()
}

// Stop halts the background poller and waits for any active poll to exit.
func (s *Service) Stop() {
	s.mu.Lock()
	s.stopping = true
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.pollCtx = nil
	s.started = false
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Service) pollLoop(ctx context.Context) {
	t := time.NewTicker(s.cfg.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.PollAll(ctx)
		}
	}
}

// ---------- connections ----------

// CreateConnectionInput is the input for a new mail connection.
type CreateConnectionInput struct {
	Name             string `json:"name"`
	EmailAddress     string `json:"email_address"`
	IMAPHost         string `json:"imap_host"`
	IMAPPort         int    `json:"imap_port"`
	UseTLS           bool   `json:"use_tls"`
	Username         string `json:"username"`
	Password         string `json:"password"` // plaintext, sealed before storage
	Mailbox          string `json:"mailbox"`
	PollIntervalSecs int    `json:"poll_interval_seconds"`
}

// CreateConnection validates, seals credentials and stores a connection.
func (s *Service) CreateConnection(ctx context.Context, actor permissions.AuthContext, in CreateConnectionInput) (*model.MailConnection, error) {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.EmailAddress = strings.TrimSpace(in.EmailAddress)
	in.IMAPHost = strings.TrimSpace(in.IMAPHost)
	in.Username = strings.TrimSpace(in.Username)
	if in.Name == "" {
		return nil, fmt.Errorf("name required")
	}
	if _, err := netmail.ParseAddress(in.EmailAddress); err != nil {
		return nil, fmt.Errorf("invalid email address")
	}
	if in.IMAPHost == "" {
		return nil, fmt.Errorf("imap host required")
	}
	// SSRF guard: never dial private/loopback/link-local hosts (unless explicitly allowed).
	if s.cfg.BlockPrivateHosts == nil || *s.cfg.BlockPrivateHosts {
		if err := security.ValidateOutboundHost(ctx, in.IMAPHost, true, s.cfg.AllowedCIDRs); err != nil {
			return nil, fmt.Errorf("imap host blocked: %w", err)
		}
	}
	if in.IMAPPort == 0 {
		in.IMAPPort = 993
	}
	if in.IMAPPort < 1 || in.IMAPPort > 65535 {
		return nil, fmt.Errorf("imap port must be 1-65535")
	}
	if in.Username == "" {
		in.Username = in.EmailAddress
	}
	if in.Password == "" {
		return nil, fmt.Errorf("password required")
	}
	if in.Mailbox == "" {
		in.Mailbox = "INBOX"
	}
	if in.PollIntervalSecs <= 0 {
		in.PollIntervalSecs = int(s.cfg.PollInterval.Seconds())
	}
	sealed, err := security.SealCredentials(in.Password, s.cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("seal credentials: %w", err)
	}
	now := time.Now().UTC()
	c := &model.MailConnection{
		ID:               uuid.New(),
		WorkspaceID:      actor.WorkspaceID,
		Name:             in.Name,
		Provider:         "imap",
		EmailAddress:     in.EmailAddress,
		IMAPHost:         in.IMAPHost,
		IMAPPort:         in.IMAPPort,
		UseTLS:           in.UseTLS || in.IMAPPort == 993,
		Username:         in.Username,
		PasswordSealed:   sealed,
		AuthMode:         "password",
		Mailbox:          in.Mailbox,
		Enabled:          true,
		PollIntervalSecs: in.PollIntervalSecs,
		CreatedBy:        actor.ActorID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.repo.CreateConnection(ctx, c); err != nil {
		return nil, err
	}
	c.PasswordSealed = ""
	return c, nil
}

// ListConnections returns connections for the actor's workspace (no secrets).
func (s *Service) ListConnections(ctx context.Context, actor permissions.AuthContext) ([]model.MailConnection, error) {
	if err := permissions.Authorize(actor, "integrations:read"); err != nil {
		return nil, err
	}
	conns, err := s.repo.ListConnections(ctx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	for i := range conns {
		conns[i].PasswordSealed = ""
	}
	return conns, nil
}

// GetConnection returns one connection (secrets stripped).
func (s *Service) GetConnection(ctx context.Context, actor permissions.AuthContext, id string) (*model.MailConnection, error) {
	if err := permissions.Authorize(actor, "integrations:read"); err != nil {
		return nil, err
	}
	// Scoped at the query, not only the post-fetch compare: this row carries
	// sealed credentials and the repository layer is otherwise workspace-blind.
	c, err := s.repo.GetConnectionInWorkspace(ctx, id, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, fmt.Errorf("not found")
	}
	c.PasswordSealed = ""
	return c, nil
}

// UpdateConnectionInput updates mutable fields; empty Password keeps the stored one.
type UpdateConnectionInput struct {
	Name             string `json:"name"`
	EmailAddress     string `json:"email_address"`
	IMAPHost         string `json:"imap_host"`
	IMAPPort         int    `json:"imap_port"`
	UseTLS           *bool  `json:"use_tls,omitempty"`
	Username         string `json:"username"`
	Password         string `json:"password"`
	Mailbox          string `json:"mailbox"`
	Enabled          *bool  `json:"enabled"`
	PollIntervalSecs *int   `json:"poll_interval_seconds"`
}

// UpdateConnection modifies a connection owned by the actor's workspace.
func (s *Service) UpdateConnection(ctx context.Context, actor permissions.AuthContext, id string, in UpdateConnectionInput) (*model.MailConnection, error) {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return nil, err
	}
	unlock := s.lockConnection(id)
	defer unlock()
	c, err := s.repo.GetConnection(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil || c.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	hostChanged := in.IMAPHost != "" && !strings.EqualFold(strings.TrimSpace(in.IMAPHost), strings.TrimSpace(c.IMAPHost))
	portChanged := in.IMAPPort != 0 && in.IMAPPort != c.IMAPPort
	userChanged := in.Username != "" && strings.TrimSpace(in.Username) != strings.TrimSpace(c.Username)
	targetChanged := hostChanged || portChanged || userChanged
	if targetChanged && in.Password == "" {
		if c.AuthMode == "oauth" {
			return nil, &repository.ValidationError{Message: "cannot change IMAP host, port, or username on an OAuth connection; reconnect the inbox instead"}
		}
		if targetChanged {
			return nil, &repository.ValidationError{Message: "password must be re-entered when changing IMAP host, port, or username"}
		}
	}
	if in.Name != "" {
		c.Name = in.Name
	}
	if in.EmailAddress != "" {
		if _, err := netmail.ParseAddress(in.EmailAddress); err != nil {
			return nil, fmt.Errorf("invalid email address")
		}
		c.EmailAddress = in.EmailAddress
	}
	if in.IMAPHost != "" {
		if s.cfg.BlockPrivateHosts == nil || *s.cfg.BlockPrivateHosts {
			if err := security.ValidateOutboundHost(ctx, in.IMAPHost, true, s.cfg.AllowedCIDRs); err != nil {
				return nil, fmt.Errorf("imap host blocked: %w", err)
			}
		}
		c.IMAPHost = in.IMAPHost
	}
	if in.IMAPPort != 0 {
		if in.IMAPPort < 1 || in.IMAPPort > 65535 {
			return nil, fmt.Errorf("imap port must be 1-65535")
		}
		c.IMAPPort = in.IMAPPort
	}
	// Keep the stored implicit-TLS setting unless the port change forces it:
	// flipping UseTLS to false on a non-993 port would make every poll fail
	// with a STARTTLS error on servers that only offer implicit TLS.
	// Port 993 always implies implicit TLS.
	if c.IMAPPort == 993 {
		c.UseTLS = true
	} else if in.UseTLS != nil {
		c.UseTLS = *in.UseTLS
	}
	if in.Username != "" {
		c.Username = in.Username
	}
	if in.Mailbox != "" {
		c.Mailbox = in.Mailbox
	}
	if in.Enabled != nil {
		c.Enabled = *in.Enabled
	}
	if in.PollIntervalSecs != nil && *in.PollIntervalSecs > 0 {
		c.PollIntervalSecs = *in.PollIntervalSecs
	}
	if in.Password != "" {
		sealed, err := security.SealCredentials(in.Password, s.cfg.EncryptionKey)
		if err != nil {
			return nil, fmt.Errorf("seal credentials: %w", err)
		}
		c.PasswordSealed = sealed
		// Switching to password auth clears any stale OAuth material.
		c.AuthMode = "password"
		c.OAuthSealed = ""
		c.OAuthProvider = ""
	}
	c.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateConnection(ctx, c); err != nil {
		return nil, err
	}
	c.PasswordSealed = ""
	return c, nil
}

// DeleteConnection removes a connection owned by the workspace.
func (s *Service) DeleteConnection(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return err
	}
	return s.repo.DeleteConnection(ctx, actor.WorkspaceID, id)
}

// TestConnection performs a real IMAP login + mailbox select.
func (s *Service) TestConnection(ctx context.Context, actor permissions.AuthContext, id string) error {
	if err := permissions.Authorize(actor, "integrations:write"); err != nil {
		return err
	}
	unlock := s.lockConnection(id)
	defer unlock()
	c, err := s.repo.GetConnection(ctx, id)
	if err != nil {
		return err
	}
	if c == nil || c.WorkspaceID != actor.WorkspaceID {
		return fmt.Errorf("not found")
	}
	if c.AuthMode == "oauth" {
		err = s.withOAuthClient(ctx, c, func(cl *client.Client, mbox string) error {
			_, err := cl.Select(mbox, true)
			return err
		})
	} else {
		var password string
		password, err = s.unseal(c)
		if err == nil {
			err = s.withClient(ctx, c, password, func(cl *client.Client, mbox string) error {
				_, err := cl.Select(mbox, true)
				return err
			})
		}
	}
	if err != nil {
		return err
	}
	if err := s.repo.ClearConnectionError(ctx, id); err != nil {
		s.log.Warn("clear stale mail connection error after successful test", "connection_id", id, "error", err)
	}
	return nil
}

// ---------- inbox ----------

// ListInbound returns a page of inbound messages.
func (s *Service) ListInbound(ctx context.Context, actor permissions.AuthContext, opts repository.InboundListOptions) (repository.Page[model.InboundMessage], error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return repository.Page[model.InboundMessage]{}, err
	}
	opts.WorkspaceID = actor.WorkspaceID
	return s.repo.ListInbound(ctx, opts)
}

// GetInbound returns one inbound message.
func (s *Service) GetInbound(ctx context.Context, actor permissions.AuthContext, id string) (*model.InboundMessage, error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return nil, err
	}
	m, err := s.repo.GetInbound(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil || m.WorkspaceID != actor.WorkspaceID {
		return nil, fmt.Errorf("not found")
	}
	return m, nil
}

// UpdateInboundFlagsInput updates read/archive/link flags.
type UpdateInboundFlagsInput struct {
	IsRead      *bool   `json:"is_read"`
	IsArchived  *bool   `json:"is_archived"`
	RelatedType *string `json:"related_type"`
	RelatedID   *string `json:"related_id"`
}

// UpdateInboundFlags updates flags and the related-record link.
func (s *Service) UpdateInboundFlags(ctx context.Context, actor permissions.AuthContext, id string, in UpdateInboundFlagsInput) (*model.InboundMessage, error) {
	if err := permissions.Authorize(actor, "emails:write"); err != nil {
		return nil, err
	}
	m, err := s.GetInbound(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	isRead, isArchived := m.IsRead, m.IsArchived
	if in.IsRead != nil {
		isRead = *in.IsRead
	}
	if in.IsArchived != nil {
		isArchived = *in.IsArchived
	}
	relatedType, relatedID := m.RelatedType, m.RelatedID
	if in.RelatedType != nil || in.RelatedID != nil {
		if in.RelatedType != nil {
			relatedType = strings.TrimSpace(*in.RelatedType)
		}
		if in.RelatedID != nil {
			relatedID = strings.TrimSpace(*in.RelatedID)
		}
		if relatedType == "" && relatedID == "" {
			// Explicitly cleared both link fields.
		} else if relatedType == "" || relatedID == "" {
			return nil, &repository.ValidationError{Message: "related_type and related_id must both be provided or both cleared"}
		} else if err := s.repo.ValidateInboundReference(ctx, actor.WorkspaceID, relatedType, relatedID); err != nil {
			return nil, err
		}
	}
	return s.repo.UpdateInboundFlags(ctx, actor.WorkspaceID, id, isRead, isArchived, relatedType, relatedID)
}

// PollAll polls every enabled connection once. Used by the background loop,
// which legitimately serves every workspace.
func (s *Service) PollAll(ctx context.Context) {
	s.pollConnections(ctx, nil)
}

// PollWorkspace polls only the enabled connections belonging to one workspace.
// A manual "sync now" is a user action, so it must reach neither another
// tenant's mailboxes nor their stored credentials.
func (s *Service) PollWorkspace(ctx context.Context, workspaceID string) {
	s.pollConnections(ctx, &workspaceID)
}

func (s *Service) pollConnections(ctx context.Context, workspaceID *string) {
	var conns []model.MailConnection
	var err error
	if workspaceID == nil {
		conns, err = s.repo.ListEnabledConnections(ctx)
	} else {
		conns, err = s.repo.ListEnabledConnectionsForWorkspace(ctx, *workspaceID)
	}
	if err != nil {
		s.log.Error("list mail connections for polling", "error", err)
		return
	}
	for i := range conns {
		if ctx.Err() != nil {
			return
		}
		c := conns[i]
		if workspaceID == nil && !dueForPoll(&c) {
			continue
		}
		unlock := s.lockConnection(c.ID)
		n, err := s.PollConnection(ctx, &c)
		now := time.Now().UTC()
		errStr := ""
		if err != nil {
			errStr = err.Error()
			s.log.Warn("mail connection poll failed", "id", c.ID, "host", c.IMAPHost, "error", err)
			if isAuthError(err) && c.AuthMode == "oauth" {
				if derr := s.repo.SetConnectionEnabled(ctx, c.ID, false, "oauth token rejected — reconnect required"); derr != nil {
					s.log.Error("disable oauth connection", "id", c.ID, "error", derr)
				}
			}
		} else {
			s.log.Info("mail connection polled", "id", c.ID, "host", c.IMAPHost, "new_messages", n)
		}
		if uerr := s.repo.UpdateConnectionSync(ctx, c.ID, &now, errStr); uerr != nil {
			s.log.Error("update mail connection sync state", "id", c.ID, "error", uerr)
		}
		unlock()
	}
}

// isAuthError reports whether an IMAP error looks like a genuine authentication
// failure (avoiding broad substrings like "no " that catch DNS/network blips).
func isAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, phrase := range []string{
		"authentication failed",
		"authenticationfailed",
		"invalid credentials",
		"bad credentials",
		"invalid_grant",
		"login failed",
		"unauthorized",
		"oauth token rejected",
		"token has been expired or revoked",
	} {
		if strings.Contains(msg, phrase) {
			return true
		}
	}
	return false
}

// PollConnection polls one connection once and returns the number of new messages.
func (s *Service) PollConnection(ctx context.Context, c *model.MailConnection) (int, error) {
	newCount := 0
	dialFn := func(fn func(*client.Client, string) error) error {
		if c.AuthMode == "oauth" {
			return s.withOAuthClient(ctx, c, fn)
		}
		password, err := s.unseal(c)
		if err != nil {
			return err
		}
		return s.withClient(ctx, c, password, fn)
	}
	err := dialFn(func(cl *client.Client, mbox string) error {
		m, err := cl.Select(mbox, true)
		if err != nil {
			return fmt.Errorf("select %s: %w", mbox, err)
		}
		if m.Messages == 0 {
			return nil
		}
		// Fetch the most recent N messages.
		limit := uint32(s.cfg.FetchLimit)
		var from uint32 = 1
		if limit > 0 && m.Messages > limit {
			from = m.Messages - limit + 1
		}
		seqset := new(imap.SeqSet)
		seqset.AddRange(from, m.Messages)
		items := []imap.FetchItem{imap.FetchUid, imap.FetchEnvelope, imap.FetchFlags, imap.FetchInternalDate, "BODY[]"}
		ch := make(chan *imap.Message, 10)
		done := make(chan error, 1)
		go func() { done <- cl.Fetch(seqset, items, ch) }()
		var insertErr error
		for msg := range ch {
			if msg == nil || insertErr != nil {
				continue
			}
			in, perr := parseIMAPMessage(msg)
			if perr != nil {
				s.log.Warn("skip unparsable message", "uid", msg.Uid, "error", perr)
				continue
			}
			in.ConnectionID = c.ID
			in.WorkspaceID = c.WorkspaceID
			linkRelated(ctx, s, c.WorkspaceID, in)
			inserted, ierr := s.repo.InsertInbound(ctx, in)
			if ierr != nil {
				insertErr = ierr
				continue
			}
			if inserted {
				newCount++
			}
		}
		if err := <-done; err != nil {
			return err
		}
		return insertErr
	})
	return newCount, err
}

// dueForPoll reports whether a connection is due for a poll based on its interval.
func dueForPoll(c *model.MailConnection) bool {
	if c.LastSyncAt == nil {
		return true
	}
	return time.Since(*c.LastSyncAt) >= time.Duration(c.PollIntervalSecs)*time.Second
}

// unseal decrypts the stored IMAP password.
func (s *Service) unseal(c *model.MailConnection) (string, error) {
	if c.PasswordSealed == "" {
		return "", fmt.Errorf("no credentials stored")
	}
	pw, err := security.UnsealCredentials(c.PasswordSealed, s.cfg.EncryptionKey)
	if err != nil {
		return "", fmt.Errorf("unseal imap password: %w", err)
	}
	return pw, nil
}

// SMTPConfigForWorkspace reuses supported connected mailbox credentials for
// outbound mail when the deployment has no explicit SMTP configuration.
func (s *Service) SMTPConfigForWorkspace(ctx context.Context, workspaceID string) (*email.SMTPConfig, error) {
	connections, err := s.repo.ListConnections(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("load connected inbox for outgoing mail: %w", err)
	}
	var oauthErr error
	for i := range connections {
		c := &connections[i]
		if !c.Enabled {
			continue
		}
		host := strings.ToLower(strings.TrimSpace(c.IMAPHost))
		smtpHost := ""
		switch host {
		case "imap.gmail.com":
			smtpHost = "smtp.gmail.com"
		case "outlook.office365.com", "imap-mail.outlook.com":
			smtpHost = "smtp.office365.com"
		case "imap.mail.yahoo.com":
			smtpHost = "smtp.mail.yahoo.com"
		default:
			continue
		}
		if c.AuthMode == "oauth" {
			if oauthErr == nil {
				oauthErr = fmt.Errorf("outgoing mail for %s needs SMTP OAuth support; configure CRM_SMTP_* to send", c.EmailAddress)
			}
			continue
		}
		password, err := s.unseal(c)
		if err != nil {
			return nil, fmt.Errorf("cannot use connected inbox for outgoing mail: %w", err)
		}
		port := 587
		implicitTLS := false
		if smtpHost == "smtp.mail.yahoo.com" {
			port = 465
			implicitTLS = true
		}
		username := c.Username
		if username == "" {
			username = c.EmailAddress
		}
		return &email.SMTPConfig{Host: smtpHost, Port: port, Username: username, Password: password, From: c.EmailAddress, UseTLS: implicitTLS}, nil
	}
	if oauthErr != nil {
		return nil, oauthErr
	}
	return nil, nil
}

// withClient dials, authenticates (password or OAuth bearer), selects the mailbox and runs fn.
func (s *Service) withClient(ctx context.Context, c *model.MailConnection, password string, fn func(*client.Client, string) error) error {
	return s.withIMAPClient(ctx, c, func(cl *client.Client, mailbox string) error {
		if c.AuthMode == "oauth" {
			return fmt.Errorf("oauth connections must use withOAuthClient")
		}
		if err := cl.Login(c.Username, password); err != nil {
			return fmt.Errorf("imap login: %w", err)
		}
		return fn(cl, mailbox)
	})
}

// withIMAPClient applies SSRF checks at connection time, pins the resolved IP,
// requires TLS before any mailbox credentials or OAuth tokens are sent, and
// closes the connection when the request or polling context is canceled.
func (s *Service) withIMAPClient(ctx context.Context, c *model.MailConnection, fn func(*client.Client, string) error) error {
	if c == nil {
		return fmt.Errorf("mail connection required")
	}
	blockPrivate := s.cfg.BlockPrivateHosts == nil || *s.cfg.BlockPrivateHosts
	conn, err := security.DialOutboundContext(ctx, "tcp", c.IMAPHost, c.IMAPPort, blockPrivate, s.cfg.AllowedCIDRs, 10*time.Second)
	if err != nil {
		return fmt.Errorf("dial imap host: %w", err)
	}
	closeConn := func() { _ = conn.Close() }
	stopCancel := context.AfterFunc(ctx, closeConn)
	defer stopCancel()
	deadline := time.Now().Add(30 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		closeConn()
		return fmt.Errorf("set imap deadline: %w", err)
	}
	tlsConfig := &tls.Config{ServerName: c.IMAPHost, MinVersion: tls.VersionTLS12}
	if s.cfg.InsecureSkipTLSVerify {
		// Dev-only opt-out (CRM_MAIL_INSECURE_SKIP_VERIFY=1) for stub servers
		// with self-signed certificates on loopback.
		tlsConfig.InsecureSkipVerify = true
	}
	if c.UseTLS {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			closeConn()
			return fmt.Errorf("imap tls handshake: %w", err)
		}
		conn = tlsConn
	}
	cl, err := client.New(conn)
	if err != nil {
		closeConn()
		return fmt.Errorf("imap greeting: %w", err)
	}
	defer cl.Logout()
	if !c.UseTLS {
		supported, err := cl.SupportStartTLS()
		if err != nil {
			return fmt.Errorf("check imap starttls: %w", err)
		}
		if !supported {
			return fmt.Errorf("imap server must support STARTTLS when implicit TLS is disabled")
		}
		if err := cl.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("imap starttls: %w", err)
		}
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear imap handshake deadline: %w", err)
	}
	cl.Timeout = 30 * time.Second
	return fn(cl, c.Mailbox)
}

// withOAuthClient dials and authenticates via OAUTHBEARER (RFC 7628) with a valid access token.
func (s *Service) withOAuthClient(ctx context.Context, c *model.MailConnection, fn func(*client.Client, string) error) error {
	tok, err := s.accessTokenLocked(ctx, c)
	if err != nil {
		return err
	}
	username := strings.TrimSpace(c.Username)
	if username == "" {
		if p, _, ok := s.resolveProvider(ctx, c.WorkspaceID, c.OAuthProvider); ok {
			username = strings.TrimSpace(s.fetchUserEmail(ctx, p, tok))
		}
		if username == "" {
			return fmt.Errorf("oauth connection is missing account email; delete and reconnect this mailbox")
		}
	}
	return s.withIMAPClient(ctx, c, func(cl *client.Client, mailbox string) error {
		saslClient := sasl.NewOAuthBearerClient(&sasl.OAuthBearerOptions{
			Username: username,
			Token:    tok,
			Host:     c.IMAPHost,
			Port:     c.IMAPPort,
		})
		if err := cl.Authenticate(saslClient); err != nil {
			return fmt.Errorf("imap oauthbearer auth: %w", err)
		}
		return fn(cl, mailbox)
	})
}

// parseIMAPMessage converts an IMAP message into an InboundMessage.
func parseIMAPMessage(msg *imap.Message) (*model.InboundMessage, error) {
	const maxMessageBytes = 4 << 20
	now := time.Now().UTC()
	in := &model.InboundMessage{
		ID:         uuid.New(),
		MessageID:  "",
		UID:        int(msg.Uid),
		ReceivedAt: now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if !msg.InternalDate.IsZero() {
		in.ReceivedAt = msg.InternalDate.UTC()
	}
	if env := msg.Envelope; env != nil {
		in.Subject = env.Subject
		in.MessageID = env.MessageId
		if len(env.From) > 0 {
			in.FromAddr = env.From[0].Address()
			in.FromName = env.From[0].PersonalName
		}
		if len(env.To) > 0 {
			in.ToAddr = env.To[0].Address()
		}
		// Thread key: In-Reply-To, else Message-Id, else subject.
		if env.InReplyTo != "" {
			in.ThreadKey = env.InReplyTo
		} else if env.MessageId != "" {
			in.ThreadKey = env.MessageId
		} else {
			in.ThreadKey = "subject:" + env.Subject
		}
	}
	// Body: fetch the full message (BODY[]) and parse it once; message.Read
	// handles multipart walking for us.
	var raw []byte
	for _, section := range msg.Body {
		if section == nil {
			continue
		}
		remaining := maxMessageBytes - len(raw)
		if remaining <= 0 {
			break
		}
		b, rerr := io.ReadAll(io.LimitReader(section, int64(remaining)+1))
		if rerr != nil {
			continue
		}
		if len(b) > remaining {
			b = b[:remaining]
			raw = append(raw, b...)
			break
		}
		raw = append(raw, b...)
	}
	if len(raw) > 0 {
		ent, perr := message.Read(bytes.NewReader(raw))
		if perr == nil {
			collectParts(ent, in)
		}
	}
	if in.BodyText == "" && in.BodyHTML != "" {
		in.BodyText = stripHTML(in.BodyHTML)
	}
	runes := []rune(strings.Join(strings.Fields(in.BodyText), " "))
	if len(runes) > 200 {
		runes = runes[:200]
	}
	in.Snippet = string(runes)
	if in.MessageID == "" {
		in.MessageID = fmt.Sprintf("uid-%d@%s", msg.Uid, "local")
	}
	return in, nil
}

// collectParts walks a parsed MIME entity and extracts text/plain and text/html parts.
func collectParts(ent *message.Entity, in *model.InboundMessage) {
	ct, _, _ := ent.Header.ContentType()
	mediaType := strings.ToLower(ct)
	if strings.HasPrefix(mediaType, "multipart/") {
		mr := ent.MultipartReader()
		if mr == nil {
			return
		}
		for {
			p, err := mr.NextPart()
			if err != nil {
				return
			}
			collectParts(p, in)
		}
	}
	buf, err := io.ReadAll(io.LimitReader(ent.Body, 512*1024))
	if err != nil || len(buf) == 0 {
		return
	}
	switch mediaType {
	case "text/plain", "":
		in.BodyText += string(buf)
	case "text/html":
		in.BodyHTML += string(buf)
	}
}

// stripHTML removes tags crudely for snippet purposes.
func stripHTML(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// linkRelated auto-links an inbound message to a contact or lead by sender email.
func linkRelated(ctx context.Context, s *Service, workspaceID string, in *model.InboundMessage) {
	from := strings.ToLower(strings.TrimSpace(in.FromAddr))
	if from == "" || s.contacts == nil {
		return
	}
	if c, err := s.contacts.FindDuplicate(ctx, workspaceID, from, "", ""); err == nil && c != nil {
		in.RelatedType = "contact"
		in.RelatedID = c.ID
		return
	}
	if s.leads != nil {
		if l, err := s.leads.FindDuplicate(ctx, workspaceID, from, ""); err == nil && l != nil {
			in.RelatedType = "lead"
			in.RelatedID = l.ID
		}
	}
}

// ---------- tracking ----------

// TrackingEnabled reports whether tracking URLs can be built (base URL configured).
func (s *Service) TrackingBase() string { return s.cfg.TrackingBaseURL }

// SetAllowedClickTargets records which links a tracked email may redirect to.
// It is idempotent and safe to call once the body is known.
func (s *Service) SetAllowedClickTargets(ctx context.Context, emailID string, targets []string) error {
	t, err := s.repo.GetTrackingByEmail(ctx, emailID)
	if err != nil {
		return err
	}
	if t == nil {
		return fmt.Errorf("no tracking row for email %s", emailID)
	}
	return s.repo.UpdateAllowedTargets(ctx, t.ID, targets)
}

// EnsureTracking creates a tracking row for an outbound email if missing.
// Returns the tracking token.
func (s *Service) EnsureTracking(ctx context.Context, workspaceID, emailID string) (string, error) {
	existing, err := s.repo.GetTrackingByEmail(ctx, emailID)
	if err != nil {
		return "", err
	}
	if existing != nil {
		return existing.Token, nil
	}
	tok, err := newToken()
	if err != nil {
		return "", err
	}
	t := &model.EmailTracking{
		ID:          uuid.New(),
		WorkspaceID: workspaceID,
		EmailID:     emailID,
		Token:       tok,
		CreatedAt:   time.Now().UTC(),
	}
	created, err := s.repo.CreateTracking(ctx, t)
	if err != nil {
		return "", err
	}
	if !created {
		if existing, gerr := s.repo.GetTrackingByEmail(ctx, emailID); gerr == nil && existing != nil {
			return existing.Token, nil
		}
	}
	return tok, nil
}

// TrackingPixelURL returns the 1x1 open-tracking URL for a token.
func (s *Service) TrackingPixelURL(token string) string {
	return s.cfg.TrackingBaseURL + "/t/o/" + token + ".gif"
}

// InjectPixel appends the open-tracking pixel to an HTML body.
func (s *Service) InjectPixel(bodyHTML, token string) string {
	if s.cfg.TrackingBaseURL == "" || token == "" {
		return bodyHTML
	}
	pixel := `<img src="` + s.TrackingPixelURL(token) + `" width="1" height="1" alt="" style="display:none"/>`
	if i := strings.LastIndex(bodyHTML, "</body>"); i >= 0 {
		return bodyHTML[:i] + pixel + bodyHTML[i:]
	}
	return bodyHTML + pixel
}

// TrackingClickURL returns the redirect URL that records a click then forwards.
func (s *Service) TrackingClickURL(token, target string) string {
	return s.cfg.TrackingBaseURL + "/t/c/" + token + "?u=" + url.QueryEscape(target)
}

// RecordEvent records one engagement event (used by the public tracking endpoints).
func (s *Service) RecordEvent(ctx context.Context, token, eventType, targetURL, ip, userAgent string) error {
	t, err := s.repo.GetTrackingByToken(ctx, token)
	if err != nil {
		return err
	}
	if t == nil {
		return fmt.Errorf("unknown token")
	}
	// Only links that were actually in the email may be redirected to. This
	// keeps the tracking endpoint from acting as an open redirector.
	if eventType == "click" {
		if !allowedClickTarget(t, targetURL) {
			return fmt.Errorf("target is not a link in this email")
		}
	}
	ev := &model.EmailEvent{
		ID:          uuid.New(),
		TrackingID:  t.ID,
		EmailID:     t.EmailID,
		WorkspaceID: t.WorkspaceID,
		Type:        eventType,
		URL:         targetURL,
		IP:          ip,
		UserAgent:   userAgent,
		OccurredAt:  time.Now().UTC(),
	}
	return s.repo.RecordEvent(ctx, ev)
}

// GetTracking returns aggregate tracking for an outbound email.
func (s *Service) GetTracking(ctx context.Context, actor permissions.AuthContext, emailID string) (*model.EmailTracking, []model.EmailEvent, error) {
	if err := permissions.Authorize(actor, "emails:read"); err != nil {
		return nil, nil, err
	}
	t, err := s.repo.GetTrackingByEmail(ctx, emailID)
	if err != nil {
		return nil, nil, err
	}
	if t == nil || t.WorkspaceID != actor.WorkspaceID {
		return nil, nil, fmt.Errorf("not found")
	}
	events, err := s.repo.ListEvents(ctx, emailID, 100)
	if err != nil {
		return nil, nil, err
	}
	return t, events, nil
}

var mailHrefRe = regexp.MustCompile(`(?i)(\bhref\s*=\s*)("([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)

// RewriteLinks rewrites http(s) links in an HTML body to tracking click URLs.
func (s *Service) RewriteLinks(token, body string) string {
	if s.cfg.TrackingBaseURL == "" || token == "" {
		return body
	}
	return mailHrefRe.ReplaceAllStringFunc(body, func(match string) string {
		sub := mailHrefRe.FindStringSubmatch(match)
		if len(sub) < 6 {
			return match
		}
		prefix := sub[1]
		quote := `"`
		raw := sub[3]
		if sub[4] != "" {
			quote = `'`
			raw = sub[4]
		} else if sub[3] == "" && sub[5] != "" {
			quote = `"`
			raw = sub[5]
		}
		target := strings.TrimSpace(html.UnescapeString(raw))
		lower := strings.ToLower(target)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return match
		}
		return prefix + quote + html.EscapeString(s.TrackingClickURL(token, target)) + quote
	})
}

// allowedClickTarget reports whether target was a link in the tracked email.
// An empty allowlist is treated as a closed list, so a token whose email
// contained no links cannot be redirected anywhere.
func allowedClickTarget(t *model.EmailTracking, target string) bool {
	if target == "" {
		return false
	}
	for _, allowed := range t.AllowedTargets {
		if allowed == target {
			return true
		}
	}
	return false
}

// newToken returns a URL-safe random token.
func newToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
