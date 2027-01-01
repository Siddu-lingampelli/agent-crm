// Command torq-updater runs outside the CRM Docker container on the VPS host.
// It exposes a token-authenticated loopback/bridge HTTP API that performs safe,
// idempotent, single-service Docker Compose updates with automatic rollback.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	defaultListenAddr    = "127.0.0.1:9099"
	defaultGitRemote     = "origin"
	defaultGitBranch     = "master"
	defaultComposeFile   = "docker-compose.yml"
	defaultComposeSvc    = "crm"
	defaultImageName     = "crm"
	defaultHealthURL     = "http://127.0.0.1:8080/ready"
	defaultHealthTimeout = 90 * time.Second
	defaultCheckInterval = 30 * time.Minute
	maxLogLines          = 1000
	maxHistory           = 20
	maxLineBytes         = 4096
	maxReleaseNoteBytes  = 16 * 1024
)

var (
	safeNameRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	safeRefRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
	safeImageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]{0,127}$`)
)

type Config struct {
	ListenAddr     string
	Token          string
	RepoDir        string
	GitRemote      string
	GitBranch      string
	ComposeFiles   []string
	ComposeService string
	ImageName      string
	HealthURL      string
	HealthTimeout  time.Duration
	CheckInterval  time.Duration
	StateDir       string
	CaddyService   string
	CaddyHealthURL string
	TLSCert        string
	TLSKey         string
}

func loadConfig() (Config, error) {
	cfg := Config{
		ListenAddr:     envOr("UPDATER_LISTEN_ADDR", defaultListenAddr),
		Token:          strings.TrimSpace(os.Getenv("UPDATER_TOKEN")),
		RepoDir:        strings.TrimSpace(os.Getenv("UPDATER_REPO_DIR")),
		GitRemote:      envOr("UPDATER_GIT_REMOTE", defaultGitRemote),
		GitBranch:      envOr("UPDATER_GIT_BRANCH", defaultGitBranch),
		ComposeService: envOr("UPDATER_COMPOSE_SERVICE", defaultComposeSvc),
		ImageName:      envOr("UPDATER_IMAGE_NAME", defaultImageName),
		HealthURL:      envOr("UPDATER_HEALTH_URL", defaultHealthURL),
		HealthTimeout:  defaultHealthTimeout,
		CheckInterval:  defaultCheckInterval,
		StateDir:       envOr("UPDATER_STATE_DIR", "/var/lib/torq-updater"),
		CaddyService:   strings.TrimSpace(os.Getenv("UPDATER_CADDY_SERVICE")),
		CaddyHealthURL: strings.TrimSpace(os.Getenv("UPDATER_CADDY_HEALTH_URL")),
		TLSCert:        strings.TrimSpace(os.Getenv("UPDATER_TLS_CERT")),
		TLSKey:         strings.TrimSpace(os.Getenv("UPDATER_TLS_KEY")),
	}
	rawFiles := envOr("UPDATER_COMPOSE_FILES", defaultComposeFile)
	for _, f := range strings.Split(rawFiles, ",") {
		if trimmed := strings.TrimSpace(f); trimmed != "" {
			cfg.ComposeFiles = append(cfg.ComposeFiles, trimmed)
		}
	}
	if rawTimeout := strings.TrimSpace(os.Getenv("UPDATER_HEALTH_TIMEOUT")); rawTimeout != "" {
		d, err := time.ParseDuration(rawTimeout)
		if err != nil || d < time.Second || d > 10*time.Minute {
			return cfg, fmt.Errorf("invalid UPDATER_HEALTH_TIMEOUT %q (expected 1s..10m)", rawTimeout)
		}
		cfg.HealthTimeout = d
	}
	if rawInterval := strings.TrimSpace(os.Getenv("UPDATER_CHECK_INTERVAL")); rawInterval != "" {
		d, err := time.ParseDuration(rawInterval)
		if err != nil || (d != 0 && (d < time.Minute || d > 24*time.Hour)) {
			return cfg, fmt.Errorf("invalid UPDATER_CHECK_INTERVAL %q (expected 0 or 1m..24h)", rawInterval)
		}
		cfg.CheckInterval = d
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.ListenAddr == "" {
		return errors.New("UPDATER_LISTEN_ADDR must not be empty")
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return errors.New("UPDATER_TLS_CERT and UPDATER_TLS_KEY must both be set")
	}
	if host, _, err := net.SplitHostPort(c.ListenAddr); err != nil {
		return fmt.Errorf("invalid UPDATER_LISTEN_ADDR %q: %w", c.ListenAddr, err)
	} else if c.TLSCert == "" && os.Getenv("UPDATER_ALLOW_PUBLIC_BIND") != "true" {
		if host == "" || host == "0.0.0.0" || host == "::" {
			return fmt.Errorf("refusing wildcard UPDATER_LISTEN_ADDR %q (bind to docker bridge/loopback IP or set UPDATER_ALLOW_PUBLIC_BIND=true)", c.ListenAddr)
		}
		if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() {
			return fmt.Errorf("refusing public UPDATER_LISTEN_ADDR %q over plain HTTP (bind loopback/bridge IP or set UPDATER_ALLOW_PUBLIC_BIND=true)", c.ListenAddr)
		}
	}
	if len(c.Token) < 32 {
		return errors.New("UPDATER_TOKEN must be at least 32 characters")
	}
	if c.RepoDir == "" || !filepath.IsAbs(c.RepoDir) {
		return errors.New("UPDATER_REPO_DIR must be an absolute path")
	}
	if !safeNameRe.MatchString(c.GitRemote) {
		return fmt.Errorf("invalid UPDATER_GIT_REMOTE %q", c.GitRemote)
	}
	if !validateGitRef(c.GitBranch) {
		return fmt.Errorf("invalid UPDATER_GIT_BRANCH %q", c.GitBranch)
	}
	if !safeNameRe.MatchString(c.ComposeService) {
		return fmt.Errorf("invalid UPDATER_COMPOSE_SERVICE %q", c.ComposeService)
	}
	if !safeImageRe.MatchString(c.ImageName) {
		return fmt.Errorf("invalid UPDATER_IMAGE_NAME %q", c.ImageName)
	}
	if len(c.ComposeFiles) == 0 {
		return errors.New("UPDATER_COMPOSE_FILES must include at least one compose file")
	}
	for _, f := range c.ComposeFiles {
		if !validateRelativeComposeFile(f) {
			return fmt.Errorf("invalid compose file path %q", f)
		}
	}
	if err := validateHTTPURL(c.HealthURL, "UPDATER_HEALTH_URL"); err != nil {
		return err
	}
	if c.CaddyService != "" && !safeNameRe.MatchString(c.CaddyService) {
		return fmt.Errorf("invalid UPDATER_CADDY_SERVICE %q", c.CaddyService)
	}
	if c.CaddyHealthURL != "" {
		if err := validateHTTPURL(c.CaddyHealthURL, "UPDATER_CADDY_HEALTH_URL"); err != nil {
			return err
		}
	}
	if c.StateDir == "" || !filepath.IsAbs(c.StateDir) {
		return errors.New("UPDATER_STATE_DIR must be an absolute path")
	}
	return nil
}

func validateGitRef(ref string) bool {
	if !safeRefRe.MatchString(ref) {
		return false
	}
	if strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") {
		return false
	}
	return true
}

func validateRelativeComposeFile(p string) bool {
	if p == "" || filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || strings.Contains(p, "..") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if strings.HasPrefix(clean, "../") || clean == ".." {
		return false
	}
	ext := strings.ToLower(filepath.Ext(clean))
	return ext == ".yml" || ext == ".yaml"
}

func validateHTTPURL(raw, name string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("invalid %s %q", name, raw)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

type LogLine struct {
	Index  int    `json:"index"`
	Time   string `json:"time"`
	Step   string `json:"step"`
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

type StepState struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Status     string `json:"status"` // pending, running, succeeded, skipped, failed, rolled_back
	Message    string `json:"message,omitempty"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
}

type DeploymentRecord struct {
	ID            string      `json:"id"`
	Status        string      `json:"status"` // running, succeeded, up_to_date, failed
	Force         bool        `json:"force,omitempty"`
	FromSHA       string      `json:"from_sha,omitempty"`
	ToSHA         string      `json:"to_sha,omitempty"`
	FromVersion   string      `json:"from_version,omitempty"`
	ToVersion     string      `json:"to_version,omitempty"`
	StartedAt     string      `json:"started_at"`
	FinishedAt    string      `json:"finished_at,omitempty"`
	DurationMs    int64       `json:"duration_ms,omitempty"`
	Message       string      `json:"message,omitempty"`
	FailedStep    string      `json:"failed_step,omitempty"`
	RolledBack    bool        `json:"rolled_back,omitempty"`
	RollbackError string      `json:"rollback_error,omitempty"`
	CaddyStatus   string      `json:"caddy_status,omitempty"`
	Steps         []StepState `json:"steps"`
}

type PersistedState struct {
	CurrentSHA       string             `json:"current_sha,omitempty"`
	CurrentVersion   string             `json:"current_version,omitempty"`
	LatestSHA        string             `json:"latest_sha,omitempty"`
	LatestVersion    string             `json:"latest_version,omitempty"`
	CommitsBehind    int                `json:"commits_behind,omitempty"`
	PendingCommits   []string           `json:"pending_commits,omitempty"`
	ReleaseNotes     string             `json:"release_notes,omitempty"`
	LastCheckedAt    string             `json:"last_checked_at,omitempty"`
	ActiveDeployment *DeploymentRecord  `json:"active_deployment,omitempty"`
	History          []DeploymentRecord `json:"history"`
	LogBaseIndex     int                `json:"log_base_index"`
}

type StatusResponse struct {
	GitRemote        string             `json:"git_remote"`
	GitBranch        string             `json:"git_branch"`
	ComposeFiles     []string           `json:"compose_files"`
	ComposeService   string             `json:"compose_service"`
	HealthURL        string             `json:"health_url"`
	CaddyService     string             `json:"caddy_service,omitempty"`
	CurrentSHA       string             `json:"current_sha,omitempty"`
	CurrentVersion   string             `json:"current_version,omitempty"`
	LatestSHA        string             `json:"latest_sha,omitempty"`
	LatestVersion    string             `json:"latest_version,omitempty"`
	UpdateAvailable  bool               `json:"update_available"`
	CommitsBehind    int                `json:"commits_behind,omitempty"`
	PendingCommits   []string           `json:"pending_commits,omitempty"`
	ReleaseNotes     string             `json:"release_notes,omitempty"`
	CheckIntervalSec int                `json:"check_interval_seconds,omitempty"`
	LastCheckedAt    string             `json:"last_checked_at,omitempty"`
	Running          bool               `json:"running"`
	ActiveDeployment *DeploymentRecord  `json:"active_deployment,omitempty"`
	History          []DeploymentRecord `json:"history"`
	Logs             []LogLine          `json:"logs"`
	NextSince        int                `json:"next_since"`
}

// commandRunner abstracts OS commands and HTTP health probes for testing.
type commandRunner interface {
	Output(ctx context.Context, dir string, env []string, name string, args ...string) (string, error)
	Stream(ctx context.Context, dir string, env []string, name string, args []string, onLine func(stream, line string)) error
	HTTPStatus(ctx context.Context, rawURL string) (int, error)
}

type osRunner struct {
	client *http.Client
}

func newOSRunner() *osRunner {
	return &osRunner{
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (r *osRunner) Output(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg != "" {
			return strings.TrimSpace(out.String()), fmt.Errorf("%s %v: %w (%s)", name, args, err, msg)
		}
		return strings.TrimSpace(out.String()), fmt.Errorf("%s %v: %w", name, args, err)
	}
	return strings.TrimSpace(out.String()), nil
}

func (r *osRunner) Stream(ctx context.Context, dir string, env []string, name string, args []string, onLine func(stream, line string)) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdout.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	pipe := func(stream string, rc io.ReadCloser) {
		defer wg.Done()
		br := bufio.NewReaderSize(rc, 16*1024)
		var buf bytes.Buffer
		truncated := false
		flush := func() {
			trimmed := strings.TrimRight(buf.String(), "\r\n")
			buf.Reset()
			if strings.TrimSpace(trimmed) != "" {
				if truncated {
					trimmed += "...[truncated]"
				}
				onLine(stream, trimmed)
			}
			truncated = false
		}
		for {
			frag, readErr := br.ReadSlice('\n')
			if len(frag) > 0 && !truncated {
				remaining := maxLineBytes - buf.Len()
				if remaining > 0 {
					if len(frag) > remaining {
						buf.Write(frag[:remaining])
						truncated = true
					} else {
						buf.Write(frag)
					}
				} else {
					truncated = true
				}
			}
			if readErr == bufio.ErrBufferFull {
				continue
			}
			if buf.Len() > 0 || truncated {
				flush()
			}
			if readErr != nil {
				if readErr != io.EOF {
					onLine("system", fmt.Sprintf("stream read error (%s): %v", stream, readErr))
				}
				return
			}
		}
	}
	wg.Add(2)
	go pipe("stdout", stdout)
	go pipe("stderr", stderr)
	wg.Wait()
	return cmd.Wait()
}

func (r *osRunner) HTTPStatus(ctx context.Context, rawURL string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

type Updater struct {
	cfg     Config
	runner  commandRunner
	log     *slog.Logger
	secrets []string

	mu      sync.Mutex
	state   PersistedState
	logs    []LogLine
	nextIdx int
	running  bool
	checking bool
	bgWG     sync.WaitGroup
}

func NewUpdater(cfg Config, runner commandRunner, log *slog.Logger) (*Updater, error) {
	if log == nil {
		log = slog.Default()
	}
	if runner == nil {
		runner = newOSRunner()
	}
	if err := os.MkdirAll(cfg.StateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	u := &Updater{
		cfg:     cfg,
		runner:  runner,
		log:     log,
		secrets: collectSecrets(cfg.Token, cfg.RepoDir),
	}
	u.loadPersisted()
	return u, nil
}

func collectSecrets(token, repoDir string) []string {
	seen := map[string]struct{}{}
	add := func(v string) {
		v = strings.TrimSpace(strings.Trim(v, `"'`))
		if len(v) >= 8 {
			seen[v] = struct{}{}
		}
	}
	isSecretKey := func(k string) bool {
		uk := strings.ToUpper(k)
		return strings.Contains(uk, "SECRET") || strings.Contains(uk, "TOKEN") || strings.Contains(uk, "PASSWORD") || strings.Contains(uk, "ENCRYPTION_KEY") || strings.Contains(uk, "API_KEY")
	}
	add(token)
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if ok && isSecretKey(k) {
			add(v)
		}
	}
	if repoDir != "" {
		if raw, err := os.ReadFile(filepath.Join(repoDir, ".env")); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				line = strings.TrimPrefix(line, "export ")
				k, v, ok := strings.Cut(line, "=")
				if ok && isSecretKey(strings.TrimSpace(k)) {
					add(v)
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

func (u *Updater) redact(text string) string {
	u.mu.Lock()
	secrets := u.secrets
	u.mu.Unlock()
	return redactWith(text, secrets)
}

func (u *Updater) redactLocked(text string) string {
	return redactWith(text, u.secrets)
}

func redactWith(text string, secrets []string) string {
	for _, s := range secrets {
		if strings.Contains(text, s) {
			text = strings.ReplaceAll(text, s, "[REDACTED]")
		}
	}
	if len(text) > maxLineBytes {
		return text[:maxLineBytes] + "...[truncated]"
	}
	return text
}

func (u *Updater) statePath() string { return filepath.Join(u.cfg.StateDir, "state.json") }
func (u *Updater) logPath() string   { return filepath.Join(u.cfg.StateDir, "deploy.log") }

func (u *Updater) loadPersisted() {
	if raw, err := os.ReadFile(u.statePath()); err == nil {
		var st PersistedState
		if json.Unmarshal(raw, &st) == nil {
			// A process restart mid-deploy leaves an orphaned "running" record; mark it interrupted.
			if st.ActiveDeployment != nil && st.ActiveDeployment.Status == "running" {
				st.ActiveDeployment.Status = "failed"
				st.ActiveDeployment.FinishedAt = time.Now().UTC().Format(time.RFC3339)
				st.ActiveDeployment.Message = "Updater restarted before the deployment completed."
				st.History = prependHistory(st.History, *st.ActiveDeployment)
			}
			u.state = st
		}
	}
	if raw, err := os.ReadFile(u.logPath()); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 0, 16*1024), 64*1024)
		for sc.Scan() {
			var line LogLine
			if json.Unmarshal(sc.Bytes(), &line) == nil {
				u.logs = append(u.logs, line)
				if line.Index+1 > u.nextIdx {
					u.nextIdx = line.Index + 1
				}
			}
		}
		if len(u.logs) > maxLogLines {
			u.logs = u.logs[len(u.logs)-maxLogLines:]
		}
	}
}

// saveLocked persists state atomically. Caller must hold u.mu.
func (u *Updater) saveLocked() {
	if len(u.logs) > 0 {
		u.state.LogBaseIndex = u.logs[0].Index
	} else {
		u.state.LogBaseIndex = u.nextIdx
	}
	data, err := json.MarshalIndent(u.state, "", "  ")
	if err != nil {
		u.log.Warn("marshal updater state failed", "error", err)
		return
	}
	tmp := u.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		u.log.Warn("write updater state failed", "error", err)
		return
	}
	if err := os.Rename(tmp, u.statePath()); err != nil {
		u.log.Warn("commit updater state failed", "error", err)
	}
}

func (u *Updater) writeLogFileLocked() {
	var buf bytes.Buffer
	for _, line := range u.logs {
		if b, err := json.Marshal(line); err == nil {
			buf.Write(b)
			buf.WriteByte('\n')
		}
	}
	tmp := u.logPath() + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		u.log.Warn("write updater log failed", "error", err)
		return
	}
	if err := os.Rename(tmp, u.logPath()); err != nil {
		u.log.Warn("commit updater log failed", "error", err)
	}
}

func (u *Updater) appendLog(step, stream, text string) {
	cleaned := u.redact(strings.TrimRight(text, "\r\n"))
	u.mu.Lock()
	defer u.mu.Unlock()
	line := LogLine{
		Index:  u.nextIdx,
		Time:   time.Now().UTC().Format(time.RFC3339),
		Step:   step,
		Stream: stream,
		Text:   cleaned,
	}
	u.nextIdx++
	u.logs = append(u.logs, line)
	if len(u.logs) > maxLogLines {
		u.logs = u.logs[len(u.logs)-maxLogLines:]
	}
	// Persist log file periodically or on system events to avoid heavy IO on verbose builds.
	if stream == "system" || u.nextIdx%25 == 0 {
		u.writeLogFileLocked()
	}
}

func (u *Updater) composeArgs(rest ...string) []string {
	args := []string{"compose"}
	for _, f := range u.cfg.ComposeFiles {
		args = append(args, "-f", f)
	}
	return append(args, rest...)
}

func newSteps() []StepState {
	return []StepState{
		{Key: "preflight", Label: "Pre-flight safety check", Status: "pending"},
		{Key: "fetch", Label: "Fetch latest from Git", Status: "pending"},
		{Key: "pull", Label: "Pull latest changes", Status: "pending"},
		{Key: "build", Label: "Build updated container image", Status: "pending"},
		{Key: "restart", Label: "Restart application container", Status: "pending"},
		{Key: "verify", Label: "Verify health & reverse proxy", Status: "pending"},
	}
}

func (u *Updater) updateStep(key, status, message string) {
	now := time.Now().UTC().Format(time.RFC3339)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.ActiveDeployment == nil {
		return
	}
	for i := range u.state.ActiveDeployment.Steps {
		s := &u.state.ActiveDeployment.Steps[i]
		if s.Key != key {
			continue
		}
		if status == "running" && s.StartedAt == "" {
			s.StartedAt = now
		}
		if status == "succeeded" || status == "skipped" || status == "failed" || status == "rolled_back" {
			if s.StartedAt == "" {
				s.StartedAt = now
			}
			s.FinishedAt = now
		}
		s.Status = status
		if message != "" {
			s.Message = u.redactLocked(message)
		}
		break
	}
	u.saveLocked()
}

func (u *Updater) Status(since int) StatusResponse {
	u.mu.Lock()
	defer u.mu.Unlock()
	var activeCopy *DeploymentRecord
	if u.state.ActiveDeployment != nil {
		c := cloneRecord(*u.state.ActiveDeployment)
		activeCopy = &c
	}
	history := make([]DeploymentRecord, len(u.state.History))
	for i := range u.state.History {
		history[i] = cloneRecord(u.state.History[i])
	}
	var slice []LogLine
	for _, line := range u.logs {
		if line.Index >= since {
			slice = append(slice, line)
		}
	}
	if slice == nil {
		slice = []LogLine{}
	}
	updateAvailable := u.state.LatestSHA != "" && u.state.CurrentSHA != "" && u.state.LatestSHA != u.state.CurrentSHA
	return StatusResponse{
		GitRemote:        u.cfg.GitRemote,
		GitBranch:        u.cfg.GitBranch,
		ComposeFiles:     append([]string{}, u.cfg.ComposeFiles...),
		ComposeService:   u.cfg.ComposeService,
		HealthURL:        u.cfg.HealthURL,
		CaddyService:     u.cfg.CaddyService,
		CurrentSHA:       u.state.CurrentSHA,
		CurrentVersion:   u.state.CurrentVersion,
		LatestSHA:        u.state.LatestSHA,
		LatestVersion:    u.state.LatestVersion,
		UpdateAvailable:  updateAvailable,
		CommitsBehind:    u.state.CommitsBehind,
		PendingCommits:   append([]string(nil), u.state.PendingCommits...),
		ReleaseNotes:     u.state.ReleaseNotes,
		CheckIntervalSec: int(u.cfg.CheckInterval.Seconds()),
		LastCheckedAt:    u.state.LastCheckedAt,
		Running:          u.running,
		ActiveDeployment: activeCopy,
		History:          history,
		Logs:             slice,
		NextSince:        u.nextIdx,
	}
}

func cloneRecord(r DeploymentRecord) DeploymentRecord {
	c := r
	c.Steps = append([]StepState(nil), r.Steps...)
	return c
}

func prependHistory(hist []DeploymentRecord, rec DeploymentRecord) []DeploymentRecord {
	out := make([]DeploymentRecord, 0, min(len(hist)+1, maxHistory))
	out = append(out, cloneRecord(rec))
	for _, h := range hist {
		if h.ID == rec.ID {
			continue
		}
		if len(out) >= maxHistory {
			break
		}
		out = append(out, cloneRecord(h))
	}
	return out
}

func (u *Updater) Check(ctx context.Context) (StatusResponse, error) {
	u.mu.Lock()
	if u.running || u.checking {
		u.mu.Unlock()
		return StatusResponse{}, errUpdateInProgress
	}
	u.checking = true
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.checking = false
		u.mu.Unlock()
	}()

	curSHA, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "rev-parse", "HEAD")
	if err != nil {
		return StatusResponse{}, fmt.Errorf("read current commit: %w", err)
	}
	curVer, _ := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "describe", "--tags", "--always", curSHA)
	if curVer == "" || !safeNameRe.MatchString(curVer) {
		curVer = shortSHA(curSHA)
	}
	if _, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "fetch", "--tags", "--prune", u.cfg.GitRemote, u.cfg.GitBranch); err != nil {
		return StatusResponse{}, fmt.Errorf("fetch %s/%s: %w", u.cfg.GitRemote, u.cfg.GitBranch, err)
	}
	remoteRef := u.cfg.GitRemote + "/" + u.cfg.GitBranch
	latestSHA, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "rev-parse", remoteRef)
	if err != nil {
		return StatusResponse{}, fmt.Errorf("resolve %s: %w", remoteRef, err)
	}
	latestVer, _ := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "describe", "--tags", "--always", latestSHA)
	if latestVer == "" || !safeNameRe.MatchString(latestVer) {
		latestVer = shortSHA(latestSHA)
	}
	var commitsBehind int
	var pendingCommits []string
	var releaseNotes string
	if latestSHA != curSHA {
		if countStr, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "rev-list", "--count", curSHA+".."+latestSHA); err == nil {
			commitsBehind, _ = strconv.Atoi(strings.TrimSpace(countStr))
		}
		if logOut, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "log", "--oneline", "-n", "30", curSHA+".."+latestSHA); err == nil && logOut != "" {
			for _, line := range strings.Split(logOut, "\n") {
				if t := strings.TrimSpace(line); t != "" {
					pendingCommits = append(pendingCommits, u.redact(t))
				}
			}
		}
		if cl, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "show", latestSHA+":CHANGELOG.md"); err == nil && cl != "" {
			releaseNotes = u.redact(extractChangelogSection(cl, latestVer))
		}
	}
	u.mu.Lock()
	u.state.CurrentSHA = curSHA
	u.state.CurrentVersion = curVer
	u.state.LatestSHA = latestSHA
	u.state.LatestVersion = latestVer
	u.state.CommitsBehind = commitsBehind
	u.state.PendingCommits = pendingCommits
	u.state.ReleaseNotes = releaseNotes
	u.state.LastCheckedAt = time.Now().UTC().Format(time.RFC3339)
	u.saveLocked()
	u.mu.Unlock()
	return u.Status(0), nil
}

// StartAutoCheck polls Git periodically until ctx is cancelled.
func (u *Updater) StartAutoCheck(ctx context.Context) {
	if u.cfg.CheckInterval <= 0 {
		return
	}
	u.bgWG.Add(1)
	go func() {
		defer u.bgWG.Done()
		runCheck := func() {
			checkCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			if _, err := u.Check(checkCtx); err != nil && !errors.Is(err, errUpdateInProgress) && ctx.Err() == nil {
				u.log.Warn("scheduled update check failed", "error", u.redact(err.Error()))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
			runCheck()
		}
		ticker := time.NewTicker(u.cfg.CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runCheck()
			}
		}
	}()
}

// extractChangelogSection returns the CHANGELOG.md section matching version (without leading "v"),
// falling back to [Unreleased] when no exact version heading exists.
func extractChangelogSection(changelog, version string) string {
	cleanVer := strings.TrimPrefix(strings.TrimSpace(version), "v")
	candidates := []string{cleanVer, "Unreleased"}
	for _, heading := range candidates {
		if heading == "" {
			continue
		}
		pattern := regexp.MustCompile(`(?ms)^## \[` + regexp.QuoteMeta(heading) + `\][^\n]*\n(.*?)(?:^## |^\[[^\]]+\]:\s|\z)`)
		if match := pattern.FindStringSubmatch(changelog); len(match) > 1 {
			section := strings.TrimSpace(match[1])
			if section == "" {
				continue
			}
			if len(section) > maxReleaseNoteBytes {
				return section[:maxReleaseNoteBytes] + "\n...[truncated]"
			}
			return section
		}
	}
	return ""
}

var errUpdateInProgress = errors.New("an update is already in progress")

func (u *Updater) StartUpdate(force bool) (DeploymentRecord, error) {
	u.mu.Lock()
	if u.running || u.checking {
		u.mu.Unlock()
		return DeploymentRecord{}, errUpdateInProgress
	}
	u.secrets = collectSecrets(u.cfg.Token, u.cfg.RepoDir)
	id := randomID()
	rec := DeploymentRecord{
		ID:        id,
		Status:    "running",
		Force:     force,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		Steps:     newSteps(),
	}
	u.running = true
	u.state.ActiveDeployment = &rec
	u.logs = nil
	u.nextIdx = 0
	u.writeLogFileLocked()
	u.saveLocked()
	snapshot := cloneRecord(rec)
	u.mu.Unlock()

	u.bgWG.Add(1)
	go func() {
		defer u.bgWG.Done()
		u.runUpdate(id, force)
	}()
	return snapshot, nil
}

func (u *Updater) Wait() {
	u.bgWG.Wait()
}

func (u *Updater) runUpdate(id string, force bool) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	var (
		prevSHA       string
		prevVersion   string
		prevImageID   string
		prevImageRef  string
		prevMounts    string
		pulled        bool
		restarted     bool
		rollbackTag   = u.cfg.ImageName + ":rollback"
		targetSHA     string
		targetVersion string
	)

	finish := func(status, failedStep, msg string, rolledBack bool, rollbackErr string) {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.running = false
		if u.state.ActiveDeployment == nil || u.state.ActiveDeployment.ID != id {
			return
		}
		d := u.state.ActiveDeployment
		d.Status = status
		d.FailedStep = failedStep
		d.Message = u.redactLocked(msg)
		d.RolledBack = rolledBack
		d.RollbackError = u.redactLocked(rollbackErr)
		d.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		d.DurationMs = time.Since(started).Milliseconds()
		u.state.History = prependHistory(u.state.History, *d)
		u.writeLogFileLocked()
		u.saveLocked()
	}

	failWithRollback := func(step, msg string) {
		u.appendLog(step, "system", "ERROR: "+msg)
		u.updateStep(step, "failed", msg)
		rolledBack := false
		gitResetFailed := false
		var rollbackErrs []string

		// Restore Git checkout first so container rollback uses the previous docker-compose.yml.
		if pulled && prevSHA != "" {
			u.appendLog("rollback", "system", "Restoring Git checkout to "+shortSHA(prevSHA)+" with git reset --keep...")
			if _, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "reset", "--keep", prevSHA); err != nil {
				gitResetFailed = true
				rollbackErrs = append(rollbackErrs, fmt.Sprintf("git reset --keep %s: %v", shortSHA(prevSHA), err))
			} else {
				u.appendLog("rollback", "system", "Git checkout restored to "+shortSHA(prevSHA)+".")
				if !restarted {
					rolledBack = true
				}
			}
		}

		if restarted && prevImageID != "" {
			u.appendLog("rollback", "system", "Starting automatic rollback to previous container image...")
			restoreTag := prevVersion
			if restoreTag == "" {
				restoreTag = "rollback"
			}
			if prevImageRef != "" {
				if _, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "tag", rollbackTag, prevImageRef); err != nil {
					rollbackErrs = append(rollbackErrs, fmt.Sprintf("re-tag %s: %v", prevImageRef, err))
				}
			}
			env := []string{
				"VERSION=" + restoreTag,
				"BUILD_ID=rollback-" + id,
				"GIT_SHA=" + prevSHA,
			}
			if err := u.runner.Stream(ctx, u.cfg.RepoDir, env, "docker", u.composeArgs("up", "-d", "--no-deps", u.cfg.ComposeService), func(stream, line string) {
				u.appendLog("rollback", stream, line)
			}); err != nil {
				rollbackErrs = append(rollbackErrs, fmt.Sprintf("restart previous container: %v", err))
			} else if err := u.waitHealthy(ctx, "rollback"); err != nil {
				rollbackErrs = append(rollbackErrs, fmt.Sprintf("previous container health check: %v", err))
			} else {
				rolledBack = !gitResetFailed
				u.updateStep("restart", "rolled_back", "Restored previous container image.")
				u.appendLog("rollback", "system", "Rollback succeeded; previous container is healthy.")
			}
		}

		finish("failed", step, msg, rolledBack, strings.Join(rollbackErrs, "; "))
	}

	// Step 1: Pre-flight safety checks
	u.updateStep("preflight", "running", "Inspecting Git repository, Docker Compose config, and active volumes.")
	u.appendLog("preflight", "system", "Starting deployment "+id)
	if _, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "compose", "version"); err != nil {
		failWithRollback("preflight", "Docker Compose is unavailable on host: "+err.Error())
		return
	}
	if _, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", u.composeArgs("config", "--quiet")...); err != nil {
		failWithRollback("preflight", "Docker Compose configuration check failed: "+err.Error())
		return
	}
	dirty, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		failWithRollback("preflight", "Failed to inspect Git working tree: "+err.Error())
		return
	}
	if strings.TrimSpace(dirty) != "" {
		failWithRollback("preflight", "Tracked files have local edits on the VPS; aborting so local changes are never overwritten.")
		return
	}
	prevSHA, err = u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "rev-parse", "HEAD")
	if err != nil {
		failWithRollback("preflight", "Failed to read current Git commit: "+err.Error())
		return
	}
	prevVersion, _ = u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "describe", "--tags", "--always", prevSHA)
	if prevVersion == "" || !safeNameRe.MatchString(prevVersion) {
		prevVersion = shortSHA(prevSHA)
	}
	prevContainerID, _ := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", u.composeArgs("ps", "-q", u.cfg.ComposeService)...)
	if prevContainerID != "" {
		prevImageID, _ = u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "inspect", "--format", "{{.Image}}", prevContainerID)
		prevImageRef, _ = u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "inspect", "--format", "{{.Config.Image}}", prevContainerID)
		prevMounts, _ = u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "inspect", "--format", "{{range .Mounts}}{{.Type}}:{{.Name}}:{{.Destination}}\n{{end}}", prevContainerID)
		prevMounts = normalizeMounts(prevMounts)
		if tag := imageTag(prevImageRef); tag != "" {
			prevVersion = tag
		}
	}
	u.mu.Lock()
	u.state.CurrentSHA = prevSHA
	u.state.CurrentVersion = prevVersion
	if u.state.ActiveDeployment != nil {
		u.state.ActiveDeployment.FromSHA = prevSHA
		u.state.ActiveDeployment.FromVersion = prevVersion
	}
	u.saveLocked()
	u.mu.Unlock()
	u.appendLog("preflight", "system", fmt.Sprintf("Current commit %s (%s). Compose config verified.", shortSHA(prevSHA), prevVersion))
	u.updateStep("preflight", "succeeded", "Repository clean, Docker Compose config valid.")

	// Step 2: Fetch latest from Git
	u.updateStep("fetch", "running", fmt.Sprintf("Fetching %s/%s...", u.cfg.GitRemote, u.cfg.GitBranch))
	if err := u.runner.Stream(ctx, u.cfg.RepoDir, nil, "git", []string{"fetch", "--tags", "--prune", u.cfg.GitRemote, u.cfg.GitBranch}, func(stream, line string) {
		u.appendLog("fetch", stream, line)
	}); err != nil {
		failWithRollback("fetch", "Git fetch failed: "+err.Error())
		return
	}
	remoteRef := u.cfg.GitRemote + "/" + u.cfg.GitBranch
	targetSHA, err = u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "rev-parse", remoteRef)
	if err != nil {
		failWithRollback("fetch", "Failed to resolve "+remoteRef+": "+err.Error())
		return
	}
	targetVersion, _ = u.runner.Output(ctx, u.cfg.RepoDir, nil, "git", "describe", "--tags", "--always", targetSHA)
	if targetVersion == "" {
		targetVersion = shortSHA(targetSHA)
	}
	// Sanitize targetVersion so it is always a valid Docker image tag.
	if !safeNameRe.MatchString(targetVersion) {
		targetVersion = shortSHA(targetSHA)
	}
	u.mu.Lock()
	u.state.LatestSHA = targetSHA
	u.state.LatestVersion = targetVersion
	u.state.LastCheckedAt = time.Now().UTC().Format(time.RFC3339)
	if u.state.ActiveDeployment != nil {
		u.state.ActiveDeployment.ToSHA = targetSHA
		u.state.ActiveDeployment.ToVersion = targetVersion
	}
	u.saveLocked()
	u.mu.Unlock()
	u.updateStep("fetch", "succeeded", fmt.Sprintf("Latest commit is %s (%s).", shortSHA(targetSHA), targetVersion))

	// Idempotent no-op if already at latest SHA and container is healthy.
	if targetSHA == prevSHA && prevContainerID != "" && !force {
		if code, err := u.runner.HTTPStatus(ctx, u.cfg.HealthURL); err == nil && code >= 200 && code < 300 {
			u.updateStep("pull", "skipped", "Already at latest commit.")
			u.updateStep("build", "skipped", "No rebuild required.")
			u.updateStep("restart", "skipped", "Container is already running this version.")
			caddyStatus := u.checkCaddy(ctx)
			u.updateStep("verify", "succeeded", "Application is healthy and already up to date.")
			u.appendLog("verify", "system", fmt.Sprintf("Already up to date at %s (%s).", shortSHA(prevSHA), prevVersion))
			u.setCaddyStatus(caddyStatus)
			finish("up_to_date", "", fmt.Sprintf("Already running the latest version (%s).", targetVersion), false, "")
			return
		}
	}

	// Pin the rollback tag before pull/build so BuildKit/containerd cannot evict the running image.
	if prevImageID != "" {
		savedFrom, err := u.saveRollbackTag(ctx, prevImageID, prevImageRef, rollbackTag)
		if err != nil {
			failWithRollback("preflight", "Could not save rollback image tag before build: "+err.Error())
			return
		}
		u.appendLog("preflight", "system", fmt.Sprintf("Saved rollback image tag %s from %s", rollbackTag, savedFrom))
	}

	// Step 3: Fast-forward pull
	if targetSHA == prevSHA {
		u.updateStep("pull", "skipped", "Commit unchanged; proceeding with forced rebuild.")
	} else {
		u.updateStep("pull", "running", fmt.Sprintf("Fast-forwarding to %s...", shortSHA(targetSHA)))
		if err := u.runner.Stream(ctx, u.cfg.RepoDir, nil, "git", []string{"merge", "--ff-only", targetSHA}, func(stream, line string) {
			u.appendLog("pull", stream, line)
		}); err != nil {
			failWithRollback("pull", "Fast-forward merge failed (history diverged): "+err.Error())
			return
		}
		pulled = true
		u.updateStep("pull", "succeeded", fmt.Sprintf("Updated checkout to %s (%s).", shortSHA(targetSHA), targetVersion))
	}

	// Step 4: Build image (running container remains untouched if build fails)
	buildEnv := []string{
		"VERSION=" + targetVersion,
		"BUILD_ID=updater-" + id,
		"GIT_SHA=" + targetSHA,
	}
	u.updateStep("build", "running", fmt.Sprintf("Building %s image (installs Go/npm dependencies inside Docker)...", u.cfg.ComposeService))
	u.appendLog("build", "system", fmt.Sprintf("Building %s version=%s sha=%s", u.cfg.ComposeService, targetVersion, shortSHA(targetSHA)))
	if err := u.runner.Stream(ctx, u.cfg.RepoDir, buildEnv, "docker", u.composeArgs("build", u.cfg.ComposeService), func(stream, line string) {
		u.appendLog("build", stream, line)
	}); err != nil {
		failWithRollback("build", "Container build failed; running application was left untouched.")
		return
	}
	u.updateStep("build", "succeeded", "Image built cleanly.")

	// Step 5: Restart only the target service (rollback image tag was already saved before build)
	u.updateStep("restart", "running", fmt.Sprintf("Updating only the %s container (--no-deps)...", u.cfg.ComposeService))
	if prevImageID != "" {
		u.appendLog("restart", "system", "Using rollback image tag "+rollbackTag)
	}
	restarted = true
	if err := u.runner.Stream(ctx, u.cfg.RepoDir, buildEnv, "docker", u.composeArgs("up", "-d", "--no-deps", u.cfg.ComposeService), func(stream, line string) {
		u.appendLog("restart", stream, line)
	}); err != nil {
		failWithRollback("restart", "Container restart failed: "+err.Error())
		return
	}
	u.updateStep("restart", "succeeded", fmt.Sprintf("Container %s recreated with existing volumes and network.", u.cfg.ComposeService))

	// Step 6: Verify readiness, volume mount preservation, and read-only Caddy state
	u.updateStep("verify", "running", "Waiting for readiness check "+u.cfg.HealthURL+"...")
	if err := u.waitHealthy(ctx, "verify"); err != nil {
		failWithRollback("verify", "Updated container failed readiness check: "+err.Error())
		return
	}
	if prevMounts != "" {
		newContainerID, idErr := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", u.composeArgs("ps", "-q", u.cfg.ComposeService)...)
		if idErr != nil || newContainerID == "" {
			u.appendLog("verify", "system", "WARNING: could not resolve updated container ID to re-verify mounts.")
		} else {
			newMounts, mErr := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "inspect", "--format", "{{range .Mounts}}{{.Type}}:{{.Name}}:{{.Destination}}\n{{end}}", newContainerID)
			if mErr != nil {
				u.appendLog("verify", "system", "WARNING: could not inspect updated container mounts: "+mErr.Error())
			} else {
				newMounts = normalizeMounts(newMounts)
				if newMounts != prevMounts {
					failWithRollback("verify", "Volume mounts changed unexpectedly after container restart.")
					return
				}
				u.appendLog("verify", "system", "Persistent volume mounts verified unchanged.")
			}
		}
	}
	caddyStatus := u.checkCaddy(ctx)
	u.setCaddyStatus(caddyStatus)
	u.mu.Lock()
	u.state.CurrentSHA = targetSHA
	u.state.CurrentVersion = targetVersion
	u.state.CommitsBehind = 0
	u.state.PendingCommits = nil
	u.state.ReleaseNotes = ""
	u.saveLocked()
	u.mu.Unlock()
	verifyMsg := "Application is healthy and serving traffic."
	if caddyStatus != "" && (!strings.HasPrefix(caddyStatus, "active") || strings.Contains(caddyStatus, "proxy_unreachable")) {
		verifyMsg = "Application is healthy; Caddy warning: " + caddyStatus
	}
	u.updateStep("verify", "succeeded", verifyMsg)
	u.appendLog("verify", "system", fmt.Sprintf("Deployment succeeded: %s (%s).", targetVersion, shortSHA(targetSHA)))
	finish("succeeded", "", fmt.Sprintf("Updated to %s (%s) and verified healthy.", targetVersion, shortSHA(targetSHA)), false, "")
}

func (u *Updater) saveRollbackTag(ctx context.Context, prevImageID, prevImageRef, rollbackTag string) (string, error) {
	_, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "tag", prevImageID, rollbackTag)
	if err == nil {
		return prevImageID, nil
	}
	if prevImageRef != "" {
		if refID, inspErr := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "image", "inspect", "--format", "{{.Id}}", prevImageRef); inspErr == nil && strings.TrimSpace(refID) == strings.TrimSpace(prevImageID) {
			if _, refErr := u.runner.Output(ctx, u.cfg.RepoDir, nil, "docker", "tag", prevImageRef, rollbackTag); refErr == nil {
				return prevImageRef, nil
			}
		}
	}
	return "", err
}

func (u *Updater) waitHealthy(ctx context.Context, step string) error {
	deadline := time.Now().Add(u.cfg.HealthTimeout)
	var lastErr error
	for {
		code, err := u.runner.HTTPStatus(ctx, u.cfg.HealthURL)
		if err == nil && code >= 200 && code < 300 {
			u.appendLog(step, "system", fmt.Sprintf("Health check returned HTTP %d.", code))
			return nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("HTTP %d", code)
		}
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (u *Updater) checkCaddy(ctx context.Context) string {
	var parts []string
	if u.cfg.CaddyService != "" {
		out, err := u.runner.Output(ctx, u.cfg.RepoDir, nil, "systemctl", "is-active", u.cfg.CaddyService)
		if err != nil || strings.TrimSpace(out) != "active" {
			state := strings.TrimSpace(out)
			if state == "" {
				state = "inactive"
			}
			u.appendLog("verify", "system", fmt.Sprintf("WARN: Caddy service %s status: %s", u.cfg.CaddyService, state))
			parts = append(parts, fmt.Sprintf("%s=%s", u.cfg.CaddyService, state))
		} else {
			u.appendLog("verify", "system", fmt.Sprintf("Caddy service %s is active (untouched).", u.cfg.CaddyService))
			parts = append(parts, "active")
		}
	}
	if u.cfg.CaddyHealthURL != "" {
		code, err := u.runner.HTTPStatus(ctx, u.cfg.CaddyHealthURL)
		if err != nil || code >= 500 || code == 0 {
			u.appendLog("verify", "system", fmt.Sprintf("WARN: Public proxy check %s failed (code=%d err=%v)", u.cfg.CaddyHealthURL, code, err))
			parts = append(parts, "proxy_unreachable")
		} else {
			u.appendLog("verify", "system", fmt.Sprintf("Public proxy check %s returned HTTP %d.", u.cfg.CaddyHealthURL, code))
			if len(parts) == 0 {
				parts = append(parts, "active")
			}
		}
	}
	return strings.Join(parts, ", ")
}

func (u *Updater) setCaddyStatus(status string) {
	if status == "" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.ActiveDeployment != nil {
		u.state.ActiveDeployment.CaddyStatus = status
		u.saveLocked()
	}
}

func normalizeMounts(raw string) string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			lines = append(lines, t)
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "|")
}

func imageTag(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "@sha256:") {
		return ""
	}
	lastSlash := strings.LastIndex(ref, "/")
	lastColon := strings.LastIndex(ref, ":")
	if lastColon > lastSlash {
		return ref[lastColon+1:]
	}
	return ""
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func randomID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

func (u *Updater) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/status", u.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		since, _ := strconv.Atoi(r.URL.Query().Get("since"))
		if since < 0 {
			since = 0
		}
		writeJSON(w, http.StatusOK, u.Status(since))
	}))
	mux.HandleFunc("POST /v1/check", u.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		st, err := u.Check(ctx)
		if errors.Is(err, errUpdateInProgress) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": u.redact(err.Error())})
			return
		}
		writeJSON(w, http.StatusOK, st)
	}))
	mux.HandleFunc("POST /v1/update", u.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Force bool `json:"force"`
		}
		if r.Body != nil {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
				return
			}
		}
		rec, err := u.StartUpdate(body.Force)
		if errors.Is(err, errUpdateInProgress) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": u.redact(err.Error())})
			return
		}
		writeJSON(w, http.StatusAccepted, rec)
	}))
	return mux
}

func (u *Updater) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	want := []byte("Bearer " + u.cfg.Token)
	return func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := loadConfig()
	if err != nil {
		logger.Error("invalid updater configuration", "error", err)
		os.Exit(1)
	}
	u, err := NewUpdater(cfg, nil, logger)
	if err != nil {
		logger.Error("failed to initialize updater", "error", err)
		os.Exit(1)
	}
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           u.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	u.StartAutoCheck(ctx)

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("torq-updater started", "addr", cfg.ListenAddr, "service", cfg.ComposeService, "branch", cfg.GitBranch, "tls", cfg.TLSCert != "")
		var err error
		if cfg.TLSCert != "" {
			err = srv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	exitCode := 0
	select {
	case <-ctx.Done():
	case err := <-serveErr:
		logger.Error("updater server failed", "error", err)
		exitCode = 1
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	u.Wait()
	logger.Info("torq-updater stopped")
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}
