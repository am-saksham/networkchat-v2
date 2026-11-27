-- Store-and-forward delivery tracking for DMs and private rooms.
-- Messages are kept in PostgreSQL only until all recipients ACK delivery (or up to 30d TTL).
CREATE TABLE IF NOT EXISTS message_pending_deliveries (
    message_id TEXT NOT NULL,
    room_id    TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    acked_at   TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (message_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_pending_deliveries_room_user
    ON message_pending_deliveries (room_id, user_id)
    WHERE acked_at IS NULL;
