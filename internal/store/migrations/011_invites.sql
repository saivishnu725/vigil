-- Invitations to join an org. The emailed link holds the token; only its
-- hash is stored.
CREATE TABLE invites (
    token_hash TEXT    PRIMARY KEY,
    org_id     INTEGER NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    email      TEXT    NOT NULL,
    role       TEXT    NOT NULL, -- editor or viewer
    expires_at INTEGER NOT NULL
);
