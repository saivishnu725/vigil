package server

import (
	"context"
	"fmt"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/store"
)

// certWarnDays are the "days left" at which a certificate warning is sent.
// Each is sent once; a renewed certificate starts the list over.
var certWarnDays = []int{14, 7, 3, 1}

// certCheckEvery is how often certificate expiry dates are looked at.
const certCheckEvery = time.Hour

// certWarningDue returns the warning to send for a certificate with
// daysLeft days to go when warned was the last one sent, or 0 for none.
func certWarningDue(daysLeft, warned int) int {
	due := 0
	for _, d := range certWarnDays {
		if daysLeft <= d {
			due = d // the list is in falling order, so this ends at the smallest
		}
	}
	if due == 0 || (warned != 0 && warned <= due) {
		return 0 // not close enough yet, or already warned
	}
	return due
}

// checkCertificates sends a warning for every certificate that is close to
// expiring.
func (s *Server) checkCertificates(ctx context.Context, now time.Time) error {
	monitors, err := s.store.UnpausedMonitors(ctx)
	if err != nil {
		return err
	}
	for _, m := range monitors {
		if m.CertExpires.IsZero() {
			continue
		}
		daysLeft := int(m.CertExpires.Sub(now).Hours() / 24)

		// A renewed certificate starts the warnings over.
		if daysLeft > certWarnDays[0] && m.CertWarnedDays != 0 {
			if err := s.store.SetCertWarned(ctx, m.ID, 0); err != nil {
				return err
			}
			continue
		}

		due := certWarningDue(daysLeft, m.CertWarnedDays)
		if due == 0 {
			continue
		}
		s.notifyMonitor(ctx, m, certMessage(m, daysLeft, now))
		if err := s.store.SetCertWarned(ctx, m.ID, due); err != nil {
			return err
		}
	}
	return nil
}

// certMessage builds the warning for a certificate with daysLeft days to go.
func certMessage(m store.Monitor, daysLeft int, now time.Time) alert.Message {
	when := m.CertExpires.UTC().Format(time.RFC1123)
	text := fmt.Sprintf("The TLS certificate of %s (%s) expires in %d days, on %s.\nRenew it before then.",
		m.Name, m.Target, daysLeft, when)
	if daysLeft < 0 {
		text = fmt.Sprintf("The TLS certificate of %s (%s) expired on %s.", m.Name, m.Target, when)
	}
	return alert.Message{
		Title:   "Certificate expiring: " + m.Name,
		Text:    text,
		Monitor: m.Name,
		Time:    now,
	}
}
