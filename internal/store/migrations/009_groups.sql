-- A free-text label such as "Production" or "Staging". Monitors with the
-- same label are shown together.
ALTER TABLE monitors ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
