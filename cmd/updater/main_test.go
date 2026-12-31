package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "0123456789abcdef0123456789abcdef"

type fakeCall struct {
	Name string
	Args []string
	Env  []string
}

type fakeRunner struct {
	mu          sync.Mutex
	calls       []fakeCall
	dirty       string
	prevSHA     string
	remoteSHA   string
	prevVer     string
	remoteVer   string
	containerID string
	imageID     string
	imageRef    string
	mounts      string
	afterMounts string
	buildErr    error
	upErr       error
	tagErrBySrc map[string]error
	imageRefID  string
	healthCodes []int
	healthIdx   int
	caddyActive string
}

func (f *fakeRunner) record(name string, args, env []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeCall{Name: name, Args: append([]string{}, args...), Env: append([]string{}, env...)})
}

func (f *fakeRunner) hasCmd(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		full := strings.TrimSpace(c.Name + " " + strings.Join(c.Args, " "))
		if strings.HasPrefix(full, prefix) {
			return true
		}
	}
	return false
}

func (f *fakeRunner) Output(_ context.Context, _ string, env []string, name string, args ...string) (string, error) {
	f.record(name, args, env)
	joined := name + " " + strings.Join(args, " ")
	switch {
	case joined == "docker compose version":
		return "Docker Compose version v2.29.0", nil
	case strings.Contains(joined, "config --quiet"):
		return "", nil
	case strings.Contains(joined, "git status --porcelain"):
		return f.dirty, nil
	case joined == "git rev-parse HEAD":
		return f.prevSHA, nil
	case strings.HasPrefix(joined, "git rev-parse "):
		return f.remoteSHA, nil
	case strings.HasPrefix(joined, "git describe --tags --always "+f.prevSHA):
		return f.prevVer, nil
	case strings.HasPrefix(joined, "git describe --tags --always "+f.remoteSHA):
		return f.remoteVer, nil
	case strings.HasPrefix(joined, "git rev-list --count "):
		return "2", nil
	case strings.HasPrefix(joined, "git log --oneline"):
		return "2222222 feat: add release notes\n1234567 fix: tighten check", nil
	case strings.HasPrefix(joined, "git show ") && strings.HasSuffix(joined, ":CHANGELOG.md"):
		return "## [0.2.0] - 2026-12-30\n### Added\n- Release notes preview\n\n## [0.1.0]\n- Old", nil
	case strings.Contains(joined, "ps -q crm"):
		return f.containerID, nil
	case strings.Contains(joined, "inspect --format {{.Image}}"):
		return f.imageID, nil
	case strings.Contains(joined, "inspect --format {{.Config.Image}}"):
		return f.imageRef, nil
	case strings.Contains(joined, "inspect --format {{range .Mounts}}"):
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.afterMounts != "" && f.healthIdx > 0 {
			return f.afterMounts, nil
		}
		return f.mounts, nil
	case strings.HasPrefix(joined, "docker image inspect --format {{.Id}} "):
		if f.imageRefID != "" {
			return f.imageRefID, nil
		}
		return f.imageID, nil
	case strings.HasPrefix(joined, "docker tag "):
		if len(args) >= 2 && f.tagErrBySrc != nil {
			if err, ok := f.tagErrBySrc[args[1]]; ok {
				return "", err
			}
		}
		return "", nil
	case strings.HasPrefix(joined, "git reset --keep "):
		return "", nil
	case strings.HasPrefix(joined, "systemctl is-active "):
		return f.caddyActive, nil
	default:
		return "", nil
	}
}

func (f *fakeRunner) Stream(_ context.Context, _ string, env []string, name string, args []string, onLine func(string, string)) error {
	f.record(name, args, env)
	joined := name + " " + strings.Join(args, " ")
	switch {
	case strings.HasPrefix(joined, "git fetch "):
		onLine("stdout", "fetching origin/master token="+testToken)
		return nil
	case strings.HasPrefix(joined, "git merge --ff-only "):
		onLine("stdout", "Fast-forward")
		return nil
	case strings.Contains(joined, " build crm"):
		onLine("stdout", "Step 1/8 building")
		return f.buildErr
	case strings.Contains(joined, " up -d --no-deps crm"):
		onLine("stdout", "Container crm-app Recreated")
		return f.upErr
	default:
		return nil
	}
}

func (f *fakeRunner) HTTPStatus(_ context.Context, _ string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.healthCodes) == 0 {
		return 200, nil
	}
	idx := f.healthIdx
	if idx >= len(f.healthCodes) {
		idx = len(f.healthCodes) - 1
	}
	f.healthIdx++
	return f.healthCodes[idx], nil
}

func testConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		ListenAddr:     "127.0.0.1:0",
		Token:          testToken,
		RepoDir:        t.TempDir(),
		GitRemote:      "origin",
		GitBranch:      "master",
		ComposeFiles:   []string{"docker-compose.yml"},
		ComposeService: "crm",
		ImageName:      "crm",
		HealthURL:      "http://127.0.0.1:8080/ready",
		HealthTimeout:  3 * time.Second,
		StateDir:       filepath.Join(t.TempDir(), "state"),
		CaddyService:   "caddy",
	}
}

func newDefaultRunner() *fakeRunner {
	return &fakeRunner{
		prevSHA:     "1111111111111111111111111111111111111111",
		remoteSHA:   "2222222222222222222222222222222222222222",
		prevVer:     "v0.1.0",
		remoteVer:   "v0.2.0",
		containerID: "abc123",
		imageID:     "sha256:old",
		imageRef:    "crm:v0.1.0",
		mounts:      "volume:crm-data:/app/data\n",
		caddyActive: "active",
	}
}

func TestConfigValidation(t *testing.T) {
	base := testConfig(t)
	if err := base.Validate(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	cases := []func(*Config){
		func(c *Config) { c.Token = "short" },
		func(c *Config) { c.GitRemote = "-bad" },
		func(c *Config) { c.GitBranch = "main..evil" },
		func(c *Config) { c.ComposeFiles = []string{"../docker-compose.yml"} },
		func(c *Config) { c.ComposeService = "crm;rm" },
		func(c *Config) { c.HealthURL = "file:///etc/passwd" },
		func(c *Config) { c.ListenAddr = "0.0.0.0:9099" },
	}
	for i, mutate := range cases {
		cfg := base
		mutate(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}

func TestAuthAndHappyPathUpdate(t *testing.T) {
	cfg := testConfig(t)
	fr := newDefaultRunner()
	u, err := NewUpdater(cfg, fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := u.Handler()

	// Health is open.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}
	// Status requires bearer token.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/update", bytes.NewBufferString(`{"force":false}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("update status = %d, want 202 (%s)", rec.Code, rec.Body.String())
	}
	u.Wait()

	st := u.Status(0)
	if st.ActiveDeployment == nil || st.ActiveDeployment.Status != "succeeded" {
		t.Fatalf("unexpected deployment state: %+v", st.ActiveDeployment)
	}
	if st.CurrentSHA != fr.remoteSHA || st.CurrentVersion != "v0.2.0" {
		t.Fatalf("version not updated: %+v", st)
	}
	if st.ActiveDeployment.CaddyStatus != "active" {
		t.Fatalf("expected caddy active, got %q", st.ActiveDeployment.CaddyStatus)
	}
	for _, line := range st.Logs {
		if strings.Contains(line.Text, testToken) {
			t.Fatalf("token leaked into log line: %+v", line)
		}
	}
	if fr.hasCmd("docker compose down") || fr.hasCmd("git reset --hard") {
		t.Fatalf("destructive command executed")
	}
	// Incremental log cursor returns only new lines.
	tail := u.Status(st.NextSince)
	if len(tail.Logs) != 0 {
		t.Fatalf("expected 0 tail logs, got %d", len(tail.Logs))
	}
}

func TestAlreadyUpToDateIsIdempotent(t *testing.T) {
	fr := newDefaultRunner()
	fr.remoteSHA = fr.prevSHA
	fr.remoteVer = fr.prevVer
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.StartUpdate(false); err != nil {
		t.Fatal(err)
	}
	u.Wait()
	st := u.Status(0)
	if st.ActiveDeployment.Status != "up_to_date" {
		t.Fatalf("got %q, want up_to_date", st.ActiveDeployment.Status)
	}
	if fr.hasCmd("docker compose -f docker-compose.yml build") || fr.hasCmd("docker compose -f docker-compose.yml up") {
		t.Fatalf("should skip build and restart when already up to date")
	}
}

func TestDirtyWorkingTreeAbortsBeforePull(t *testing.T) {
	fr := newDefaultRunner()
	fr.dirty = " M docker-compose.yml"
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = u.StartUpdate(false)
	u.Wait()
	st := u.Status(0)
	if st.ActiveDeployment.Status != "failed" || st.ActiveDeployment.FailedStep != "preflight" {
		t.Fatalf("unexpected state: %+v", st.ActiveDeployment)
	}
	if fr.hasCmd("git merge") || fr.hasCmd("docker compose -f docker-compose.yml build") {
		t.Fatalf("should not pull or build on dirty working tree")
	}
}

func TestBuildFailureLeavesContainerUntouchedAndRestoresGit(t *testing.T) {
	fr := newDefaultRunner()
	fr.buildErr = errors.New("compile error")
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = u.StartUpdate(false)
	u.Wait()
	st := u.Status(0)
	if st.ActiveDeployment.Status != "failed" || st.ActiveDeployment.FailedStep != "build" || !st.ActiveDeployment.RolledBack {
		t.Fatalf("unexpected state: %+v", st.ActiveDeployment)
	}
	if fr.hasCmd("docker compose -f docker-compose.yml up") {
		t.Fatalf("must not restart container when build fails")
	}
	if !fr.hasCmd("git reset --keep " + fr.prevSHA) {
		t.Fatalf("expected git reset --keep rollback")
	}
}

func TestHealthFailureTriggersAutomaticRollback(t *testing.T) {
	fr := newDefaultRunner()
	fr.healthCodes = []int{503, 503, 200}
	cfg := testConfig(t)
	cfg.HealthTimeout = 1500 * time.Millisecond
	u, err := NewUpdater(cfg, fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = u.StartUpdate(false)
	u.Wait()
	st := u.Status(0)
	if st.ActiveDeployment.Status != "failed" || st.ActiveDeployment.FailedStep != "verify" || !st.ActiveDeployment.RolledBack {
		t.Fatalf("unexpected rollback state: %+v", st.ActiveDeployment)
	}
	if !fr.hasCmd("docker tag crm:rollback crm:v0.1.0") {
		t.Fatalf("expected rollback image re-tag")
	}
	if !fr.hasCmd("git reset --keep " + fr.prevSHA) {
		t.Fatalf("expected git checkout rollback")
	}
}

func TestPersistenceReloadsInterruptedState(t *testing.T) {
	cfg := testConfig(t)
	fr := newDefaultRunner()
	u1, err := NewUpdater(cfg, fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = u1.StartUpdate(false)
	u1.Wait()
	// Check JSON round-trip with a fresh Updater instance reading the same state dir.
	u2, err := NewUpdater(cfg, fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := u2.Status(0)
	if len(st.History) != 1 || st.History[0].Status != "succeeded" {
		b, _ := json.Marshal(st)
		t.Fatalf("history did not persist: %s", b)
	}
	if len(st.Logs) == 0 {
		t.Fatalf("logs did not persist")
	}
}

func TestCheckPopulatesPendingCommitsAndReleaseNotes(t *testing.T) {
	fr := newDefaultRunner()
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	st, err := u.Check(context.Background())
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if !st.UpdateAvailable || st.CommitsBehind != 2 || len(st.PendingCommits) != 2 {
		t.Fatalf("unexpected pending update info: %+v", st)
	}
	if !strings.Contains(st.ReleaseNotes, "Release notes preview") || strings.Contains(st.ReleaseNotes, "Old") {
		t.Fatalf("unexpected extracted release notes: %q", st.ReleaseNotes)
	}
}

func TestExtractChangelogSectionFallbackToUnreleased(t *testing.T) {
	md := "# Changelog\n## [Unreleased]\n### Added\n- Unreleased feature\n\n[Unreleased]: https://example.com"
	got := extractChangelogSection(md, "v0.1.0-3-gabcdef1")
	if !strings.Contains(got, "Unreleased feature") || strings.Contains(got, "example.com") {
		t.Fatalf("unexpected fallback extract: %q", got)
	}
}

func TestRollbackResetsGitBeforeRestartingPreviousContainer(t *testing.T) {
	fr := newDefaultRunner()
	fr.upErr = errors.New("boom on restart")
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.StartUpdate(false); err != nil {
		t.Fatal(err)
	}
	u.Wait()
	fr.mu.Lock()
	resetIdx, rollbackUpIdx := -1, -1
	upCount := 0
	for i, c := range fr.calls {
		cmd := c.Name + " " + strings.Join(c.Args, " ")
		if strings.HasPrefix(cmd, "git reset --keep ") && resetIdx == -1 {
			resetIdx = i
		}
		if strings.Contains(cmd, "compose") && strings.Contains(cmd, "up -d --no-deps") {
			upCount++
			if upCount == 2 {
				rollbackUpIdx = i
			}
		}
	}
	fr.mu.Unlock()
	if resetIdx == -1 || rollbackUpIdx == -1 || resetIdx > rollbackUpIdx {
		t.Fatalf("expected git reset --keep before rollback compose up, got resetIdx=%d rollbackUpIdx=%d", resetIdx, rollbackUpIdx)
	}
}

func TestCollectSecretsReadsRepoDotEnv(t *testing.T) {
	dir := t.TempDir()
	envSecret := "supersecretkeyfromcrmdotenv123456"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("CRM_ENCRYPTION_KEY="+envSecret+"\nPUBLIC_VAR=notsecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	secrets := collectSecrets("tokentokentoken", dir)
	found := false
	for _, s := range secrets {
		if s == envSecret {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected .env secret to be included in redaction list, got %v", secrets)
	}
}

func TestRollbackTagSavedBeforePullAndBuild(t *testing.T) {
	fr := newDefaultRunner()
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.StartUpdate(false); err != nil {
		t.Fatal(err)
	}
	u.Wait()
	fr.mu.Lock()
	tagIdx, mergeIdx, buildIdx := -1, -1, -1
	for i, c := range fr.calls {
		cmd := c.Name + " " + strings.Join(c.Args, " ")
		if cmd == "docker tag "+fr.imageID+" crm:rollback" && tagIdx == -1 {
			tagIdx = i
		}
		if strings.HasPrefix(cmd, "git merge --ff-only ") && mergeIdx == -1 {
			mergeIdx = i
		}
		if strings.Contains(cmd, " build crm") && buildIdx == -1 {
			buildIdx = i
		}
	}
	fr.mu.Unlock()
	if tagIdx == -1 || mergeIdx == -1 || buildIdx == -1 || tagIdx >= mergeIdx || tagIdx >= buildIdx {
		t.Fatalf("expected rollback tag before pull and build, got tagIdx=%d mergeIdx=%d buildIdx=%d", tagIdx, mergeIdx, buildIdx)
	}
}

func TestRollbackTagRefFallbackAndFailFast(t *testing.T) {
	// Matching imageRef fallback succeeds without failing.
	fr := newDefaultRunner()
	fr.tagErrBySrc = map[string]error{fr.imageID: errors.New("No such image: " + fr.imageID)}
	fr.imageRefID = fr.imageID
	u, err := NewUpdater(testConfig(t), fr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.StartUpdate(false); err != nil {
		t.Fatal(err)
	}
	u.Wait()
	st := u.Status(0)
	if st.ActiveDeployment.Status != "succeeded" || !fr.hasCmd("docker tag "+fr.imageRef+" crm:rollback") {
		t.Fatalf("expected ref fallback to succeed, got %+v", st.ActiveDeployment)
	}

	// Mismatched imageRef fails fast before pull or build.
	fr2 := newDefaultRunner()
	fr2.tagErrBySrc = map[string]error{fr2.imageID: errors.New("No such image: " + fr2.imageID)}
	fr2.imageRefID = "sha256:different"
	u2, err := NewUpdater(testConfig(t), fr2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u2.StartUpdate(false); err != nil {
		t.Fatal(err)
	}
	u2.Wait()
	st2 := u2.Status(0)
	if st2.ActiveDeployment.Status != "failed" || st2.ActiveDeployment.FailedStep != "preflight" || st2.ActiveDeployment.RolledBack {
		t.Fatalf("expected preflight fail-fast without rollback flag, got %+v", st2.ActiveDeployment)
	}
	if fr2.hasCmd("git merge") || fr2.hasCmd("docker compose -f docker-compose.yml build") || fr2.hasCmd("docker tag "+fr2.imageRef+" crm:rollback") {
		t.Fatalf("must not merge, build, or tag mismatched imageRef")
	}
}
