package alert

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendWebhooks(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()

	sender := &Sender{HTTP: srv.Client()}
	msg := Message{Title: "DOWN: Home page", Text: "down from Mumbai", Monitor: "Home page"}

	tests := []struct {
		kind  string
		field string // the JSON field that must contain the title
	}{
		{KindSlack, "text"},
		{KindDiscord, "content"},
		{KindWebhook, "title"},
	}
	for _, tt := range tests {
		got = nil
		if err := sender.Send(t.Context(), tt.kind, srv.URL, msg); err != nil {
			t.Fatalf("%s: %v", tt.kind, err)
		}
		text, _ := got[tt.field].(string)
		if !strings.Contains(text, msg.Title) {
			t.Errorf("%s: field %q = %q, want it to contain %q", tt.kind, tt.field, text, msg.Title)
		}
	}
}

func TestSendFailsOnErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	sender := &Sender{HTTP: srv.Client()}
	if err := sender.Send(t.Context(), KindWebhook, srv.URL, Message{}); err == nil {
		t.Error("err = nil, want an error for a 404")
	}
}
