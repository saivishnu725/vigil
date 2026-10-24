-- Planned work: no alerts are sent while a window is open.
CREATE TABLE maintenance (
    id         INTEGER PRIMARY KEY,
    org_id     INTEGER NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    monitor_id INTEGER REFERENCES monitors (id) ON DELETE CASCADE, -- NULL: every monitor
    starts_at  INTEGER NOT NULL,
    ends_at    INTEGER NOT NULL,
    note       TEXT    NOT NULL DEFAULT ''
);
