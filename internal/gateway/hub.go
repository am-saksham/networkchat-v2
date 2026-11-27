package gateway

import (
	"context"
	"sync"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/lounge"
	"github.com/am-saksham/networkchat-v2/internal/presence"
	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/am-saksham/networkchat-v2/internal/queue"
	"github.com/am-saksham/networkchat-v2/internal/ratelimit"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/rs/zerolog/log"
	"github.com/valkey-io/valkey-go"
	"google.golang.org/protobuf/proto"
)

// Hub manages active WebSocket connections and room-level message fan-out.
type Hub struct {
	jwtMgr    *auth.JWTManager
	gatewayID string
	fanout    *Fanout
	presence  *presence.Tracker
	limiter   *ratelimit.Limiter
	lounges   *lounge.Store
	producer  *queue.Producer
	roomsDB   *store.RoomStore

	mu        sync.RWMutex
	rooms     map[string]map[*Conn]struct{}
	connRooms map[*Conn]map[string]struct{}
	users     map[string]map[*Conn]struct{}
}

func NewHub(jwtMgr *auth.JWTManager) *Hub {
	return &Hub{
		jwtMgr:    jwtMgr,
		gatewayID: "gw-local",
		rooms:     make(map[string]map[*Conn]struct{}),
		connRooms: make(map[*Conn]map[string]struct{}),
		users:     make(map[string]map[*Conn]struct{}),
	}
}

// EnableValkey attaches Valkey-backed presence, rate limiting, and cross-gateway Pub/Sub fan-out.
func (h *Hub) EnableValkey(gatewayID string, client valkey.Client) {
	if gatewayID != "" {
		h.gatewayID = gatewayID
	}
	h.presence = presence.NewTracker(client)
	h.limiter = ratelimit.NewLimiter(client)
	h.lounges = lounge.NewStore(client)
	h.fanout = NewFanout(
		client,
		func(roomID string, data []byte) {
			h.broadcastLocal(roomID, data)
		},
		func(userID string, event string) {
			h.sendSyncEvent(userID, event)
		},
	)
	_ = h.fanout.SubscribeSyncAll(context.Background())
}

// EnableNATS attaches a JetStream producer for durable async message persistence.
func (h *Hub) EnableNATS(producer *queue.Producer) {
	h.producer = producer
}

// EnableRoomStore attaches PostgreSQL room authorization for private rooms.
func (h *Hub) EnableRoomStore(rooms *store.RoomStore) {
	h.roomsDB = rooms
}

func (h *Hub) Close() {
	if h.fanout != nil {
		h.fanout.Close()
	}
}

// JoinRoom adds a connection to a room and broadcasts a USER_JOINED event.
func (h *Hub) JoinRoom(conn *Conn, roomID string) {
	h.mu.Lock()
	conns, ok := h.rooms[roomID]
	if !ok {
		conns = make(map[*Conn]struct{})
		h.rooms[roomID] = conns
	}
	if _, already := conns[conn]; already {
		h.mu.Unlock()
		return
	}
	conns[conn] = struct{}{}
	firstLocal := len(conns) == 1

	joined, ok := h.connRooms[conn]
	if !ok {
		joined = make(map[string]struct{})
		h.connRooms[conn] = joined
	}
	joined[roomID] = struct{}{}
	memberCount := int32(len(conns))
	h.mu.Unlock()

	if firstLocal && h.fanout != nil {
		if err := h.fanout.Subscribe(context.Background(), roomID); err != nil {
			log.Warn().Err(err).Str("room_id", roomID).Msg("valkey subscribe failed")
		}
	}

	h.refreshPresence(conn)

	h.Broadcast(roomID, &chatpb.ServerEnvelope{
		Payload: &chatpb.ServerEnvelope_RoomEvent{
			RoomEvent: &chatpb.RoomEvent{
				RoomId:      roomID,
				UserId:      conn.userID,
				Username:    conn.username,
				Type:        chatpb.RoomEvent_EVENT_TYPE_USER_JOINED,
				MemberCount: memberCount,
			},
		},
	})
}

// LeaveRoom removes a connection from a room and broadcasts a USER_LEFT event.
func (h *Hub) LeaveRoom(conn *Conn, roomID string) {
	h.mu.Lock()
	conns, ok := h.rooms[roomID]
	if !ok {
		h.mu.Unlock()
		return
	}
	if _, present := conns[conn]; !present {
		h.mu.Unlock()
		return
	}
	delete(conns, conn)
	memberCount := int32(len(conns))
	if memberCount == 0 {
		delete(h.rooms, roomID)
	}
	if joined, ok := h.connRooms[conn]; ok {
		delete(joined, roomID)
	}
	h.mu.Unlock()

	if memberCount == 0 && h.fanout != nil {
		_ = h.fanout.Unsubscribe(context.Background(), roomID)
	}

	h.Broadcast(roomID, &chatpb.ServerEnvelope{
		Payload: &chatpb.ServerEnvelope_RoomEvent{
			RoomEvent: &chatpb.RoomEvent{
				RoomId:      roomID,
				UserId:      conn.userID,
				Username:    conn.username,
				Type:        chatpb.RoomEvent_EVENT_TYPE_USER_LEFT,
				MemberCount: memberCount,
			},
		},
	})
}

// Unregister removes a connection from all joined rooms and clears presence on disconnect.
func (h *Hub) Unregister(conn *Conn) {
	h.mu.Lock()
	joined := h.connRooms[conn]
	roomIDs := make([]string, 0, len(joined))
	for id := range joined {
		roomIDs = append(roomIDs, id)
	}
	h.mu.Unlock()

	for _, id := range roomIDs {
		h.LeaveRoom(conn, id)
	}

	h.mu.Lock()
	delete(h.connRooms, conn)
	userEmpty := false
	if conn.authed && conn.userID != "" {
		if uc, ok := h.users[conn.userID]; ok {
			delete(uc, conn)
			if len(uc) == 0 {
				delete(h.users, conn.userID)
				userEmpty = true
			}
		}
	}
	h.mu.Unlock()

	if userEmpty && h.fanout != nil {
		_ = h.fanout.UnsubscribeUser(context.Background(), conn.userID)
	}
	if conn.authed && h.presence != nil {
		_ = h.presence.SetOffline(context.Background(), conn.userID)
	}
}

func (h *Hub) registerUserConn(conn *Conn) {
	if !conn.authed || conn.userID == "" {
		return
	}
	h.mu.Lock()
	uc, ok := h.users[conn.userID]
	if !ok {
		uc = make(map[*Conn]struct{})
		h.users[conn.userID] = uc
	}
	uc[conn] = struct{}{}
	first := len(uc) == 1
	h.mu.Unlock()

	if first && h.fanout != nil {
		_ = h.fanout.SubscribeUser(context.Background(), conn.userID)
	}
}

func (h *Hub) sendSyncEvent(userID, event string) {
	env := &chatpb.ServerEnvelope{
		Payload: &chatpb.ServerEnvelope_RoomEvent{
			RoomEvent: &chatpb.RoomEvent{
				RoomId:   "__sync__",
				UserId:   userID,
				Username: event,
				Type:     chatpb.RoomEvent_EVENT_TYPE_UNSPECIFIED,
			},
		},
	}
	data, err := proto.Marshal(env)
	if err != nil {
		return
	}

	h.mu.RLock()
	var targets []*Conn
	if userID == "" {
		for _, uc := range h.users {
			for c := range uc {
				targets = append(targets, c)
			}
		}
	} else {
		for c := range h.users[userID] {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.SendBytes(data)
	}
}

// IsInRoom reports whether conn is currently joined to roomID.
func (h *Hub) IsInRoom(conn *Conn, roomID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.rooms[roomID][conn]
	return ok
}

// Broadcast marshals envelope once and fans it out across gateways (via Valkey) or locally.
func (h *Hub) Broadcast(roomID string, envelope *chatpb.ServerEnvelope) {
	data, err := proto.Marshal(envelope)
	if err != nil {
		return
	}

	if h.fanout != nil {
		if err := h.fanout.Publish(context.Background(), roomID, data); err == nil {
			return
		} else {
			log.Warn().Err(err).Str("room_id", roomID).Msg("valkey publish failed, falling back to local")
		}
	}

	h.broadcastLocal(roomID, data)
}

func (h *Hub) broadcastLocal(roomID string, data []byte) {
	h.mu.RLock()
	conns := h.rooms[roomID]
	targets := make([]*Conn, 0, len(conns))
	for c := range conns {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.SendBytes(data)
	}
}

func (h *Hub) refreshPresence(conn *Conn) {
	if !conn.authed || h.presence == nil {
		return
	}
	h.mu.RLock()
	joined := h.connRooms[conn]
	roomIDs := make([]string, 0, len(joined))
	for id := range joined {
		roomIDs = append(roomIDs, id)
	}
	h.mu.RUnlock()

	if err := h.presence.SetOnline(context.Background(), conn.userID, conn.username, h.gatewayID, roomIDs); err != nil {
		log.Warn().Err(err).Str("user_id", conn.userID).Msg("presence refresh failed")
	}
}
