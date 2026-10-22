// Package alert delivers notifications to email, chat apps and webhooks.
package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Kinds of alert destination.
const (
	KindEmail   = "email"   // Target is an email address
	KindSlack   = "slack"   // Target is a Slack incoming-webhook URL
	KindDiscord = "discord" // Target is a Discord webhook URL
	KindWebhook = "webhook" // Target is any URL; it receives the Message as JSON
)

// Kinds lists every destination kind, in the order the portal shows them.
var Kinds = []string{KindEmail, KindSlack, KindDiscord, KindWebhook}

// Message is one notification. The JSON form is what a custom webhook gets.
type Message struct {
	Title   string    `json:"title"`   // one line, e.g. "DOWN: Home page"
	Text    string    `json:"text"`    // the details
	Monitor string    `json:"monitor"` // monitor name, empty for non-monitor alerts
	State   string    `json:"state"`   // the new state, if any
	Regions string    `json:"regions"` // regions that saw the problem, if any
	Time    time.Time `json:"time"`
}

// Sender delivers messages.
type Sender struct {
	HTTP *http.Client
	Mail Mailer
}

// Send delivers msg to one destination.
func (s *Sender) Send(ctx context.Context, kind, target string, msg Message) error {
	switch kind {
	case KindEmail:
		return s.Mail.Send(ctx, target, msg.Title, msg.Text)
	case KindSlack:
		// Slack shows the "text" field; *bold* is Slack's markup.
		return s.postJSON(ctx, target, map[string]string{"text": "*" + msg.Title + "*\n" + msg.Text})
	case KindDiscord:
		// Discord shows the "content" field; **bold** is Discord's markup.
		return s.postJSON(ctx, target, map[string]string{"content": "**" + msg.Title + "**\n" + msg.Text})
	case KindWebhook:
		return s.postJSON(ctx, target, msg)
	default:
		return fmt.Errorf("unknown alert kind %q", kind)
	}
}

// postJSON POSTs body as JSON to url and fails on any non-2xx response.
func (s *Sender) postJSON(ctx context.Context, url string, body any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("POST %s: %s", url, resp.Status)
	}
	return nil
}
