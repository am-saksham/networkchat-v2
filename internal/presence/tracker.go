package presence

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/valkey-io/valkey-go"
)

const (
	keyPrefix  = "presence:user:"
	defaultTTL = 30 * time.Second
)

type UserStatus struct {
	UserID    string   `json:"user_id"`
	Username  string   `json:"username"`
	GatewayID string   `json:"gateway"`
	RoomIDs   []string `json:"room_ids,omitempty"`
	Status    string   `json:"status"`
}

// Tracker stores ephemeral user presence in Valkey with automatic TTL expiration.
type Tracker struct {
	client valkey.Client
	ttl    time.Duration
}

func NewTracker(client valkey.Client) *Tracker {
	return &Tracker{client: client, ttl: defaultTTL}
}

func (t *Tracker) SetOnline(ctx context.Context, userID, username, gatewayID string, roomIDs []string) error {
	if t == nil || t.client == nil {
		return nil
	}
	payload, err := json.Marshal(UserStatus{
		UserID:    userID,
		Username:  username,
		GatewayID: gatewayID,
		RoomIDs:   roomIDs,
		Status:    "ONLINE",
	})
	if err != nil {
		return fmt.Errorf("marshal presence: %w", err)
	}

	cmd := t.client.B().Set().Key(keyPrefix + userID).Value(string(payload)).Ex(t.ttl).Build()
	if err := t.client.Do(ctx, cmd).Error(); err != nil {
		return fmt.Errorf("set presence: %w", err)
	}
	return nil
}

func (t *Tracker) SetOffline(ctx context.Context, userID string) error {
	if t == nil || t.client == nil {
		return nil
	}
	cmd := t.client.B().Del().Key(keyPrefix + userID).Build()
	if err := t.client.Do(ctx, cmd).Error(); err != nil {
		return fmt.Errorf("del presence: %w", err)
	}
	return nil
}

func (t *Tracker) GetOnlineUsers(ctx context.Context) ([]UserStatus, error) {
	if t == nil || t.client == nil {
		return []UserStatus{}, nil
	}

	var keys []string
	var cursor uint64
	for {
		scanCmd := t.client.B().Scan().Cursor(cursor).Match(keyPrefix + "*").Count(100).Build()
		res, err := t.client.Do(ctx, scanCmd).AsScanEntry()
		if err != nil {
			return nil, fmt.Errorf("scan presence keys: %w", err)
		}
		keys = append(keys, res.Elements...)
		cursor = res.Cursor
		if cursor == 0 {
			break
		}
	}

	if len(keys) == 0 {
		return []UserStatus{}, nil
	}

	mgetCmd := t.client.B().Mget().Key(keys...).Build()
	vals, err := t.client.Do(ctx, mgetCmd).ToArray()
	if err != nil {
		return nil, fmt.Errorf("mget presence: %w", err)
	}

	users := make([]UserStatus, 0, len(vals))
	for i, v := range vals {
		raw, err := v.ToString()
		if err != nil || raw == "" {
			continue
		}
		var u UserStatus
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			continue
		}
		if u.UserID == "" {
			u.UserID = strings.TrimPrefix(keys[i], keyPrefix)
		}
		users = append(users, u)
	}
	return users, nil
}
