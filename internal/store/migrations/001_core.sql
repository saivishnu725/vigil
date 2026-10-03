-- Times are stored as Unix seconds and durations in milliseconds or
-- seconds, as the column name says. Booleans are 0 or 1.

CREATE TABLE orgs (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE regions (
    id             INTEGER PRIMARY KEY,
    org_id         INTEGER NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    name           TEXT    NOT NULL,
    -- waiting: added in the portal, no probe yet
    -- pending: a probe enrolled, waiting for approval
    -- active:  approved; its results count
    -- retired: no longer used
    status         TEXT    NOT NULL,
    join_code_hash TEXT UNIQUE,      -- cleared once a probe enrolls
    key_hash       TEXT UNIQUE,      -- set once a probe enrolls
    last_seen_at   INTEGER NOT NULL DEFAULT 0,
    self_healthy   INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL
);

CREATE TABLE monitors (
    id              INTEGER PRIMARY KEY,
    org_id          INTEGER NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    name            TEXT    NOT NULL,
    kind            TEXT    NOT NULL,
    target          TEXT    NOT NULL,
    interval_sec    INTEGER NOT NULL,
    timeout_ms      INTEGER NOT NULL,
    expected_status INTEGER NOT NULL DEFAULT 0,
    keyword         TEXT    NOT NULL DEFAULT '',
    max_latency_ms  INTEGER NOT NULL DEFAULT 0,
    quorum          INTEGER NOT NULL DEFAULT 0, -- 0 means a majority
    confirmations   INTEGER NOT NULL DEFAULT 2,
    all_regions     INTEGER NOT NULL DEFAULT 1,
    paused          INTEGER NOT NULL DEFAULT 0,
    -- Voting state, updated by the server after every round.
    state           TEXT    NOT NULL DEFAULT 'unknown',
    state_since     INTEGER NOT NULL DEFAULT 0,
    pending_state   TEXT    NOT NULL DEFAULT '',
    pending_count   INTEGER NOT NULL DEFAULT 0,
    last_round      INTEGER NOT NULL DEFAULT 0,
    failing_regions TEXT    NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL
);

-- Which regions check a monitor when all_regions is 0.
CREATE TABLE monitor_regions (
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    region_id  INTEGER NOT NULL REFERENCES regions (id) ON DELETE CASCADE,
    PRIMARY KEY (monitor_id, region_id)
);

-- One row per check per region. A round is checked_at / interval_sec.
CREATE TABLE results (
    id          INTEGER PRIMARY KEY,
    monitor_id  INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    region_id   INTEGER NOT NULL REFERENCES regions (id) ON DELETE CASCADE,
    round       INTEGER NOT NULL,
    checked_at  INTEGER NOT NULL,
    healthy     INTEGER NOT NULL,
    latency_ms  INTEGER NOT NULL,
    status_code INTEGER NOT NULL,
    reason      TEXT    NOT NULL,
    attempts    INTEGER NOT NULL,
    UNIQUE (monitor_id, region_id, round)
);

CREATE INDEX results_checked_at ON results (checked_at);
