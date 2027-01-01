package oauthscopes

import "testing"

func TestAllHasNoDuplicatesAndCoreScopes(t *testing.T) {
	scopes := All()
	if len(scopes) == 0 {
		t.Fatal("expected non-empty scope vocabulary")
	}
	seen := make(map[string]bool, len(scopes))
	for _, s := range scopes {
		if seen[s] {
			t.Fatalf("duplicate scope %q", s)
		}
		seen[s] = true
	}
	for _, want := range []string{"search:read", "contacts:read", "leads:write", "deals:write", "admin:write"} {
		if !seen[want] {
			t.Fatalf("missing core scope %q", want)
		}
	}
}
