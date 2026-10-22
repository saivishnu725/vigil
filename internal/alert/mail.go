package alert

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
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

// SMTPMailer sends email through an SMTP server. net/smtp upgrades the
// connection with STARTTLS when the server offers it.
type SMTPMailer struct {
	Host     string // e.g. "smtp.example.com"
	Port     string // e.g. "587"
	Username string // empty for no login
	Password string
	From     string // sender address
}

// Send sends one plain-text email.
func (m SMTPMailer) Send(ctx context.Context, to, subject, body string) error {
	var auth smtp.Auth
	if m.Username != "" {
		auth = smtp.PlainAuth("", m.Username, m.Password, m.Host)
	}
	addr := net.JoinHostPort(m.Host, m.Port)
	return smtp.SendMail(addr, auth, m.From, []string{to}, buildEmail(m.From, to, subject, body))
}

// buildEmail formats a plain-text email with its headers.
func buildEmail(from, to, subject, body string) []byte {
	// Line breaks in a header would let someone add headers of their own.
	noNewlines := strings.NewReplacer("\r", "", "\n", "")

	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", noNewlines.Replace(from))
	fmt.Fprintf(&b, "To: %s\r\n", noNewlines.Replace(to))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", noNewlines.Replace(subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	b.WriteString("\r\n")
	return []byte(b.String())
}
