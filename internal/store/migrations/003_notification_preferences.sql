BEGIN;
ALTER TABLE settings ADD COLUMN email_enabled boolean NOT NULL DEFAULT false;
ALTER TABLE notifications ADD COLUMN dedup_key text;
CREATE INDEX notifications_dedup_idx ON notifications(user_id,dedup_key,created_at DESC);
COMMIT;
