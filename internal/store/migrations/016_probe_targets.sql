ALTER TABLE monitors RENAME COLUMN local_target TO alternate_target;

-- Remove the old, separate Local check feature on databases that used it.
DROP TABLE IF EXISTS local_checks;

CREATE TABLE monitor_alternate_regions (
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    region_id  INTEGER NOT NULL REFERENCES regions (id) ON DELETE CASCADE,
    PRIMARY KEY (monitor_id, region_id)
);
