-- Where alerts go: an email address, a chat webhook or a custom URL.
CREATE TABLE channels (
    id         INTEGER PRIMARY KEY,
    org_id     INTEGER NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    kind       TEXT    NOT NULL, -- email, slack, discord or webhook
    target     TEXT    NOT NULL,
    created_at INTEGER NOT NULL
);

-- Which channels each monitor alerts.
CREATE TABLE monitor_channels (
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    channel_id INTEGER NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    PRIMARY KEY (monitor_id, channel_id)
);
