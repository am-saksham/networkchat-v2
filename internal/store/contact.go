package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Contact struct {
	ID            string    `json:"id"`
	RequesterID   string    `json:"requester_id"`
	RequesterName string    `json:"requester_name"`
	AddresseeID   string    `json:"addressee_id"`
	AddresseeName string    `json:"addressee_name"`
	PeerID        string    `json:"peer_id"`
	PeerUsername  string    `json:"peer_username"`
	PeerDisplay   string    `json:"peer_display_name"`
	PeerAvatarURL string    `json:"peer_avatar_url"`
	Status        string    `json:"status"`
	Direction     string    `json:"direction"` // "incoming" or "outgoing"
	CreatedAt     time.Time `json:"created_at"`
}

type ContactStore struct {
	pool *pgxpool.Pool
}

func (s *ContactStore) SendRequest(ctx context.Context, requesterID, addresseeID string) (*Contact, error) {
	if requesterID == addresseeID {
		return nil, fmt.Errorf("cannot add yourself as a contact")
	}

	// If the other user already sent a pending request, auto-accept it!
	var reverseID string
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM contacts
		WHERE requester_id = $1 AND addressee_id = $2 AND status = 'pending'
	`, addresseeID, requesterID).Scan(&reverseID)
	if err == nil {
		if _, err := s.Accept(ctx, reverseID, requesterID); err != nil {
			return nil, err
		}
		return &Contact{ID: reverseID, RequesterID: addresseeID, AddresseeID: requesterID, Status: "accepted"}, nil
	}

	c := &Contact{
		ID:          NewULID(),
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      "pending",
	}

	err = s.pool.QueryRow(ctx, `
		INSERT INTO contacts (id, requester_id, addressee_id, status)
		VALUES ($1, $2, $3, 'pending')
		ON CONFLICT (requester_id, addressee_id) DO UPDATE
			SET status = CASE WHEN contacts.status = 'accepted' THEN 'accepted' ELSE 'pending' END,
			    updated_at = now()
		RETURNING id, status, created_at
	`, c.ID, requesterID, addresseeID).Scan(&c.ID, &c.Status, &c.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("send contact request: %w", err)
	}
	return c, nil
}

func (s *ContactStore) ListForUser(ctx context.Context, userID string) ([]Contact, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id,
		       c.requester_id, u1.username,
		       c.addressee_id, u2.username,
		       c.status, c.created_at,
		       CASE WHEN c.requester_id = $1 THEN u2.id ELSE u1.id END AS peer_id,
		       CASE WHEN c.requester_id = $1 THEN u2.username ELSE u1.username END AS peer_username,
		       CASE WHEN c.requester_id = $1 THEN u2.display_name ELSE u1.display_name END AS peer_display,
		       CASE WHEN c.requester_id = $1 THEN u2.avatar_url ELSE u1.avatar_url END AS peer_avatar_url,
		       CASE WHEN c.requester_id = $1 THEN 'outgoing' ELSE 'incoming' END AS direction
		FROM contacts c
		JOIN users u1 ON u1.id = c.requester_id
		JOIN users u2 ON u2.id = c.addressee_id
		WHERE (c.requester_id = $1 OR c.addressee_id = $1)
		  AND c.status IN ('pending', 'accepted')
		ORDER BY c.updated_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list contacts: %w", err)
	}
	defer rows.Close()

	var out []Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(
			&c.ID,
			&c.RequesterID, &c.RequesterName,
			&c.AddresseeID, &c.AddresseeName,
			&c.Status, &c.CreatedAt,
			&c.PeerID, &c.PeerUsername, &c.PeerDisplay, &c.PeerAvatarURL, &c.Direction,
		); err != nil {
			return nil, fmt.Errorf("scan contact: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Accept marks an incoming request accepted and returns the peer (requester) user ID.
func (s *ContactStore) Accept(ctx context.Context, contactID, userID string) (string, error) {
	var peerID string
	err := s.pool.QueryRow(ctx, `
		UPDATE contacts
		SET status = 'accepted', updated_at = now()
		WHERE id = $1 AND addressee_id = $2 AND status = 'pending'
		RETURNING requester_id
	`, contactID, userID).Scan(&peerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("accept contact: %w", err)
	}
	return peerID, nil
}

// Decline marks a pending request declined and returns the other party's user ID.
func (s *ContactStore) Decline(ctx context.Context, contactID, userID string) (string, error) {
	var peerID string
	err := s.pool.QueryRow(ctx, `
		UPDATE contacts
		SET status = 'declined', updated_at = now()
		WHERE id = $1 AND (addressee_id = $2 OR requester_id = $2) AND status = 'pending'
		RETURNING CASE WHEN requester_id = $2 THEN addressee_id ELSE requester_id END
	`, contactID, userID).Scan(&peerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("decline contact: %w", err)
	}
	return peerID, nil
}

// Remove deletes a contact relationship and returns the other party's user ID.
func (s *ContactStore) Remove(ctx context.Context, contactID, userID string) (string, error) {
	var peerID string
	err := s.pool.QueryRow(ctx, `
		DELETE FROM contacts
		WHERE id = $1 AND (requester_id = $2 OR addressee_id = $2)
		RETURNING CASE WHEN requester_id = $2 THEN addressee_id ELSE requester_id END
	`, contactID, userID).Scan(&peerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("remove contact: %w", err)
	}
	return peerID, nil
}

func (s *ContactStore) AreFriends(ctx context.Context, userA, userB string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM contacts
			WHERE status = 'accepted'
			  AND ((requester_id = $1 AND addressee_id = $2) OR (requester_id = $2 AND addressee_id = $1))
		)
	`, userA, userB).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}
