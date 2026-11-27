package gateway

import (
	"context"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/lounge"
	"github.com/am-saksham/networkchat-v2/internal/metrics"
	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/rs/zerolog/log"
)

// HandleEnvelope routes an incoming ClientEnvelope from a WebSocket connection.
func (h *Hub) HandleEnvelope(conn *Conn, env *chatpb.ClientEnvelope) {
	start := time.Now()
	reqID := env.GetRequestId()

	if authReq := env.GetAuth(); authReq != nil {
		h.handleAuth(conn, reqID, authReq)
		return
	}

	if !conn.authed {
		conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_AUTH_FAILED, "authenticate first")
		return
	}

	switch p := env.Payload.(type) {
	case *chatpb.ClientEnvelope_JoinRoom:
		roomID := p.JoinRoom.GetRoomId()
		if roomID == "" {
			conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_INVALID_PAYLOAD, "room_id is required")
			return
		}
		if h.roomsDB != nil {
			room, err := h.roomsDB.GetByID(context.Background(), roomID)
			if err != nil {
				conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_ROOM_NOT_FOUND, "room not found")
				return
			}
			if room.IsPrivate() || room.IsDM {
				member, err := h.roomsDB.IsMember(context.Background(), roomID, conn.userID)
				if err != nil || !member {
					if room.IsDM || !room.CheckPassword(p.JoinRoom.GetPassword()) {
						conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_WRONG_PASSWORD, "not authorized to join room")
						return
					}
					_ = h.roomsDB.AddMember(context.Background(), roomID, conn.userID, "member")
				}
			}
		}
		h.JoinRoom(conn, roomID)
		metrics.WSMessagesTotal.WithLabelValues("in", "join").Inc()
		metrics.WSMessageLatency.WithLabelValues("join").Observe(time.Since(start).Seconds())

	case *chatpb.ClientEnvelope_LeaveRoom:
		roomID := p.LeaveRoom.GetRoomId()
		if roomID == "" {
			conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_INVALID_PAYLOAD, "room_id is required")
			return
		}
		h.LeaveRoom(conn, roomID)
		metrics.WSMessagesTotal.WithLabelValues("in", "leave").Inc()
		metrics.WSMessageLatency.WithLabelValues("leave").Observe(time.Since(start).Seconds())

	case *chatpb.ClientEnvelope_SendMsg:
		h.handleSendMessage(conn, reqID, p.SendMsg)
		metrics.WSMessagesTotal.WithLabelValues("in", "chat").Inc()
		metrics.WSMessageLatency.WithLabelValues("chat").Observe(time.Since(start).Seconds())

	case *chatpb.ClientEnvelope_Heartbeat:
		h.refreshPresence(conn)

	case *chatpb.ClientEnvelope_Typing:
		if !h.IsInRoom(conn, p.Typing.GetRoomId()) {
			conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_NOT_IN_ROOM, "not in room")
			return
		}

	default:
		conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_INVALID_PAYLOAD, "unsupported payload")
	}
}

func (h *Hub) handleAuth(conn *Conn, reqID uint64, req *chatpb.AuthRequest) {
	claims, err := h.jwtMgr.ValidateAccessToken(req.GetToken())
	if err != nil {
		conn.Send(&chatpb.ServerEnvelope{
			RequestId: reqID,
			Payload: &chatpb.ServerEnvelope_AuthResp{
				AuthResp: &chatpb.AuthResponse{
					Success: false,
					Error:   "invalid or expired token",
				},
			},
		})
		conn.close()
		return
	}

	conn.userID = claims.UserID
	conn.username = claims.Username
	conn.sessionID = store.NewULID()
	conn.authed = true
	h.registerUserConn(conn)
	h.refreshPresence(conn)

	conn.Send(&chatpb.ServerEnvelope{
		RequestId: reqID,
		Payload: &chatpb.ServerEnvelope_AuthResp{
			AuthResp: &chatpb.AuthResponse{
				Success:   true,
				UserId:    conn.userID,
				Username:  conn.username,
				SessionId: conn.sessionID,
			},
		},
	})
}

func (h *Hub) handleSendMessage(conn *Conn, reqID uint64, req *chatpb.SendMessage) {
	roomID := req.GetRoomId()
	if roomID == "" || req.GetContent() == "" {
		conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_INVALID_PAYLOAD, "room_id and content are required")
		return
	}

	if !h.IsInRoom(conn, roomID) {
		conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_NOT_IN_ROOM, "join room before sending messages")
		return
	}

	isLounge := lounge.IsLoungeRoom(roomID)

	if h.limiter != nil {
		if isLounge && h.lounges != nil && h.lounges.IsSlowMode(context.Background(), roomID) {
			allowed, err := h.limiter.Allow(context.Background(), conn.userID, "slow:"+roomID, 1, lounge.SlowModeCooldown)
			if err == nil && !allowed {
				conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_RATE_LIMITED, "Slow mode active: wait 5s between messages")
				return
			}
		} else {
			allowed, err := h.limiter.Allow(context.Background(), conn.userID, "msg", 30, time.Minute)
			if err == nil && !allowed {
				conn.sendError(reqID, chatpb.ErrorResponse_ERROR_CODE_RATE_LIMITED, "rate limit exceeded (max 30 messages/min)")
				return
			}
		}
	}

	msgID := store.NewULID()
	nowMs := time.Now().UTC().UnixMilli()

	chatMsg := &chatpb.ChatMessage{
		MessageId:   msgID,
		RoomId:      roomID,
		SenderId:    conn.userID,
		SenderName:  conn.username,
		Content:     req.GetContent(),
		TimestampMs: nowMs,
		Type:        chatpb.ChatMessage_MESSAGE_TYPE_TEXT,
	}

	// Optimistic ACK back to sender
	conn.Send(&chatpb.ServerEnvelope{
		RequestId: reqID,
		Payload: &chatpb.ServerEnvelope_Ack{
			Ack: &chatpb.MessageAck{
				ClientMsgId: req.GetClientMsgId(),
				MessageId:   msgID,
				TimestampMs: nowMs,
			},
		},
	})

	if isLounge && h.lounges != nil {
		// Vibe Lounges: ephemeral 24h ring-buffer in Valkey (last 50 msgs, zero PostgreSQL pileup).
		if err := h.lounges.PushMessage(context.Background(), &store.Message{
			ID:         msgID,
			RoomID:     roomID,
			SenderID:   conn.userID,
			SenderName: conn.username,
			Content:    req.GetContent(),
			Type:       int16(chatpb.ChatMessage_MESSAGE_TYPE_TEXT),
			CreatedAt:  time.UnixMilli(nowMs).UTC(),
		}); err != nil {
			log.Error().Err(err).Str("msg_id", msgID).Msg("failed to push lounge message to Valkey")
		}
	} else if h.producer != nil {
		// DMs & Private Rooms: durable Store-and-Forward via NATS JetStream -> PostgreSQL.
		if err := h.producer.PublishMessage(context.Background(), chatMsg); err != nil {
			log.Error().Err(err).Str("msg_id", msgID).Msg("failed to publish message to NATS")
		}
	}

	// Live fan-out across gateways via Valkey Pub/Sub (or local fallback)
	h.Broadcast(roomID, &chatpb.ServerEnvelope{
		Payload: &chatpb.ServerEnvelope_Message{
			Message: chatMsg,
		},
	})
}
