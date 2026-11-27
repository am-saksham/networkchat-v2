DROP INDEX IF EXISTS idx_rooms_active_tables;
ALTER TABLE rooms
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS icebreaker,
    DROP COLUMN IF EXISTS table_tags,
    DROP COLUMN IF EXISTS is_table;
