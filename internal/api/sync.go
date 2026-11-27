package api

import (
	"context"

	"github.com/valkey-io/valkey-go"
)

// SyncNotifier publishes lightweight real-time UI invalidation events over Valkey Pub/Sub.
type SyncNotifier struct {
	client valkey.Client
}

func NewSyncNotifier(client valkey.Client) *SyncNotifier {
	if client == nil {
		return nil
	}
	return &SyncNotifier{client: client}
}

func (s *SyncNotifier) NotifyUser(ctx context.Context, userID, event string) {
	if s == nil || s.client == nil || userID == "" {
		return
	}
	_ = s.client.Do(ctx, s.client.B().Publish().Channel("sync:user:"+userID).Message(event).Build()).Error()
}

func (s *SyncNotifier) NotifyAll(ctx context.Context, event string) {
	if s == nil || s.client == nil {
		return
	}
	_ = s.client.Do(ctx, s.client.B().Publish().Channel("sync:all").Message(event).Build()).Error()
}
