package gateway

import (
	"context"
	"sync"
	"time"

	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
)

const (
	writeWait      = 10 * time.Second
	pingPeriod     = 54 * time.Second
	maxMessageSize = 32 * 1024
	sendBufSize    = 256
)

// Conn represents a single authenticated (or pending-auth) WebSocket client connection.
type Conn struct {
	ws        *websocket.Conn
	hub       *Hub
	send      chan []byte
	userID    string
	username  string
	sessionID string
	authed    bool
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
}

func newConn(parentCtx context.Context, ws *websocket.Conn, hub *Hub) *Conn {
	ctx, cancel := context.WithCancel(parentCtx)
	return &Conn{
		ws:     ws,
		hub:    hub,
		send:   make(chan []byte, sendBufSize),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (c *Conn) close() {
	c.closeOnce.Do(func() {
		c.cancel()
		_ = c.ws.Close(websocket.StatusNormalClosure, "")
	})
}

func (c *Conn) readPump() {
	defer func() {
		c.hub.Unregister(c)
		c.close()
	}()

	c.ws.SetReadLimit(maxMessageSize)

	for {
		_, data, err := c.ws.Read(c.ctx)
		if err != nil {
			return
		}

		envelope := &chatpb.ClientEnvelope{}
		if err := proto.Unmarshal(data, envelope); err != nil {
			c.sendError(0, chatpb.ErrorResponse_ERROR_CODE_INVALID_PAYLOAD, "malformed protobuf")
			continue
		}

		c.hub.HandleEnvelope(c, envelope)
	}
}

func (c *Conn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			if !ok {
				return
			}
			ctx, cancel := context.WithTimeout(c.ctx, writeWait)
			err := c.ws.Write(ctx, websocket.MessageBinary, msg)
			cancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(c.ctx, writeWait)
			err := c.ws.Ping(ctx)
			cancel()
			if err != nil {
				return
			}
		case <-c.ctx.Done():
			return
		}
	}
}

// Send marshals and queues a ServerEnvelope to be written by writePump.
func (c *Conn) Send(envelope *chatpb.ServerEnvelope) {
	data, err := proto.Marshal(envelope)
	if err != nil {
		return
	}
	c.SendBytes(data)
}

// SendBytes queues pre-marshaled protobuf bytes to writePump without blocking.
func (c *Conn) SendBytes(data []byte) {
	select {
	case <-c.ctx.Done():
		return
	case c.send <- data:
	default:
		// Slow client: drop connection to protect gateway memory.
		c.close()
	}
}

func (c *Conn) sendError(reqID uint64, code chatpb.ErrorResponse_ErrorCode, msg string) {
	c.Send(&chatpb.ServerEnvelope{
		RequestId: reqID,
		Payload: &chatpb.ServerEnvelope_Error{
			Error: &chatpb.ErrorResponse{
				Code:    code,
				Message: msg,
			},
		},
	})
}
