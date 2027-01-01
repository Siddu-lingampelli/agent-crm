// Package httpserver — cached GitHub Releases feed and CHANGELOG.md parser.
package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"crm.local/internal/jsonutil"
)

const (
	defaultGitHubRepo      = "Siddu-lingampelli/agent-crm"
	defaultReleaseInterval = 30 * time.Minute
	maxGitHubBodyBytes     = 2 << 20   // 2 MiB
	maxChangelogReadBytes  = 128 << 10 // 128 KiB
	maxReleaseNoteBytes    = 16 << 10  // 16 KiB
)

var (
	githubRepoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	semverRe     = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z.-]+))?$`)
	clHeadingRe  = regexp.MustCompile(`^##\s+(.+)$`)
	clSubHeadRe  = regexp.MustCompile(`^###\s+(.+)$`)
	clBracketRe  = regexp.MustCompile(`^\[([^\]]+)\](?:\s*[-–—]\s*(.+))?$`)
	clRefLinkRe  = regexp.MustCompile(`^\[[^\]]+\]:\s`)
)

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// ReleaseSection is a structured group of release-note bullet points.
type ReleaseSection struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

// GitHubRelease is the sanitized subset of a GitHub Release returned to clients.
type GitHubRelease struct {
	TagName     string           `json:"tag_name"`
	Name        string           `json:"name"`
	Body        string           `json:"body,omitempty"`
	Sections    []ReleaseSection `json:"sections,omitempty"`
	URL         string           `json:"url"`
	Prerelease  bool             `json:"prerelease"`
	PublishedAt string           `json:"published_at"`
}

// ChangelogEntry represents one parsed version heading in CHANGELOG.md.
type ChangelogEntry struct {
	Version  string           `json:"version"`
	Date     string           `json:"date,omitempty"`
	Heading  string           `json:"heading"`
	Sections []ReleaseSection `json:"sections"`
}

// ReleaseSnapshot is the cached release and changelog state served by the API.
type ReleaseSnapshot struct {
	CurrentVersion  string           `json:"current_version"`
	GitHubRepo      string           `json:"github_repo"`
	LatestRelease   *GitHubRelease   `json:"latest_release,omitempty"`
	Releases        []GitHubRelease  `json:"releases"`
	Changelog       []ChangelogEntry `json:"changelog"`
	UpdateAvailable bool             `json:"update_available"`
	LastCheckedAt   string           `json:"last_checked_at,omitempty"`
	CheckError      string           `json:"check_error,omitempty"`
}

// ReleaseFeed polls GitHub Releases on a 30-minute interval with ETag caching.
type ReleaseFeed struct {
	repo           string
	token          string
	baseURL        string
	currentVersion string
	changelogPath  string
	interval       time.Duration
	client         *http.Client
	log            *slog.Logger

	fetchMu sync.Mutex

	mu            sync.RWMutex
	etag          string
	releases      []GitHubRelease
	lastCheckedAt time.Time
	lastError     string
	changelog     []ChangelogEntry
	bgWG          sync.WaitGroup
	bgCancel      context.CancelFunc
}

// NewReleaseFeed builds a cached GitHub Releases + CHANGELOG.md feed.
func NewReleaseFeed(repo, token, currentVersion, changelogPath string, log *slog.Logger) *ReleaseFeed {
	repo = strings.TrimSpace(repo)
	if !githubRepoRe.MatchString(repo) {
		repo = defaultGitHubRepo
	}
	if strings.TrimSpace(changelogPath) == "" {
		changelogPath = "CHANGELOG.md"
	}
	if log == nil {
		log = slog.Default()
	}
	f := &ReleaseFeed{
		repo:           repo,
		token:          strings.TrimSpace(token),
		baseURL:        "https://api.github.com",
		currentVersion: strings.TrimSpace(currentVersion),
		changelogPath:  changelogPath,
		interval:       defaultReleaseInterval,
		log:            log,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	f.loadChangelog()
	return f
}

func (f *ReleaseFeed) loadChangelog() {
	raw, err := os.ReadFile(f.changelogPath)
	if err != nil {
		return
	}
	if len(raw) > maxChangelogReadBytes {
		cut := maxChangelogReadBytes
		for cut > 0 && !utf8.RuneStart(raw[cut]) {
			cut--
		}
		raw = raw[:cut]
	}
	f.mu.Lock()
	f.changelog = parseChangelog(string(raw))
	f.mu.Unlock()
}

// StartAutoCheck performs an initial background check and polls every 30 minutes until ctx ends or Stop is called.
func (f *ReleaseFeed) StartAutoCheck(ctx context.Context) {
	if f.interval <= 0 {
		return
	}
	f.mu.Lock()
	if f.bgCancel != nil {
		f.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	f.bgCancel = cancel
	f.bgWG.Add(1)
	f.mu.Unlock()
	go func() {
		defer f.bgWG.Done()
		run := func() {
			checkCtx, cancel := context.WithTimeout(runCtx, 15*time.Second)
			defer cancel()
			if err := f.Refresh(checkCtx, false); err != nil && runCtx.Err() == nil {
				f.log.Warn("github release check failed", "repo", f.repo, "error", err)
			}
		}
		select {
		case <-runCtx.Done():
			return
		case <-time.After(5 * time.Second):
			run()
		}
		ticker := time.NewTicker(f.interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

// Stop cancels the background release checker and waits for it to exit.
func (f *ReleaseFeed) Stop() {
	f.mu.Lock()
	cancel := f.bgCancel
	f.bgCancel = nil
	f.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	f.bgWG.Wait()
}

// Refresh fetches published GitHub Releases if the cache expired or force is true.
func (f *ReleaseFeed) Refresh(ctx context.Context, force bool) error {
	f.fetchMu.Lock()
	defer f.fetchMu.Unlock()

	f.mu.RLock()
	fresh := !f.lastCheckedAt.IsZero() && time.Since(f.lastCheckedAt) < f.interval
	etag := f.etag
	f.mu.RUnlock()
	if fresh && !force {
		return nil
	}

	endpoint := strings.TrimRight(f.baseURL, "/") + "/repos/" + f.repo + "/releases?per_page=10"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "torq-crm/"+f.currentVersion)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		f.recordError("Could not reach GitHub Releases API.")
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotModified {
		f.mu.Lock()
		f.lastCheckedAt = time.Now().UTC()
		f.lastError = ""
		f.mu.Unlock()
		return nil
	}
	if resp.StatusCode == http.StatusNotFound {
		f.recordError("GitHub repository or releases endpoint was not found.")
		return errors.New("github releases endpoint returned 404")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		f.recordError("GitHub API rate limit reached; try again later.")
		return errors.New("github releases API rate limited")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		f.recordError("GitHub Releases API returned an unexpected status.")
		return errors.New("github releases API returned non-2xx")
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGitHubBodyBytes))
	if err != nil {
		f.recordError("Failed to read GitHub Releases response.")
		return err
	}

	var raw []struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
		PublishedAt string `json:"published_at"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		f.recordError("GitHub Releases response could not be parsed.")
		return err
	}

	parsed := make([]GitHubRelease, 0, len(raw))
	for _, r := range raw {
		if r.Draft || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		urlStr := ""
		if strings.HasPrefix(r.HTMLURL, "https://github.com/") {
			urlStr = r.HTMLURL
		}
		name := strings.TrimSpace(r.Name)
		if name == "" {
			name = r.TagName
		}
		cleanBody := strings.TrimSpace(r.Body)
		if len(cleanBody) > maxReleaseNoteBytes {
			cleanBody = truncateUTF8Bytes(cleanBody, maxReleaseNoteBytes) + "\n...[truncated]"
		}
		parsed = append(parsed, GitHubRelease{
			TagName:     strings.TrimSpace(r.TagName),
			Name:        name,
			Body:        cleanBody,
			Sections:    parseSections(cleanBody),
			URL:         urlStr,
			Prerelease:  r.Prerelease,
			PublishedAt: r.PublishedAt,
		})
	}

	f.mu.Lock()
	f.releases = parsed
	if nextETag := strings.TrimSpace(resp.Header.Get("ETag")); nextETag != "" {
		f.etag = nextETag
	}
	f.lastCheckedAt = time.Now().UTC()
	f.lastError = ""
	f.mu.Unlock()
	return nil
}

func (f *ReleaseFeed) recordError(msg string) {
	f.mu.Lock()
	f.lastError = msg
	f.mu.Unlock()
}

// Snapshot returns the current cached releases and parsed changelog without hitting GitHub.
func (f *ReleaseFeed) Snapshot() ReleaseSnapshot {
	f.mu.RLock()
	defer f.mu.RUnlock()

	releases := make([]GitHubRelease, len(f.releases))
	copy(releases, f.releases)
	changelog := make([]ChangelogEntry, len(f.changelog))
	copy(changelog, f.changelog)

	var latest *GitHubRelease
	for i := range releases {
		if !releases[i].Prerelease {
			c := releases[i]
			latest = &c
			break
		}
	}
	if latest == nil && len(releases) > 0 {
		c := releases[0]
		latest = &c
	}

	lastChecked := ""
	if !f.lastCheckedAt.IsZero() {
		lastChecked = f.lastCheckedAt.Format(time.RFC3339)
	}
	updateAvail := latest != nil && isNewerSemver(latest.TagName, f.currentVersion)

	return ReleaseSnapshot{
		CurrentVersion:  f.currentVersion,
		GitHubRepo:      f.repo,
		LatestRelease:   latest,
		Releases:        releases,
		Changelog:       changelog,
		UpdateAvailable: updateAvail,
		LastCheckedAt:   lastChecked,
		CheckError:      f.lastError,
	}
}

// ServeHTTP serves GET /api/v1/releases using the in-memory 30-minute cache.
func (f *ReleaseFeed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	jsonutil.Write(w, http.StatusOK, f.Snapshot())
}

// IsValidGitHubRepo reports whether repo matches "owner/name".
func IsValidGitHubRepo(repo string) bool {
	return githubRepoRe.MatchString(strings.TrimSpace(repo))
}

// isNewerSemver reports whether candidate is strictly newer than current (MAJOR.MINOR.PATCH).
func isNewerSemver(candidate, current string) bool {
	cMaj, cMin, cPat, cPre, ok1 := parseSemver(candidate)
	rMaj, rMin, rPat, rPre, ok2 := parseSemver(current)
	if !ok1 || !ok2 {
		return false
	}
	if cMaj != rMaj {
		return cMaj > rMaj
	}
	if cMin != rMin {
		return cMin > rMin
	}
	if cPat != rPat {
		return cPat > rPat
	}
	// Release beats prerelease at the same core version.
	return rPre != "" && cPre == ""
}

func parseSemver(v string) (int, int, int, string, bool) {
	m := semverRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return 0, 0, 0, "", false
	}
	maj, _ := strconv.Atoi(m[1])
	minV, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return maj, minV, pat, m[4], true
}

func parseChangelog(md string) []ChangelogEntry {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var entries []ChangelogEntry
	var curHeading, curBody strings.Builder
	inEntry := false

	flush := func() {
		if !inEntry {
			return
		}
		heading := strings.TrimSpace(curHeading.String())
		body := strings.TrimSpace(curBody.String())
		version, date := heading, ""
		if m := clBracketRe.FindStringSubmatch(heading); m != nil {
			version = strings.TrimSpace(m[1])
			date = strings.TrimSpace(m[2])
		}
		sections := parseSections(body)
		if len(sections) > 0 {
			entries = append(entries, ChangelogEntry{
				Version:  version,
				Date:     date,
				Heading:  heading,
				Sections: sections,
			})
		}
		curHeading.Reset()
		curBody.Reset()
	}

	for _, line := range lines {
		if clRefLinkRe.MatchString(line) {
			flush()
			inEntry = false
			continue
		}
		if m := clHeadingRe.FindStringSubmatch(line); m != nil {
			flush()
			inEntry = true
			curHeading.WriteString(m[1])
			continue
		}
		if inEntry {
			curBody.WriteString(line)
			curBody.WriteByte('\n')
		}
	}
	flush()
	return entries
}

func parseSections(md string) []ReleaseSection {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var sections []ReleaseSection
	var cur *ReleaseSection

	ensure := func(title string) {
		if cur != nil && len(cur.Items) > 0 {
			sections = append(sections, *cur)
		}
		cur = &ReleaseSection{Title: strings.TrimSpace(title)}
	}

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ">") {
			continue
		}
		if m := clSubHeadRe.FindStringSubmatch(line); m != nil {
			ensure(m[1])
			continue
		}
		if strings.HasPrefix(line, "## ") {
			ensure(strings.TrimPrefix(line, "## "))
			continue
		}
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			if cur == nil {
				cur = &ReleaseSection{Title: "Highlights"}
			}
			item := strings.TrimSpace(line[2:])
			if item != "" {
				cur.Items = append(cur.Items, item)
			}
		} else if cur != nil && len(cur.Items) == 0 && !strings.HasPrefix(line, "#") {
			cur.Items = append(cur.Items, line)
		}
	}
	if cur != nil && len(cur.Items) > 0 {
		sections = append(sections, *cur)
	}
	return sections
}
