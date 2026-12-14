package main

import "testing"

func TestCheckFallback(t *testing.T) {
	tests := []struct {
		kind, target string
		ok           bool
	}{
		{"discord", "https://discord.com/api/webhooks/1/abc", true},
		{"slack", "https://hooks.slack.com/services/T/B/x", true},
		{"webhook", "http://127.0.0.1:9000/", true},
		{"discrod", "https://discord.com/api/webhooks/1/abc", false}, // typo
		{"email", "me@example.com", false},                           // the probe cannot send email
		{"webhook", "discord.com/api/webhooks/1/abc", false},         // no http://
		{"webhook", "https://", false},                               // no host
	}
	for _, tt := range tests {
		err := checkFallback(tt.kind, tt.target)
		if (err == nil) != tt.ok {
			t.Errorf("checkFallback(%q, %q) = %v, want ok %v", tt.kind, tt.target, err, tt.ok)
		}
	}
}
