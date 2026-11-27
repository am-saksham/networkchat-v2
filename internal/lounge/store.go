package lounge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/valkey-io/valkey-go"
)

const (
	MaxLoungeMessages = 50
	LoungeTTLSeconds  = 24 * 60 * 60 // 24h ephemeral
	ShardCapacity     = 200
	SlowModeThreshold = 30 // >30 msgs/min triggers 5s slow-mode
	SlowModeDuration  = 60 // seconds slow-mode stays active after burst
	SlowModeCooldown  = 5 * time.Second
)

type Topic struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// DefaultTopics lists the curated Vibe / Topic Lounges.
var DefaultTopics = []Topic{
	{Slug: "general", Name: "#general", Description: "Everything & anything happening right now"},
	{Slug: "tech-builders", Name: "#tech-builders", Description: "Code, startups, AI, and side projects"},
	{Slug: "gaming", Name: "#gaming", Description: "Squad up, streams, and game talk"},
	{Slug: "music", Name: "#music", Description: "Now playing, playlists, and beats"},
	{Slug: "late-night", Name: "#late-night", Description: "Chill late-night conversations"},
}

// IsLoungeRoom returns true for curated vibe lounges (and legacy global room).
func IsLoungeRoom(roomID string) bool {
	return strings.HasPrefix(roomID, "lounge:") || roomID == "global"
}

// RoomIDForTopic returns the primary shard ID for a topic slug.
func RoomIDForTopic(slug string) string {
	return "lounge:" + slug
}

// Store manages ephemeral 24h message ring-buffers (last 50) and auto slow-mode in Valkey.
type Store struct {
	client valkey.Client
}

func NewStore(client valkey.Client) *Store {
	if client == nil {
		return nil
	}
	return &Store{client: client}
}

type cachedMsg struct {
	ID         string `json:"id"`
	RoomID     string `json:"room_id"`
	SenderID   string `json:"sender_id"`
	SenderName string `json:"sender_name"`
	Content    string `json:"content"`
	Type       int16  `json:"type"`
	CreatedAt  int64  `json:"created_at_ms"`
}

// PushMessage appends a message to the room's Valkey ring-buffer (max 50, 24h TTL)
// and triggers 5s slow-mode if the room exceeds 30 messages/minute.
func (s *Store) PushMessage(ctx context.Context, msg *store.Message) error {
	if s == nil || s.client == nil {
		return nil
	}
	raw, err := json.Marshal(cachedMsg{
		ID:         msg.ID,
		RoomID:     msg.RoomID,
		SenderID:   msg.SenderID,
		SenderName: msg.SenderName,
		Content:    msg.Content,
		Type:       msg.Type,
		CreatedAt:  msg.CreatedAt.UnixMilli(),
	})
	if err != nil {
		return fmt.Errorf("marshal lounge msg: %w", err)
	}

	listKey := "lounge:msgs:" + msg.RoomID
	if err := s.client.Do(ctx, s.client.B().Lpush().Key(listKey).Element(string(raw)).Build()).Error(); err != nil {
		return fmt.Errorf("lpush lounge msg: %w", err)
	}
	_ = s.client.Do(ctx, s.client.B().Ltrim().Key(listKey).Start(0).Stop(MaxLoungeMessages-1).Build()).Error()
	_ = s.client.Do(ctx, s.client.B().Expire().Key(listKey).Seconds(LoungeTTLSeconds).Build()).Error()

	// Track per-minute velocity for Auto Slow-Mode (>30 msgs/min).
	bucket := time.Now().UTC().Unix() / 60
	rateKey := fmt.Sprintf("lounge:rate:%s:%d", msg.RoomID, bucket)
	count, err := s.client.Do(ctx, s.client.B().Incr().Key(rateKey).Build()).AsInt64()
	if err == nil {
		if count == 1 {
			_ = s.client.Do(ctx, s.client.B().Expire().Key(rateKey).Seconds(120).Build()).Error()
		}
		if count > SlowModeThreshold {
			slowKey := "lounge:slow:" + msg.RoomID
			_ = s.client.Do(ctx, s.client.B().Set().Key(slowKey).Value("1").Ex(time.Duration(SlowModeDuration)*time.Second).Build()).Error()
		}
	}
	return nil
}

// GetMessages returns up to limit recent messages (newest-first, matching MessageStore.GetHistory).
func (s *Store) GetMessages(ctx context.Context, roomID string, limit int) ([]store.Message, error) {
	if s == nil || s.client == nil {
		return []store.Message{}, nil
	}
	if limit <= 0 || limit > MaxLoungeMessages {
		limit = MaxLoungeMessages
	}

	vals, err := s.client.Do(ctx, s.client.B().Lrange().Key("lounge:msgs:"+roomID).Start(0).Stop(int64(limit-1)).Build()).AsStrSlice()
	if err != nil {
		return nil, fmt.Errorf("lrange lounge msgs: %w", err)
	}

	out := make([]store.Message, 0, len(vals))
	for _, v := range vals {
		var cm cachedMsg
		if err := json.Unmarshal([]byte(v), &cm); err != nil {
			continue
		}
		out = append(out, store.Message{
			ID:         cm.ID,
			RoomID:     cm.RoomID,
			SenderID:   cm.SenderID,
			SenderName: cm.SenderName,
			Content:    cm.Content,
			Type:       cm.Type,
			CreatedAt:  time.UnixMilli(cm.CreatedAt).UTC(),
		})
	}
	return out, nil
}

// IsSlowMode returns true if the lounge currently has 5s auto slow-mode enabled.
func (s *Store) IsSlowMode(ctx context.Context, roomID string) bool {
	if s == nil || s.client == nil {
		return false
	}
	n, err := s.client.Do(ctx, s.client.B().Exists().Key("lounge:slow:"+roomID).Build()).AsInt64()
	return err == nil && n > 0
}
