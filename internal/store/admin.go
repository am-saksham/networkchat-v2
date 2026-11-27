package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AdminStats struct {
	TotalUsers    int64 `json:"total_users"`
	ActiveRooms   int64 `json:"active_rooms"`
	ArchivedRooms int64 `json:"archived_rooms"`
	TotalDMs      int64 `json:"total_dms"`
	TotalMessages int64 `json:"total_messages"`
	TotalContacts int64 `json:"total_contacts"`
}

type AdminRoomRow struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	CreatorName    string     `json:"creator_name"`
	IsPrivate      bool       `json:"is_private"`
	IsDM           bool       `json:"is_dm"`
	MemberCount    int64      `json:"member_count"`
	MessageCount   int64      `json:"message_count"`
	LastActivityAt time.Time  `json:"last_activity_at"`
	ArchivedAt     *time.Time `json:"archived_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type AdminMessageRow struct {
	ID         string    `json:"id"`
	RoomID     string    `json:"room_id"`
	RoomName   string    `json:"room_name"`
	SenderID   string    `json:"sender_id"`
	SenderName string    `json:"sender_name"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

type AdminStore struct {
	pool *pgxpool.Pool
}

func (s *AdminStore) GetStats(ctx context.Context) (*AdminStats, error) {
	st := &AdminStats{}
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM rooms WHERE is_dm = false AND archived_at IS NULL),
			(SELECT COUNT(*) FROM rooms WHERE is_dm = false AND archived_at IS NOT NULL),
			(SELECT COUNT(*) FROM rooms WHERE is_dm = true),
			(SELECT COUNT(*) FROM messages),
			(SELECT COUNT(*) FROM contacts WHERE status = 'accepted')
	`).Scan(
		&st.TotalUsers,
		&st.ActiveRooms,
		&st.ArchivedRooms,
		&st.TotalDMs,
		&st.TotalMessages,
		&st.TotalContacts,
	)
	if err != nil {
		return nil, fmt.Errorf("admin stats: %w", err)
	}
	return st, nil
}

func (s *AdminStore) ListRooms(ctx context.Context, limit int) ([]AdminRoomRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.name, COALESCE(u.username, 'system'),
		       (r.password_hash IS NOT NULL AND r.password_hash <> ''),
		       r.is_dm,
		       (SELECT COUNT(*) FROM room_members rm WHERE rm.room_id = r.id),
		       (SELECT COUNT(*) FROM messages m WHERE m.room_id = r.id),
		       r.last_activity_at, r.archived_at, r.created_at
		FROM rooms r
		LEFT JOIN users u ON u.id = r.admin_id
		ORDER BY (r.id = 'global') DESC, r.last_activity_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("admin list rooms: %w", err)
	}
	defer rows.Close()

	var out []AdminRoomRow
	for rows.Next() {
		var r AdminRoomRow
		if err := rows.Scan(
			&r.ID, &r.Name, &r.CreatorName, &r.IsPrivate, &r.IsDM,
			&r.MemberCount, &r.MessageCount, &r.LastActivityAt, &r.ArchivedAt, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin room: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *AdminStore) ListRecentMessages(ctx context.Context, limit int) ([]AdminMessageRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.room_id, COALESCE(r.name, m.room_id), m.sender_id, COALESCE(u.username, m.sender_id), m.content, m.created_at
		FROM messages m
		LEFT JOIN rooms r ON r.id = m.room_id
		LEFT JOIN users u ON u.id = m.sender_id
		ORDER BY m.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("admin list messages: %w", err)
	}
	defer rows.Close()

	var out []AdminMessageRow
	for rows.Next() {
		var m AdminMessageRow
		if err := rows.Scan(&m.ID, &m.RoomID, &m.RoomName, &m.SenderID, &m.SenderName, &m.Content, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan admin message: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *AdminStore) DeleteMessage(ctx context.Context, messageID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM messages WHERE id = $1`, messageID)
	if err != nil {
		return fmt.Errorf("delete message: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
