-- The public status page lives at /status/<status_slug>; NULL turns it off.
ALTER TABLE orgs ADD COLUMN status_slug TEXT;
CREATE UNIQUE INDEX orgs_status_slug ON orgs (status_slug);

-- Only monitors marked public appear on the status page.
ALTER TABLE monitors ADD COLUMN public INTEGER NOT NULL DEFAULT 0;
