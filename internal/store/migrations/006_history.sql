-- Hourly summaries. Raw results are deleted after a while, but these small
-- tables are kept, so long-term uptime and response times stay available.

-- How many rounds of each state a monitor had in each hour.
CREATE TABLE uptime_hourly (
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    hour       INTEGER NOT NULL, -- start of the hour, Unix seconds
    rounds     INTEGER NOT NULL DEFAULT 0,
    up         INTEGER NOT NULL DEFAULT 0,
    degraded   INTEGER NOT NULL DEFAULT 0,
    down       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (monitor_id, hour)
);

-- Response times of healthy checks, per region and hour.
CREATE TABLE latency_hourly (
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    region_id  INTEGER NOT NULL REFERENCES regions (id) ON DELETE CASCADE,
    hour       INTEGER NOT NULL,
    samples    INTEGER NOT NULL DEFAULT 0,
    total_ms   INTEGER NOT NULL DEFAULT 0,
    max_ms     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (monitor_id, region_id, hour)
);
