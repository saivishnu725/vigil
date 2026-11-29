-- A period when a monitor was not up. ended_at is 0 while it is still open.
CREATE TABLE incidents (
    id         INTEGER PRIMARY KEY,
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    state      TEXT    NOT NULL, -- the worst state seen: degraded or down
    regions    TEXT    NOT NULL, -- every region that saw the problem
    started_at INTEGER NOT NULL,
    ended_at   INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX incidents_monitor ON incidents (monitor_id, started_at);
