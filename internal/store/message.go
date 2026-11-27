package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Message struct {
	ID         string
	RoomID     string
	SenderID   string
	SenderName string
	Content    string
	Type       int16
	CreatedAt  time.Time
}

type MessageStore struct {
	pool *pgxpool.Pool
}

// Insert persists a message and, for DMs / private rooms, queues pending delivery records
// for all other room members. If all recipients already ACKed (e.g. fast WebSocket race),
// the message is immediately cleaned up.
func (s *MessageStore) Insert(ctx context.Context, msg *Message) error {
	if msg.ID == "" {
		msg.ID = NewULID()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin insert message: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO messages (id, room_id, sender_id, content, type, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, msg.ID, msg.RoomID, msg.SenderID, msg.Content, msg.Type, msg.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}

	// Queue pending deliveries for DMs and private rooms (public/global rooms use TTL ring-buffer).
	_, err = tx.Exec(ctx, `
		INSERT INTO message_pending_deliveries (message_id, room_id, user_id, created_at)
		SELECT $1, rm.room_id, rm.user_id, $4
		FROM room_members rm
		JOIN rooms r ON r.id = rm.room_id
		WHERE rm.room_id = $2
		  AND rm.user_id <> $3
		  AND (r.is_dm = true OR (r.password_hash IS NOT NULL AND r.password_hash <> ''))
		ON CONFLICT (message_id, user_id) DO NOTHING
	`, msg.ID, msg.RoomID, msg.SenderID, msg.CreatedAt)
	if err != nil {
		return fmt.Errorf("queue pending deliveries: %w", err)
	}

	// If every recipient already ACKed via live WebSocket before NATS persisted, prune immediately.
	var shouldDelete bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM message_pending_deliveries WHERE message_id = $1
		) AND NOT EXISTS (
			SELECT 1 FROM message_pending_deliveries WHERE message_id = $1 AND acked_at IS NULL
		)
	`, msg.ID).Scan(&shouldDelete)
	if err != nil {
		return fmt.Errorf("check immediate ack completion: %w", err)
	}

	if shouldDelete {
		if _, err := tx.Exec(ctx, `DELETE FROM messages WHERE id = $1`, msg.ID); err != nil {
			return fmt.Errorf("delete immediately acked message: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM message_pending_deliveries WHERE message_id = $1`, msg.ID); err != nil {
			return fmt.Errorf("delete immediately acked deliveries: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit insert message: %w", err)
	}
	return nil
}

// GetHistory returns messages before the cursor, ordered newest-first.
// For store-and-forward rooms (DMs/private), it returns messages still pending for the user
// (or all buffered messages if no pending tracking exists yet).
func (s *MessageStore) GetHistory(ctx context.Context, roomID string, before time.Time, limit int) ([]Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before.IsZero() {
		before = time.Now().UTC().Add(time.Second)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.room_id, m.sender_id, COALESCE(u.username, ''), m.content, m.type, m.created_at
		FROM messages m
		LEFT JOIN users u ON u.id = m.sender_id
		WHERE m.room_id = $1 AND m.created_at < $2
		ORDER BY m.created_at DESC
		LIMIT $3
	`, roomID, before, limit)
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.RoomID, &m.SenderID, &m.SenderName, &m.Content, &m.Type, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

// AckDeliveries marks messages as delivered for a recipient and deletes messages from PostgreSQL
// once all recipients in that store-and-forward room have acknowledged them.
func (s *MessageStore) AckDeliveries(ctx context.Context, roomID, userID string, messageIDs []string) (int64, error) {
	if len(messageIDs) == 0 {
		return 0, nil
	}
	if len(messageIDs) > 200 {
		messageIDs = messageIDs[:200]
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin ack deliveries: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Only track ACKs for DMs or private rooms.
	var isStoreAndForward bool
	err = tx.QueryRow(ctx, `
		SELECT (is_dm = true OR (password_hash IS NOT NULL AND password_hash <> ''))
		FROM rooms WHERE id = $1
	`, roomID).Scan(&isStoreAndForward)
	if err != nil || !isStoreAndForward {
		return 0, nil
	}

	for _, msgID := range messageIDs {
		if msgID == "" {
			continue
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO message_pending_deliveries (message_id, room_id, user_id, acked_at)
			VALUES ($1, $2, $3, now())
			ON CONFLICT (message_id, user_id)
			DO UPDATE SET acked_at = COALESCE(message_pending_deliveries.acked_at, now())
		`, msgID, roomID, userID)
		if err != nil {
			return 0, fmt.Errorf("upsert ack %s: %w", msgID, err)
		}
	}

	// Delete messages whose pending deliveries are all ACKed (and at least one delivery existed).
	tag, err := tx.Exec(ctx, `
		WITH completed AS (
			SELECT d.message_id
			FROM message_pending_deliveries d
			WHERE d.message_id = ANY($1)
			  AND d.room_id = $2
			GROUP BY d.message_id
			HAVING COUNT(*) FILTER (WHERE d.acked_at IS NULL) = 0
		),
		del_msgs AS (
			DELETE FROM messages m
			USING completed c
			WHERE m.id = c.message_id AND m.room_id = $2
		)
		DELETE FROM message_pending_deliveries d
		USING completed c
		WHERE d.message_id = c.message_id
	`, messageIDs, roomID)
	if err != nil {
		return 0, fmt.Errorf("purge acked messages: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit ack deliveries: %w", err)
	}
	return tag.RowsAffected(), nil
}

// PurgeExpiredMessages removes undelivered DM/private messages older than privateTTL (e.g. 30d)
// and public/global room messages older than publicTTL (e.g. 24h) so server storage never piles up.
func (s *MessageStore) PurgeExpiredMessages(ctx context.Context, privateTTL, publicTTL time.Duration) (int64, error) {
	privCutoff := time.Now().UTC().Add(-privateTTL)
	pubCutoff := time.Now().UTC().Add(-publicTTL)

	tag, err := s.pool.Exec(ctx, `
		DELETE FROM messages m
		USING rooms r
		WHERE m.room_id = r.id
		  AND (
		    ((r.is_dm = true OR (r.password_hash IS NOT NULL AND r.password_hash <> '')) AND m.created_at < $1)
		    OR
		    ((r.is_dm = false AND (r.password_hash IS NULL OR r.password_hash = '')) AND m.created_at < $2)
		  )
	`, privCutoff, pubCutoff)
	if err != nil {
		return 0, fmt.Errorf("purge expired messages: %w", err)
	}

	_, _ = s.pool.Exec(ctx, `DELETE FROM message_pending_deliveries WHERE created_at < $1`, privCutoff)
	return tag.RowsAffected(), nil
}
