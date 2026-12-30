ALTER TABLE runtime_account ADD COLUMN quota_held_at_ms INTEGER NOT NULL DEFAULT 0;

UPDATE runtime_account
SET quota_held_at_ms = CAST(strftime('%s','now') AS INTEGER)*1000
WHERE blocked='usage_limited';
