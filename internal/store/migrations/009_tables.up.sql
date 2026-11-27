ALTER TABLE rooms
    ADD COLUMN IF NOT EXISTS is_table   BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS table_tags TEXT[]  NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS icebreaker TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_rooms_active_tables
    ON rooms (is_table, expires_at)
    WHERE is_table = true AND archived_at IS NULL;
