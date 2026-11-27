DROP INDEX IF EXISTS idx_rooms_name_trgm;
DROP INDEX IF EXISTS idx_rooms_active_activity;

ALTER TABLE rooms
    DROP COLUMN IF EXISTS archived_at,
    DROP COLUMN IF EXISTS last_activity_at;
