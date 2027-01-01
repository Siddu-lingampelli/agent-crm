// Package logging provides structured logging helpers with secret redaction.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
)

// Redacted is the placeholder substituted for secret values in log output.
const Redacted = "[REDACTED]"

// sensitiveKeys are key fragments that trigger value redaction.
var sensitiveKeys = []string{
	"password", "passwd", "secret", "token", "apikey", "api_key",
	"authorization", "cookie", "session", "credential", "private_key", "encryption_key",
}

// New builds a slog logger writing to stdout at the given format and level.
func New(format, level string) *slog.Logger {
	opts := &slog.HandlerOptions{
		Level:       parseLevel(level),
		AddSource:   true,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr { return RedactAttr(a) },
	}

	var w io.Writer = os.Stdout
	var handler slog.Handler

	if strings.EqualFold(format, "json") {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}

	return slog.New(handler)
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Redact returns s with secret-looking values masked. Used for
// error messages that may embed credentials before reaching the log.
func Redact(s string) string {
	if s == "" {
		return s
	}
	out := s
	// Collapse obvious bearer/basic credentials.
	out = bearerRe.ReplaceAllString(out, "Bearer "+Redacted)
	out = basicRe.ReplaceAllString(out, "Basic "+Redacted)
	out = crmAPIKeyRe.ReplaceAllString(out, "crm_"+Redacted)
	out = sealedRe.ReplaceAllString(out, "enc:v1:"+Redacted)
	out = jwtRe.ReplaceAllString(out, Redacted)
	out = querySecretRe.ReplaceAllString(out, "${1}${2}="+Redacted)
	out = jsonSecretRe.ReplaceAllString(out, "${1}${2}\":\""+Redacted+"\"")
	return out
}

var (
	bearerRe      = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9\-._~+/]+=*`)
	basicRe       = regexp.MustCompile(`(?i)basic\s+[A-Za-z0-9+/]+=*`)
	crmAPIKeyRe   = regexp.MustCompile(`crm_[0-9a-fA-F]{32,}`)
	sealedRe      = regexp.MustCompile(`enc:v1:[A-Za-z0-9+/=]+`)
	jwtRe         = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	querySecretRe = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])((?:access_|refresh_|id_|csrf_)?token|client_secret|code_verifier|password|passwd|secret|code|api_?key)=[^&\s]+`)
	jsonSecretRe  = regexp.MustCompile(`(?i)(")((?:access_|refresh_|id_|csrf_)?token|client_secret|code_verifier|password|passwd|secret|api_?key)"\s*:\s*"[^"]*"`)
)

// RedactAttr drops or masks attribute values whose key looks sensitive.
func RedactAttr(a slog.Attr) slog.Attr {
	k := strings.ToLower(a.Key)
	if k == "key" || strings.HasSuffix(k, "_key") {
		return slog.String(a.Key, Redacted)
	}
	for _, frag := range sensitiveKeys {
		if strings.Contains(k, frag) {
			return slog.String(a.Key, Redacted)
		}
	}
	switch a.Value.Kind() {
	case slog.KindString:
		v := a.Value.String()
		if red := Redact(v); red != v {
			a.Value = slog.StringValue(red)
		}
	case slog.KindAny:
		switch v := a.Value.Any().(type) {
		case error:
			if v != nil {
				s := v.Error()
				if red := Redact(s); red != s {
					return slog.String(a.Key, red)
				}
			}
		case fmt.Stringer:
			if v != nil {
				s := v.String()
				if red := Redact(s); red != s {
					return slog.String(a.Key, red)
				}
			}
		}
	}
	return a
}

// SafeError formats an error for logging, applying redaction.
func SafeError(err error) string {
	if err == nil {
		return ""
	}
	return Redact(fmt.Sprintf("%v", err))
}
