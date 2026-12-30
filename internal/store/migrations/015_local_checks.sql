-- Keep the latest manual check for each monitor, separate from voting results.
CREATE TABLE local_checks (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id   INTEGER NOT NULL UNIQUE REFERENCES monitors (id) ON DELETE CASCADE,
    region_id    INTEGER NOT NULL REFERENCES regions (id) ON DELETE CASCADE,
    requested_at INTEGER NOT NULL,
    finished_at  INTEGER NOT NULL DEFAULT 0,
    healthy      INTEGER NOT NULL DEFAULT 0,
    unsupported  INTEGER NOT NULL DEFAULT 0,
    latency_us   INTEGER NOT NULL DEFAULT 0,
    status_code  INTEGER NOT NULL DEFAULT 0,
    reason       TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX local_checks_region ON local_checks (region_id, finished_at, id);
