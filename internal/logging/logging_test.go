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
