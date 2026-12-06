-- When the TLS certificate of an HTTPS monitor expires, as last reported
-- by a probe, and the smallest "days left" warning already sent (0: none).
ALTER TABLE monitors ADD COLUMN cert_expires_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE monitors ADD COLUMN cert_warned_days INTEGER NOT NULL DEFAULT 0;
