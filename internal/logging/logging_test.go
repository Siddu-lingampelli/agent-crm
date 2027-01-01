package logging

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactAttrHandlesNonStringAndErrors(t *testing.T) {
	keyAttr := RedactAttr(slog.Int("api_key", 12345))
	if keyAttr.Value.Kind() != slog.KindString || keyAttr.Value.String() != Redacted {
		t.Fatalf("expected non-string sensitive key to be redacted, got %v", keyAttr)
	}

	errAttr := RedactAttr(slog.Any("error", errors.New("Authorization: Bearer supersecretvalue12345")))
	if strings.Contains(errAttr.Value.String(), "supersecretvalue12345") {
		t.Fatalf("expected bearer token in error attr to be redacted, got %q", errAttr.Value.String())
	}
	if !strings.Contains(errAttr.Value.String(), Redacted) {
		t.Fatalf("expected %q in redacted error attr, got %q", Redacted, errAttr.Value.String())
	}
}

func TestRedactCoversTokensSealedAndJWT(t *testing.T) {
	raw := "cb?access_token=at123&refresh_token=rt456&client_secret=cs789&code_verifier=cv000&api_key=ak111 enc:v1:YWJjZGVmMTIzNDU2 eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1MSJ9.c2lnbmF0dXJlMTIz {\"access_token\":\"jat999\",\"client_secret\":\"jcs888\"}"
	got := Redact(raw)
	for _, leak := range []string{"at123", "rt456", "cs789", "cv000", "ak111", "YWJjZGVmMTIzNDU2", "eyJhbGciOiJIUzI1NiJ9", "jat999", "jcs888"} {
		if strings.Contains(got, leak) {
			t.Fatalf("secret %q leaked in %q", leak, got)
		}
	}
}
