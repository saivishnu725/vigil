package alert

import (
	"context"
	"log/slog"
)

// Mailer sends plain-text email.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogMailer writes emails to the log instead of sending them. It is used
// when no mail server is configured, which is handy while developing.
type LogMailer struct {
	Log *slog.Logger
}

// Send logs the email.
func (m LogMailer) Send(ctx context.Context, to, subject, body string) error {
	m.Log.Info("email (no SMTP server configured)", "to", to, "subject", subject, "body", body)
	return nil
}
