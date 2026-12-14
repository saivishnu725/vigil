-- Keep response times in microseconds instead of milliseconds, so checks
-- that take less than a millisecond (a site on the same machine) are not
-- stored as 0.
ALTER TABLE results RENAME COLUMN latency_ms TO latency_us;
UPDATE results SET latency_us = latency_us * 1000;

ALTER TABLE latency_hourly RENAME COLUMN total_ms TO total_us;
ALTER TABLE latency_hourly RENAME COLUMN max_ms TO max_us;
UPDATE latency_hourly SET total_us = total_us * 1000, max_us = max_us * 1000;
