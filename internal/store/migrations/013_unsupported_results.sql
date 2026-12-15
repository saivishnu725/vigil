-- A result the probe could not produce because it cannot run that kind of
-- check (e.g. it may not send pings). It is kept so the portal can show
-- it, but it does not vote.
ALTER TABLE results ADD COLUMN unsupported INTEGER NOT NULL DEFAULT 0;
