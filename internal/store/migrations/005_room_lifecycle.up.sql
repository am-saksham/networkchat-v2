CREATE EXTENSION IF NOT EXISTS pg_trgm;

ALTER TABLE rooms
    ADD COLUMN IF NOT EXISTS last_activity_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_rooms_active_activity
    ON rooms (last_activity_at DESC)
    WHERE archived_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_rooms_name_trgm
    ON rooms USING GIN (name gin_trgm_ops)
    WHERE archived_at IS NULL;
