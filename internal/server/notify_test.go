package server

import (
	"strings"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

func TestStateMessage(t *testing.T) {
	m := store.Monitor{Name: "Home page", Target: "https://example.com", State: store.StateDown, FailingRegions: "Mumbai, Ohio"}
	msg := stateMessage(m, store.StateUp, time.Now())
	if msg.Title != "DOWN: Home page" {
		t.Errorf("Title = %q", msg.Title)
	}
	if !strings.Contains(msg.Text, "Mumbai, Ohio") {
		t.Errorf("Text does not name the failing regions: %q", msg.Text)
	}

	m.State = store.StateUp
	if msg := stateMessage(m, store.StateDown, time.Now()); msg.Title != "RECOVERED: Home page" {
		t.Errorf("recovery Title = %q", msg.Title)
	}
}
