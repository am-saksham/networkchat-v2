package gateway

import (
	"context"
	"strings"
	"sync"

	"github.com/rs/zerolog/log"
	"github.com/valkey-io/valkey-go"
)

const (
	roomChannelPrefix = "room:"
	syncUserPrefix    = "sync:user:"
	syncAllChannel    = "sync:all"
)

// Fanout bridges local Hub rooms and user sync channels with Valkey Pub/Sub.
type Fanout struct {
	client    valkey.Client
	dedicated valkey.DedicatedClient
	cancelDed func()
	mu        sync.Mutex
	onMessage func(roomID string, data []byte)
	onSync    func(userID string, event string)
}

func NewFanout(
	client valkey.Client,
	onMessage func(roomID string, data []byte),
	onSync ...func(userID string, event string),
) *Fanout {
	var syncFn func(userID string, event string)
	if len(onSync) > 0 {
		syncFn = onSync[0]
	}

	dc, cancel := client.Dedicate()
	f := &Fanout{
		client:    client,
		dedicated: dc,
		cancelDed: cancel,
		onMessage: onMessage,
		onSync:    syncFn,
	}

	errCh := dc.SetPubSubHooks(valkey.PubSubHooks{
		OnMessage: func(m valkey.PubSubMessage) {
			if strings.HasPrefix(m.Channel, roomChannelPrefix) {
				roomID := strings.TrimPrefix(m.Channel, roomChannelPrefix)
				f.onMessage(roomID, []byte(m.Message))
			} else if m.Channel == syncAllChannel && f.onSync != nil {
				f.onSync("", m.Message)
			} else if strings.HasPrefix(m.Channel, syncUserPrefix) && f.onSync != nil {
				userID := strings.TrimPrefix(m.Channel, syncUserPrefix)
				f.onSync(userID, m.Message)
			}
		},
	})

	go func() {
		if err, ok := <-errCh; ok && err != nil {
			log.Warn().Err(err).Msg("valkey pubsub hook closed")
		}
	}()

	return f
}

func (f *Fanout) Subscribe(ctx context.Context, roomID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := roomChannelPrefix + roomID
	return f.dedicated.Do(ctx, f.dedicated.B().Subscribe().Channel(ch).Build()).Error()
}

func (f *Fanout) Unsubscribe(ctx context.Context, roomID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := roomChannelPrefix + roomID
	return f.dedicated.Do(ctx, f.dedicated.B().Unsubscribe().Channel(ch).Build()).Error()
}

func (f *Fanout) SubscribeSyncAll(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dedicated.Do(ctx, f.dedicated.B().Subscribe().Channel(syncAllChannel).Build()).Error()
}

func (f *Fanout) SubscribeUser(ctx context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := syncUserPrefix + userID
	return f.dedicated.Do(ctx, f.dedicated.B().Subscribe().Channel(ch).Build()).Error()
}

func (f *Fanout) UnsubscribeUser(ctx context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := syncUserPrefix + userID
	return f.dedicated.Do(ctx, f.dedicated.B().Unsubscribe().Channel(ch).Build()).Error()
}

func (f *Fanout) Publish(ctx context.Context, roomID string, data []byte) error {
	ch := roomChannelPrefix + roomID
	return f.client.Do(ctx, f.client.B().Publish().Channel(ch).Message(string(data)).Build()).Error()
}

func (f *Fanout) Close() {
	if f.cancelDed != nil {
		f.cancelDed()
	}
}
