ALTER TABLE rooms
    ADD COLUMN IF NOT EXISTS is_dm  BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS dm_key TEXT UNIQUE;

CREATE INDEX IF NOT EXISTS idx_rooms_dm_key ON rooms (dm_key) WHERE is_dm = true;

CREATE TABLE IF NOT EXISTS contacts (
    id           TEXT PRIMARY KEY,
    requester_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    addressee_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (requester_id, addressee_id)
);

CREATE INDEX IF NOT EXISTS idx_contacts_addressee ON contacts (addressee_id, status);
CREATE INDEX IF NOT EXISTS idx_contacts_requester ON contacts (requester_id, status);
