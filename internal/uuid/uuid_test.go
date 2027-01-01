package uuid

import (
	"strings"
	"testing"
)

func TestNewAndAPIKey(t *testing.T) {
	a, b := New(), New()
	if a == b || len(a) != 36 {
		t.Fatalf("invalid UUIDs: %q %q", a, b)
	}
	k := NewAPIKey()
	if !strings.HasPrefix(k, "crm_") || len(k) != 52 {
		t.Fatalf("unexpected API key format: %q", k)
	}
	if h := HashAPIKey(k); len(h) != 64 || h != HashAPIKey(k) {
		t.Fatalf("unexpected HashAPIKey output: %q", h)
	}
}
