// Package security implements security middleware for the HTTP server.
package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// SecurityConfig holds security-related configuration.
type SecurityConfig struct {
	// Rate limiting
	RateLimitEnabled bool
	RateLimitRPS     float64 // Requests per second
	RateLimitBurst   int     // Burst allowance

	// Request size limits
	MaxRequestBodySize int64 // bytes
	MaxUploadSize      int64 // bytes

	// CORS
	CORSAllowedOrigins   []string
	CORSAllowedMethods   []string
	CORSAllowedHeaders   []string
	CORSAllowCredentials bool
	TrustedProxies       []string

	// SSRF protection
	SSRFBlockPrivateIPs bool
	SSRFAllowedCIDRs    []string

	// Timeouts & outbound client limits
	RequestTimeout            time.Duration
	HTTPClientTimeout         time.Duration
	HTTPClientMaxResponseSize int64
	HTTPClientAllowedCIDRs    []string
	AuditLogMaxSize           int64
}

// DefaultSecurityConfig returns a production-ready security config.
func DefaultSecurityConfig() SecurityConfig {
	return SecurityConfig{
		RateLimitEnabled:          true,
		RateLimitRPS:              100,              // 100 requests per second
		RateLimitBurst:            200,              // burst of 200
		MaxRequestBodySize:        10 * 1024 * 1024, // 10 MB
		MaxUploadSize:             50 * 1024 * 1024, // 50 MB
		CORSAllowedOrigins:        []string{"http://localhost:5173", "http://localhost:5174", "http://localhost:5175"},
		CORSAllowedMethods:        []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		CORSAllowedHeaders:        []string{"Content-Type", "Authorization", "X-Requested-With", "X-CSRF-Token", "Idempotency-Key", "MCP-Protocol-Version", "Mcp-Session-Id", "Last-Event-ID"},
		CORSAllowCredentials:      true,
		SSRFBlockPrivateIPs:       true,
		RequestTimeout:            30 * time.Second,
		HTTPClientTimeout:         30 * time.Second,
		HTTPClientMaxResponseSize: 10 * 1024 * 1024,
		AuditLogMaxSize:           64 * 1024,
	}
}

// rateLimiter holds rate limiters per IP/client
type rateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	config   SecurityConfig
	lastSeen map[string]time.Time
}

func newRateLimiter(config SecurityConfig) *rateLimiter {
	return &rateLimiter{
		limiters: make(map[string]*rate.Limiter),
		config:   config,
		lastSeen: make(map[string]time.Time),
	}
}

func (rl *rateLimiter) getLimiter(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	if len(rl.limiters) >= 10000 {
		for key, seen := range rl.lastSeen {
			if now.Sub(seen) > 5*time.Minute {
				delete(rl.limiters, key)
				delete(rl.lastSeen, key)
			}
		}
		// Use one shared overflow bucket instead of allocating without a bound.
		if _, exists := rl.limiters[key]; !exists {
			key = "overflow"
		}
	}
	rl.lastSeen[key] = now

	limiter, exists := rl.limiters[key]
	if !exists {
		limiter = rate.NewLimiter(rate.Limit(rl.config.RateLimitRPS), rl.config.RateLimitBurst)
		rl.limiters[key] = limiter
	}
	return limiter
}

// RedactLogPath masks sensitive token/hash path segments before writing logs.
func RedactLogPath(path string) string {
	switch {
	case strings.HasPrefix(path, "/t/o/"):
		return "/t/o/[redacted]"
	case strings.HasPrefix(path, "/t/c/"):
		return "/t/c/[redacted]"
	case strings.HasPrefix(path, "/api/v1/mcp/tokens/"):
		return "/api/v1/mcp/tokens/[redacted]"
	default:
		return path
	}
}

// RateLimitMiddleware returns a middleware that enforces rate limiting per IP.
func RateLimitMiddleware(config SecurityConfig, log *slog.Logger) func(http.Handler) http.Handler {
	if !config.RateLimitEnabled {
		return func(next http.Handler) http.Handler {
			return next
		}
	}

	limiter := newRateLimiter(config)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Extract client IP (respects X-Forwarded-For only from configured trusted proxies).
			clientIP := ClientIP(r, config.TrustedProxies)

			// Get rate limiter for this IP
			rl := limiter.getLimiter(clientIP)

			// Check if request is allowed
			if !rl.Allow() {
				log.Warn("rate limit exceeded", "ip", clientIP, "path", RedactLogPath(r.URL.Path))
				w.Header().Set("Retry-After", "1")
				http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequestSizeMiddleware limits the request body size.
func RequestSizeMiddleware(config SecurityConfig, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			maxBytes := config.MaxRequestBodySize
			if config.MaxUploadSize > maxBytes && (r.URL.Path == "/api/v1/admin/backup/import" || strings.HasSuffix(r.URL.Path, "/import")) {
				maxBytes = config.MaxUploadSize
			}
			// Check Content-Length header
			if r.ContentLength > maxBytes {
				log.Warn("request body too large", "content_length", r.ContentLength, "max", maxBytes, "ip", ClientIP(r, config.TrustedProxies))
				http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
				return
			}

			// Wrap body reader with a limit reader
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

			next.ServeHTTP(w, r)
		})
	}
}

// CORSMiddleware handles Cross-Origin Resource Sharing.
func CORSMiddleware(config SecurityConfig, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")

			// Check if origin is allowed
			allowed := false
			for _, o := range config.CORSAllowedOrigins {
				if origin != "" && (o == origin || (o == "*" && !config.CORSAllowCredentials)) {
					allowed = true
					break
				}
			}

			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				if config.CORSAllowCredentials {
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}

			// Handle preflight requests
			if r.Method == http.MethodOptions {
				if allowed {
					w.Header().Set("Access-Control-Allow-Methods", strings.Join(config.CORSAllowedMethods, ", "))
					w.Header().Set("Access-Control-Allow-Headers", strings.Join(config.CORSAllowedHeaders, ", "))
					w.Header().Set("Access-Control-Max-Age", "86400")
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeadersMiddleware adds security-related HTTP headers.
func SecurityHeadersMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return SecurityHeadersMiddlewareWithOptions(log, false)
}

// SecurityHeadersMiddlewareWithOptions adds security headers and emits HSTS
// whenever the connection uses TLS or forceHSTS is enabled (behind a TLS proxy).
func SecurityHeadersMiddlewareWithOptions(log *slog.Logger, forceHSTS bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; img-src 'self' data: https:; font-src 'self' data: https://fonts.gstatic.com; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
			if r.TLS != nil || forceHSTS {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}

			next.ServeHTTP(w, r)
		})
	}
}

// TimeoutMiddleware adds request timeout.
func TimeoutMiddleware(config SecurityConfig, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), config.RequestTimeout)
			defer cancel()

			r = r.WithContext(ctx)

			// Keep ResponseWriter ownership on the serving goroutine. Database and
			// outbound calls observe ctx; the server enforces socket deadlines.
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP returns the direct peer address unless it falls inside trustedProxies,
// in which case it walks X-Forwarded-For from right to left and returns the
// first untrusted hop.
func ClientIP(r *http.Request, trustedProxies []string) string {
	direct := getClientIP(r)
	if len(trustedProxies) == 0 {
		return direct
	}
	peerIP := net.ParseIP(strings.Trim(direct, "[]"))
	if peerIP == nil || !ipInList(peerIP, trustedProxies) {
		return direct
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return direct
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.Trim(strings.TrimSpace(parts[i]), "[]")
		ip := net.ParseIP(candidate)
		if ip == nil {
			continue
		}
		if !ipInList(ip, trustedProxies) {
			return ip.String()
		}
	}
	return direct
}

func ipInList(ip net.IP, list []string) bool {
	for _, entry := range list {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if parsed := net.ParseIP(entry); parsed != nil && parsed.Equal(ip) {
			return true
		}
		if _, n, err := net.ParseCIDR(entry); err == nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// getClientIP extracts the direct peer IP from the request.
func getClientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return strings.Trim(r.RemoteAddr, "[]")
	}
	return strings.Trim(ip, "[]")
}

// isPrivateIP checks if an IP is in private ranges.
// ValidateOutboundHost blocks hostnames that resolve only to private/loopback/link-local
// addresses (SSRF protection for non-HTTP outbound connections such as IMAP).
func ValidateOutboundHost(ctx context.Context, host string, blockPrivate bool, allowedCIDRs []string) error {
	if strings.TrimSpace(host) == "" {
		return errors.New("host required")
	}
	// Literal IP: check directly, no DNS.
	if ip := net.ParseIP(host); ip != nil {
		if blockPrivate && isPrivateIP(ip.String()) {
			if !cidrAllowed(ip, allowedCIDRs) {
				return errors.New("private/loopback IP addresses are blocked")
			}
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("resolve host: %w", err)
	}
	if len(ips) == 0 {
		return errors.New("hostname resolved to no addresses")
	}
	for _, a := range ips {
		if blockPrivate && isPrivateIP(a.IP.String()) && !cidrAllowed(a.IP, allowedCIDRs) {
			return fmt.Errorf("host %s resolves to blocked address %s", host, a.IP)
		}
	}
	return nil
}

// DialOutboundContext resolves a host once, validates every resulting address,
// then dials one of those exact addresses. This prevents DNS rebinding between
// SSRF validation and the network connection.
func DialOutboundContext(ctx context.Context, network, host string, port int, blockPrivate bool, allowedCIDRs []string, timeout time.Duration) (net.Conn, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("host required")
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("port must be between 1 and 65535")
	}
	var addresses []net.IPAddr
	if ip := net.ParseIP(host); ip != nil {
		addresses = []net.IPAddr{{IP: ip}}
	} else {
		resolved, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("resolve host: %w", err)
		}
		addresses = resolved
	}
	if len(addresses) == 0 {
		return nil, errors.New("hostname resolved to no addresses")
	}
	for _, address := range addresses {
		if blockPrivate && isPrivateIP(address.IP.String()) && !cidrAllowed(address.IP, allowedCIDRs) {
			return nil, fmt.Errorf("host %s resolves to blocked address %s", host, address.IP)
		}
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, address := range addresses {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(address.IP.String(), strconv.Itoa(port)))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func cidrAllowed(ip net.IP, cidrs []string) bool {
	for _, c := range cidrs {
		if _, n, err := net.ParseCIDR(c); err == nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

func isPrivateIP(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return true
	}
	if !parsedIP.IsGlobalUnicast() || parsedIP.IsPrivate() || parsedIP.IsLoopback() || parsedIP.IsLinkLocalUnicast() {
		return true
	}

	// Check private ranges
	privateRanges := []string{
		"0.0.0.0/8",
		"192.0.0.0/24",
		"198.18.0.0/15",
		"240.0.0.0/4",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"2001::/32",
		"2002::/16",
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"100.64.0.0/10",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
	}

	for _, cidr := range privateRanges {
		_, network, _ := net.ParseCIDR(cidr)
		if network.Contains(parsedIP) {
			return true
		}
	}

	return false
}

// SSRFProtectionMiddleware protects against Server-Side Request Forgery.
func SSRFProtectionMiddleware(config SecurityConfig, log *slog.Logger) func(http.Handler) http.Handler {
	if !config.SSRFBlockPrivateIPs {
		return func(next http.Handler) http.Handler {
			return next
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// This middleware should wrap HTTP client calls that make outbound requests
			// For now, we just log - the actual protection is in the HTTP client used for webhooks/integrations
			next.ServeHTTP(w, r)
		})
	}
}

// ValidateSSRFURL validates a URL for SSRF protection.
// Returns error if URL points to private/internal addresses.
func ValidateSSRFURL(rawURL string, config SecurityConfig) error {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	// Block non-HTTP(S) schemes
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return errors.New("only http and https schemes allowed")
	}

	host := parsedURL.Hostname()
	if host == "" || parsedURL.User != nil {
		return errors.New("URL must have a host and no user credentials")
	}

	// Resolve hostname with a bounded timeout.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return errors.New("failed to resolve hostname")
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		ips = append(ips, a.IP)
	}

	// Parse allowed networks from config
	allowedNetworks := make([]*net.IPNet, 0)
	for _, cidr := range config.SSRFAllowedCIDRs {
		_, network, err := net.ParseCIDR(cidr)
		if err == nil {
			allowedNetworks = append(allowedNetworks, network)
		}
	}

	for _, ip := range ips {
		if isPrivateIP(ip.String()) {
			// Check if explicitly allowed
			allowed := false
			for _, network := range allowedNetworks {
				if network.Contains(ip) {
					allowed = true
					break
				}
			}
			if !allowed {
				return errors.New("access to private IP addresses is blocked")
			}
		}
	}

	return nil
}

// CrossOriginMiddleware protects cookie-authenticated writes, including login
// and logout, using browser Origin and Fetch Metadata headers.
func CrossOriginMiddleware(origins []string) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	for _, origin := range origins {
		if origin != "*" {
			_ = protection.AddTrustedOrigin(strings.TrimSpace(origin))
		}
	}
	return protection.Handler
}

// CSRFConfig holds double-submit cookie CSRF settings.
type CSRFConfig struct {
	Enabled      bool
	HeaderName   string // expected request header carrying the token
	CookieName   string // cookie holding the token (readable by the SPA)
	TokenBytes        int    // random bytes behind each token
	CookieSecure      bool
	CookieSameSite    http.SameSite
	SessionCookieName string
	// ExemptPaths are exact paths that may issue state-changing requests
	// before any CSRF cookie exists (e.g. the initial login). They must be
	// covered by other protections such as cross-origin checks.
	ExemptPaths []string
}

func (c CSRFConfig) withDefaults() CSRFConfig {
	if c.HeaderName == "" {
		c.HeaderName = "X-CSRF-Token"
	}
	if c.CookieName == "" {
		c.CookieName = "csrf_token"
	}
	if c.TokenBytes <= 0 {
		c.TokenBytes = 32
	}
	return c
}

// CSRFMiddleware implements the double-submit cookie pattern: every response
// carries a CSRF cookie (readable by JavaScript, not HttpOnly), and every
// state-changing request must echo it in the configured header. Requests
// authenticated with a Bearer token instead of cookies (MCP API keys) are
// exempt because they cannot be forged cross-site.
func CSRFMiddleware(config CSRFConfig) func(http.Handler) http.Handler {
	config = config.withDefaults()
	if !config.Enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	safe := func(method string) bool {
		switch method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			return true
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ""
			if existing, err := r.Cookie(config.CookieName); err == nil {
				token = existing.Value
			}
			if token == "" {
				var err error
				token, err = newCSRFToken(config.TokenBytes)
				if err != nil {
					http.Error(w, "csrf token unavailable", http.StatusInternalServerError)
					return
				}
				http.SetCookie(w, &http.Cookie{
					Name:     config.CookieName,
					Value:    token,
					Path:     "/",
					SameSite: func() http.SameSite {
						if config.CookieSameSite != 0 {
							return config.CookieSameSite
						}
						return http.SameSiteLaxMode
					}(),
					Secure: config.CookieSecure || r.TLS != nil,
				})
			}
			if safe(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			isMCPEndpoint := r.URL.Path == "/mcp" || r.URL.Path == "/api/v1/mcp"
			// Bearer-authenticated MCP clients are not cookie sessions. Only
			// exempt MCP routes (matching SessionMiddleware) and match scheme
			// case-insensitively per RFC 7235.
			if isMCPEndpoint && strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Authorization"))), "bearer ") {
				next.ServeHTTP(w, r)
				return
			}
			// Unauthenticated MCP discovery requests (no session cookie) must
			// reach handleMCP to receive the RFC 9728 WWW-Authenticate challenge,
			// even if a stale csrf_token cookie is present.
			if isMCPEndpoint {
				sessCookieName := config.SessionCookieName
				if sessCookieName == "" {
					sessCookieName = "crm_session"
				}
				if _, err := r.Cookie(sessCookieName); err != nil {
					next.ServeHTTP(w, r)
					return
				}
			}
			// Paths that must work before any CSRF cookie exists (initial login).
			for _, p := range config.ExemptPaths {
				if r.URL.Path == p {
					next.ServeHTTP(w, r)
					return
				}
			}
			header := r.Header.Get(config.HeaderName)
			cookie, err := r.Cookie(config.CookieName)
			if err != nil || cookie.Value == "" || header == "" ||
				subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) != 1 {
				http.Error(w, "csrf validation failed", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func newCSRFToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

var htmlHrefPattern = regexp.MustCompile(`(?i)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)

// ExtractLinkTargets returns the absolute http(s) URLs that appear as link
// targets in an HTML email body, in document order and deduplicated.
//
// It is used to record the allowlist of URLs a tracked email may redirect to,
// so the public click-tracking endpoint cannot be used as an open redirector.
// Kept in this leaf package (imported by both the email and mail services)
// rather than in either service, which would create an import cycle.
func ExtractLinkTargets(body string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, match := range htmlHrefPattern.FindAllStringSubmatch(body, -1) {
		raw := match[1]
		if raw == "" {
			raw = match[2]
		}
		if raw == "" {
			raw = match[3]
		}
		target := strings.TrimSpace(html.UnescapeString(raw))
		lower := strings.ToLower(target)
		if (!strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://")) || seen[target] {
			continue
		}
		seen[target] = true
		out = append(out, target)
	}
	return out
}
