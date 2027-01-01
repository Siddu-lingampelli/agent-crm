package webhooks

import "testing"

func TestWebhookMatchesEvent(t *testing.T) {
	if !webhookMatchesEvent([]string{"lead.created", "deal.*"}, "lead.created") {
		t.Fatal("exact event should match")
	}
	if !webhookMatchesEvent([]string{"deal.*"}, "deal.stage_changed") {
		t.Fatal("wildcard prefix should match")
	}
	if !webhookMatchesEvent([]string{"*"}, "anything.happened") {
		t.Fatal("global wildcard should match")
	}
	if webhookMatchesEvent([]string{"lead.created"}, "contact.created") {
		t.Fatal("unrelated event must not match")
	}
}
