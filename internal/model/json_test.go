package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWebhookAndIntegrationMarshalJSON(t *testing.T) {
	b, err := json.Marshal(Webhook{ID: "w1", Events: `["lead.created"]`})
	if err != nil || !strings.Contains(string(b), `"events":["lead.created"]`) {
		t.Fatalf("unexpected webhook JSON: %s %v", b, err)
	}
	b2, err := json.Marshal(Integration{ID: "i1", Config: `{"region":"us"}`})
	if err != nil || !strings.Contains(string(b2), `"config":{"region":"us"}`) {
		t.Fatalf("unexpected integration JSON: %s %v", b2, err)
	}
	b3, err := json.Marshal(Webhook{ID: "w2", Events: "invalid"})
	if err != nil || !strings.Contains(string(b3), `"events":[]`) {
		t.Fatalf("invalid events JSON should fall back to []: %s %v", b3, err)
	}
}
