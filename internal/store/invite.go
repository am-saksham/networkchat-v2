package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Invite struct {
	ID          string
	RoomID      string
	RoomName    string
	InviterID   string
	InviterName string
	InviteeID   string
	Status      string
	CreatedAt   time.Time
}

type InviteStore struct {
	pool *pgxpool.Pool
}

func (s *InviteStore) Create(ctx context.Context, roomID, inviterID, inviteeID string) (*Invite, error) {
	inv := &Invite{
		ID:        NewULID(),
		RoomID:    roomID,
		InviterID: inviterID,
		InviteeID: inviteeID,
		Status:    "pending",
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO room_invites (id, room_id, inviter_id, invitee_id, status)
		VALUES ($1, $2, $3, $4, 'pending')
		ON CONFLICT (room_id, invitee_id) DO UPDATE
			SET inviter_id = EXCLUDED.inviter_id, status = 'pending', created_at = now()
		RETURNING id, created_at
	`, inv.ID, inv.RoomID, inv.InviterID, inv.InviteeID).Scan(&inv.ID, &inv.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create invite: %w", err)
	}
	return inv, nil
}

func (s *InviteStore) ListPending(ctx context.Context, inviteeID string) ([]Invite, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ri.id, ri.room_id, r.name, ri.inviter_id, u.username, ri.invitee_id, ri.status, ri.created_at
		FROM room_invites ri
		JOIN rooms r ON r.id = ri.room_id
		JOIN users u ON u.id = ri.inviter_id
		WHERE ri.invitee_id = $1 AND ri.status = 'pending'
		ORDER BY ri.created_at DESC
	`, inviteeID)
	if err != nil {
		return nil, fmt.Errorf("list pending invites: %w", err)
	}
	defer rows.Close()

	var invites []Invite
	for rows.Next() {
		var i Invite
		if err := rows.Scan(&i.ID, &i.RoomID, &i.RoomName, &i.InviterID, &i.InviterName, &i.InviteeID, &i.Status, &i.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan invite: %w", err)
		}
		invites = append(invites, i)
	}
	return invites, rows.Err()
}

// Accept marks an invite as accepted and adds the invitee to room_members atomically.
func (s *InviteStore) Accept(ctx context.Context, inviteID, inviteeID string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin accept invite: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var roomID string
	err = tx.QueryRow(ctx, `
		UPDATE room_invites
		SET status = 'accepted'
		WHERE id = $1 AND invitee_id = $2 AND status = 'pending'
		RETURNING room_id
	`, inviteID, inviteeID).Scan(&roomID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("update invite: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO room_members (room_id, user_id, role)
		VALUES ($1, $2, 'member')
		ON CONFLICT (room_id, user_id) DO NOTHING
	`, roomID, inviteeID); err != nil {
		return "", fmt.Errorf("add invited member: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit accept invite: %w", err)
	}
	return roomID, nil
}

func (s *InviteStore) Decline(ctx context.Context, inviteID, inviteeID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE room_invites
		SET status = 'declined'
		WHERE id = $1 AND invitee_id = $2 AND status = 'pending'
	`, inviteID, inviteeID)
	if err != nil {
		return fmt.Errorf("decline invite: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
