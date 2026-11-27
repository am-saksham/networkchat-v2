package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type Room struct {
	ID             string
	Name           string
	AdminID        *string
	PasswordHash   *string
	MaxMembers     int
	IsMember       bool
	IsDM           bool
	IsTable        bool
	TableTags      []string
	Icebreaker     string
	ExpiresAt      *time.Time
	LastActivityAt time.Time
	ArchivedAt     *time.Time
	CreatedAt      time.Time
}

type DMThread struct {
	RoomID          string    `json:"room_id"`
	PeerID          string    `json:"peer_id"`
	PeerUsername    string    `json:"peer_username"`
	PeerDisplayName string    `json:"peer_display_name"`
	PeerAvatarURL   string    `json:"peer_avatar_url"`
	LastActivityAt  time.Time `json:"last_activity_at"`
}

func (r *Room) IsPrivate() bool {
	return r.PasswordHash != nil && *r.PasswordHash != ""
}

func (r *Room) CheckPassword(password string) bool {
	if !r.IsPrivate() {
		return true
	}
	return bcrypt.CompareHashAndPassword([]byte(*r.PasswordHash), []byte(password)) == nil
}

type RoomMember struct {
	RoomID   string
	UserID   string
	Username string
	Role     string
	JoinedAt time.Time
}

type RoomStore struct {
	pool *pgxpool.Pool
}

func (s *RoomStore) Create(ctx context.Context, name, adminID, password string, maxMembers int) (*Room, error) {
	if maxMembers <= 0 {
		maxMembers = 100
	}

	var pwHash *string
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash room password: %w", err)
		}
		h := string(hash)
		pwHash = &h
	}

	room := &Room{
		ID:           NewULID(),
		Name:         name,
		AdminID:      &adminID,
		PasswordHash: pwHash,
		MaxMembers:   maxMembers,
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create room: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = tx.QueryRow(ctx, `
		INSERT INTO rooms (id, name, admin_id, password_hash, max_members)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING last_activity_at, created_at
	`, room.ID, room.Name, room.AdminID, room.PasswordHash, room.MaxMembers).Scan(&room.LastActivityAt, &room.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert room: %w", err)
	}

	if adminID != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO room_members (room_id, user_id, role)
			VALUES ($1, $2, 'admin')
		`, room.ID, adminID); err != nil {
			return nil, fmt.Errorf("add admin member: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create room: %w", err)
	}
	return room, nil
}

func (s *RoomStore) GetByID(ctx context.Context, id string) (*Room, error) {
	room := &Room{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, admin_id, password_hash, max_members, is_dm, last_activity_at, archived_at, created_at
		FROM rooms WHERE id = $1
	`, id).Scan(&room.ID, &room.Name, &room.AdminID, &room.PasswordHash, &room.MaxMembers, &room.IsDM, &room.LastActivityAt, &room.ArchivedAt, &room.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get room: %w", err)
	}
	return room, nil
}

func (s *RoomStore) EnsureGlobalRoom(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO rooms (id, name, max_members)
		VALUES ('global', 'Global', 10000)
		ON CONFLICT (name) DO NOTHING
	`)
	if err != nil {
		return fmt.Errorf("ensure global room: %w", err)
	}
	return nil
}

func (s *RoomStore) IsMember(ctx context.Context, roomID, userID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM room_members WHERE room_id = $1 AND user_id = $2)
	`, roomID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check membership: %w", err)
	}
	return exists, nil
}

func (s *RoomStore) CountOwnedActive(ctx context.Context, adminID string) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM rooms
		WHERE admin_id = $1 AND archived_at IS NULL AND is_dm = false
	`, adminID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count owned active rooms: %w", err)
	}
	return count, nil
}

func (s *RoomStore) TouchActivity(ctx context.Context, roomID string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE rooms
		SET last_activity_at = GREATEST(last_activity_at, $2),
		    archived_at = NULL
		WHERE id = $1
	`, roomID, at)
	if err != nil {
		return fmt.Errorf("touch room activity: %w", err)
	}
	return nil
}

// ArchiveInactive hard-deletes empty rooms older than emptyTTL and soft-archives idle rooms older than idleTTL.
func (s *RoomStore) ArchiveInactive(ctx context.Context, idleTTL, emptyTTL time.Duration) (int64, int64, error) {
	emptyCutoff := time.Now().UTC().Add(-emptyTTL)
	delTag, err := s.pool.Exec(ctx, `
		DELETE FROM rooms r
		WHERE r.id <> 'global'
		  AND r.is_dm = false
		  AND r.created_at < $1
		  AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.room_id = r.id)
	`, emptyCutoff)
	if err != nil {
		return 0, 0, fmt.Errorf("delete empty rooms: %w", err)
	}

	idleCutoff := time.Now().UTC().Add(-idleTTL)
	archTag, err := s.pool.Exec(ctx, `
		UPDATE rooms
		SET archived_at = now()
		WHERE id <> 'global'
		  AND is_dm = false
		  AND archived_at IS NULL
		  AND last_activity_at < $1
	`, idleCutoff)
	if err != nil {
		return 0, delTag.RowsAffected(), fmt.Errorf("archive idle rooms: %w", err)
	}
	return archTag.RowsAffected(), delTag.RowsAffected(), nil
}

func (s *RoomStore) ListForUser(ctx context.Context, userID, query string, limit, offset int) ([]Room, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.name, r.admin_id, r.password_hash, r.max_members,
		       EXISTS(SELECT 1 FROM room_members rm WHERE rm.room_id = r.id AND rm.user_id = $1) AS is_member,
		       r.last_activity_at, r.archived_at, r.created_at
		FROM rooms r
		WHERE r.archived_at IS NULL
		  AND r.is_dm = false
		  AND ($2 = '' OR r.name ILIKE '%' || $2 || '%')
		ORDER BY (r.id = 'global') DESC, r.last_activity_at DESC
		LIMIT $3 OFFSET $4
	`, userID, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	defer rows.Close()

	var rooms []Room
	for rows.Next() {
		var r Room
		if err := rows.Scan(&r.ID, &r.Name, &r.AdminID, &r.PasswordHash, &r.MaxMembers, &r.IsMember, &r.LastActivityAt, &r.ArchivedAt, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan room: %w", err)
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

func (s *RoomStore) GetOrCreateDM(ctx context.Context, userA, userB string) (*DMThread, error) {
	if userA == userB {
		return nil, fmt.Errorf("cannot create DM with yourself")
	}
	u1, u2 := userA, userB
	if u1 > u2 {
		u1, u2 = u2, u1
	}
	dmKey := u1 + ":" + u2

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin get/create dm: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var roomID string
	var lastAct time.Time
	err = tx.QueryRow(ctx, `
		SELECT id, last_activity_at FROM rooms WHERE dm_key = $1
	`, dmKey).Scan(&roomID, &lastAct)

	if errors.Is(err, pgx.ErrNoRows) {
		roomID = NewULID()
		err = tx.QueryRow(ctx, `
			INSERT INTO rooms (id, name, max_members, is_dm, dm_key)
			VALUES ($1, $2, 2, true, $3)
			RETURNING last_activity_at
		`, roomID, "dm:"+dmKey, dmKey).Scan(&lastAct)
		if err != nil {
			return nil, fmt.Errorf("insert dm room: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO room_members (room_id, user_id, role)
			VALUES ($1, $2, 'member'), ($1, $3, 'member')
			ON CONFLICT (room_id, user_id) DO NOTHING
		`, roomID, userA, userB); err != nil {
			return nil, fmt.Errorf("insert dm members: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("query dm room: %w", err)
	}

	thread := &DMThread{RoomID: roomID, PeerID: userB, LastActivityAt: lastAct}
	err = tx.QueryRow(ctx, `
		SELECT username, display_name, avatar_url FROM users WHERE id = $1
	`, userB).Scan(&thread.PeerUsername, &thread.PeerDisplayName, &thread.PeerAvatarURL)
	if err != nil {
		return nil, fmt.Errorf("fetch dm peer: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit dm: %w", err)
	}
	return thread, nil
}

func (s *RoomStore) ListDMsForUser(ctx context.Context, userID string) ([]DMThread, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, u.id, u.username, u.display_name, u.avatar_url, r.last_activity_at
		FROM rooms r
		JOIN room_members self ON self.room_id = r.id AND self.user_id = $1
		JOIN room_members peer ON peer.room_id = r.id AND peer.user_id <> $1
		JOIN users u ON u.id = peer.user_id
		WHERE r.is_dm = true
		ORDER BY r.last_activity_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list dms: %w", err)
	}
	defer rows.Close()

	var dms []DMThread
	for rows.Next() {
		var d DMThread
		if err := rows.Scan(&d.RoomID, &d.PeerID, &d.PeerUsername, &d.PeerDisplayName, &d.PeerAvatarURL, &d.LastActivityAt); err != nil {
			return nil, fmt.Errorf("scan dm: %w", err)
		}
		dms = append(dms, d)
	}
	return dms, rows.Err()
}

func (s *RoomStore) List(ctx context.Context, limit, offset int) ([]Room, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, name, admin_id, password_hash, max_members, created_at
		FROM rooms
		ORDER BY created_at ASC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	defer rows.Close()

	var rooms []Room
	for rows.Next() {
		var r Room
		if err := rows.Scan(&r.ID, &r.Name, &r.AdminID, &r.PasswordHash, &r.MaxMembers, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan room: %w", err)
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

func (s *RoomStore) AddMember(ctx context.Context, roomID, userID, role string) error {
	if role == "" {
		role = "member"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO room_members (room_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (room_id, user_id) DO NOTHING
	`, roomID, userID, role)
	if err != nil {
		return fmt.Errorf("add room member: %w", err)
	}
	return nil
}

func (s *RoomStore) RemoveMember(ctx context.Context, roomID, userID string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM room_members WHERE room_id = $1 AND user_id = $2
	`, roomID, userID)
	if err != nil {
		return fmt.Errorf("remove room member: %w", err)
	}
	return nil
}

func (s *RoomStore) ListMembers(ctx context.Context, roomID string) ([]RoomMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT rm.room_id, rm.user_id, u.username, rm.role, rm.joined_at
		FROM room_members rm
		JOIN users u ON u.id = rm.user_id
		WHERE rm.room_id = $1
		ORDER BY rm.joined_at ASC
	`, roomID)
	if err != nil {
		return nil, fmt.Errorf("list room members: %w", err)
	}
	defer rows.Close()

	var members []RoomMember
	for rows.Next() {
		var m RoomMember
		if err := rows.Scan(&m.RoomID, &m.UserID, &m.Username, &m.Role, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan room member: %w", err)
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (s *RoomStore) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM rooms WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete room: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// EnsureLounges creates the curated primary vibe lounge rooms if they do not exist.
func (s *RoomStore) EnsureLounges(ctx context.Context, topics []string, capacity int) error {
	for _, slug := range topics {
		id := "lounge:" + slug
		name := "#" + slug
		_, err := s.pool.Exec(ctx, `
			INSERT INTO rooms (id, name, max_members)
			VALUES ($1, $2, $3)
			ON CONFLICT (id) DO NOTHING
		`, id, name, capacity)
		if err != nil {
			return fmt.Errorf("ensure lounge %s: %w", slug, err)
		}
	}
	return nil
}

// MatchOrCreateTable finds an active 4-8 person table overlapping the requested tags
// with open capacity (< maxMembers), or creates a new 2-hour temporary table.
func (s *RoomStore) MatchOrCreateTable(ctx context.Context, userID string, tags []string, name, icebreaker string, maxMembers int, ttl time.Duration) (*Room, error) {
	if maxMembers <= 0 {
		maxMembers = 8
	}

	// 1. Prefer an existing active table with matching tags and open seats.
	var existingID string
	err := s.pool.QueryRow(ctx, `
		SELECT r.id
		FROM rooms r
		WHERE r.is_table = true
		  AND r.archived_at IS NULL
		  AND r.expires_at > now()
		  AND r.table_tags && $1
		  AND (SELECT COUNT(*) FROM room_members rm WHERE rm.room_id = r.id) < r.max_members
		ORDER BY
		  EXISTS (SELECT 1 FROM room_members rm WHERE rm.room_id = r.id AND rm.user_id = $2) DESC,
		  (SELECT COUNT(*) FROM room_members rm WHERE rm.room_id = r.id) DESC,
		  r.created_at DESC
		LIMIT 1
	`, tags, userID).Scan(&existingID)
	if err == nil && existingID != "" {
		if err := s.AddMember(ctx, existingID, userID, "member"); err != nil {
			return nil, err
		}
		return s.GetTableByID(ctx, existingID, userID)
	}

	// 2. Otherwise create a new 2-hour temporary table.
	id := NewULID()
	expiresAt := time.Now().UTC().Add(ttl)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create table: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO rooms (id, name, admin_id, max_members, is_table, table_tags, icebreaker, expires_at)
		VALUES ($1, $2, $3, $4, true, $5, $6, $7)
	`, id, name, userID, maxMembers, tags, icebreaker, expiresAt)
	if err != nil {
		return nil, fmt.Errorf("insert table: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO room_members (room_id, user_id, role)
		VALUES ($1, $2, 'admin')
		ON CONFLICT (room_id, user_id) DO NOTHING
	`, id, userID); err != nil {
		return nil, fmt.Errorf("insert table creator: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create table: %w", err)
	}
	return s.GetTableByID(ctx, id, userID)
}

func (s *RoomStore) GetTableByID(ctx context.Context, roomID, userID string) (*Room, error) {
	r := &Room{}
	err := s.pool.QueryRow(ctx, `
		SELECT r.id, r.name, r.admin_id, r.password_hash, r.max_members, r.is_dm,
		       r.is_table, COALESCE(r.table_tags, '{}'), COALESCE(r.icebreaker, ''), r.expires_at,
		       r.last_activity_at, r.archived_at, r.created_at,
		       EXISTS(SELECT 1 FROM room_members rm WHERE rm.room_id = r.id AND rm.user_id = $2)
		FROM rooms r
		WHERE r.id = $1
	`, roomID, userID).Scan(
		&r.ID, &r.Name, &r.AdminID, &r.PasswordHash, &r.MaxMembers, &r.IsDM,
		&r.IsTable, &r.TableTags, &r.Icebreaker, &r.ExpiresAt,
		&r.LastActivityAt, &r.ArchivedAt, &r.CreatedAt, &r.IsMember,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get table: %w", err)
	}
	return r, nil
}

// ListUserTables returns active non-expired tables that userID has joined.
func (s *RoomStore) ListUserTables(ctx context.Context, userID string) ([]Room, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.name, r.admin_id, r.password_hash, r.max_members, r.is_dm,
		       r.is_table, COALESCE(r.table_tags, '{}'), COALESCE(r.icebreaker, ''), r.expires_at,
		       r.last_activity_at, r.archived_at, r.created_at
		FROM rooms r
		JOIN room_members rm ON rm.room_id = r.id
		WHERE rm.user_id = $1
		  AND r.is_table = true
		  AND r.archived_at IS NULL
		  AND r.expires_at > now()
		ORDER BY r.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user tables: %w", err)
	}
	defer rows.Close()

	var out []Room
	for rows.Next() {
		var r Room
		r.IsMember = true
		if err := rows.Scan(
			&r.ID, &r.Name, &r.AdminID, &r.PasswordHash, &r.MaxMembers, &r.IsDM,
			&r.IsTable, &r.TableTags, &r.Icebreaker, &r.ExpiresAt,
			&r.LastActivityAt, &r.ArchivedAt, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan table: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveTable converts an ephemeral table into a permanent private room for its current members.
func (s *RoomStore) SaveTable(ctx context.Context, roomID, userID string) (*Room, error) {
	isMember, err := s.IsMember(ctx, roomID, userID)
	if err != nil || !isMember {
		return nil, ErrNotFound
	}

	// Lock with a non-empty password hash marker so it behaves as a private member-only room.
	hash, err := bcrypt.GenerateFromPassword([]byte(NewULID()), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	pw := string(hash)

	tag, err := s.pool.Exec(ctx, `
		UPDATE rooms
		SET is_table = false,
		    expires_at = NULL,
		    password_hash = COALESCE(NULLIF(password_hash, ''), $2),
		    name = REPLACE(name, 'Table · ', 'Saved · ')
		WHERE id = $1 AND is_table = true
	`, roomID, pw)
	if err != nil {
		return nil, fmt.Errorf("save table: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetTableByID(ctx, roomID, userID)
}

// PurgeExpiredTables deletes temporary tables past their 2-hour expiration.
func (s *RoomStore) PurgeExpiredTables(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM rooms
		WHERE is_table = true AND expires_at IS NOT NULL AND expires_at < now()
	`)
	if err != nil {
		return 0, fmt.Errorf("purge expired tables: %w", err)
	}
	return tag.RowsAffected(), nil
}
// capacity active users, creating a new overflow shard in PostgreSQL if needed.
func (s *RoomStore) GetOrCreateAvailableLoungeShard(ctx context.Context, slug string, activeCounts map[string]int, capacity int) (*Room, error) {
	primaryID := "lounge:" + slug
	if activeCounts[primaryID] < capacity {
		r, err := s.GetByID(ctx, primaryID)
		if err == nil {
			r.IsMember = true
			return r, nil
		}
	}

	for shard := 2; shard <= 1000; shard++ {
		shardID := fmt.Sprintf("lounge:%s:%d", slug, shard)
		if activeCounts[shardID] >= capacity {
			continue
		}
		r, err := s.GetByID(ctx, shardID)
		if err == nil {
			r.IsMember = true
			return r, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		name := fmt.Sprintf("#%s-%d", slug, shard)
		_, err = s.pool.Exec(ctx, `
			INSERT INTO rooms (id, name, max_members)
			VALUES ($1, $2, $3)
			ON CONFLICT (id) DO NOTHING
		`, shardID, name, capacity)
		if err != nil {
			return nil, fmt.Errorf("create lounge shard %s: %w", shardID, err)
		}
		r, err = s.GetByID(ctx, shardID)
		if err != nil {
			return nil, err
		}
		r.IsMember = true
		return r, nil
	}
	return nil, fmt.Errorf("all shards full for %s", slug)
}

// GetOrCreateAvailableLoungeShard finds the lowest shard for a topic with fewer than
