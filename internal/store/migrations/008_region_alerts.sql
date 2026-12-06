-- 1 while an "offline" alert for the region is outstanding.
ALTER TABLE regions ADD COLUMN offline_alerted INTEGER NOT NULL DEFAULT 0;
