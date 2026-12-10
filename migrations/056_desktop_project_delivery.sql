ALTER TABLE desktop_dispatches ADD COLUMN delivery_id VARCHAR(64) NOT NULL DEFAULT '', ADD COLUMN delivery_state VARCHAR(64) NOT NULL DEFAULT '', ADD COLUMN delivery_version BIGINT UNSIGNED NOT NULL DEFAULT 0;
UPDATE desktop_dispatches SET status='obsolete' WHERE engine<>'' AND status IN ('pending','claimed','running');
