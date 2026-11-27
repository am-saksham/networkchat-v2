package gateway_test

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/gateway"
	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/coder/websocket"
	"github.com/valkey-io/valkey-go"
	"google.golang.org/protobuf/proto"
)

func sendEnv(t *testing.T, ctx context.Context, ws *websocket.Conn, env *chatpb.ClientEnvelope) {
	t.Helper()
	data, err := proto.Marshal(env)
	if err != nil {
		t.Fatalf("marshal client envelope: %v", err)
	}
	if err := ws.Write(ctx, websocket.MessageBinary, data); err != nil {
		t.Fatalf("ws write: %v", err)
	}
}

func readEnv(t *testing.T, ctx context.Context, ws *websocket.Conn) *chatpb.ServerEnvelope {
	t.Helper()
	_, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatalf("ws read: %v", err)
	}
	env := &chatpb.ServerEnvelope{}
	if err := proto.Unmarshal(data, env); err != nil {
		t.Fatalf("unmarshal server envelope: %v", err)
	}
	return env
}

func TestTwoClientsChat(t *testing.T) {
	jwtMgr := auth.NewJWTManager("test-gateway-secret")
	hub := gateway.NewHub(jwtMgr)
	srv := httptest.NewServer(gateway.NewHandler(hub, jwtMgr))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/connect"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pairA, err := jwtMgr.GenerateTokenPair("user-a", "alice")
	if err != nil {
		t.Fatalf("token A: %v", err)
	}
	pairB, err := jwtMgr.GenerateTokenPair("user-b", "bob")
	if err != nil {
		t.Fatalf("token B: %v", err)
	}

	wsA, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial A: %v", err)
	}
	defer wsA.Close(websocket.StatusNormalClosure, "")

	wsB, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial B: %v", err)
	}
	defer wsB.Close(websocket.StatusNormalClosure, "")

	// Authenticate both clients via AuthRequest
	sendEnv(t, ctx, wsA, &chatpb.ClientEnvelope{
		RequestId: 1,
		Payload:   &chatpb.ClientEnvelope_Auth{Auth: &chatpb.AuthRequest{Token: pairA.AccessToken}},
	})
	authRespA := readEnv(t, ctx, wsA).GetAuthResp()
	if authRespA == nil || !authRespA.Success || authRespA.Username != "alice" {
		t.Fatalf("unexpected authRespA: %+v", authRespA)
	}

	sendEnv(t, ctx, wsB, &chatpb.ClientEnvelope{
		RequestId: 1,
		Payload:   &chatpb.ClientEnvelope_Auth{Auth: &chatpb.AuthRequest{Token: pairB.AccessToken}},
	})
	authRespB := readEnv(t, ctx, wsB).GetAuthResp()
	if authRespB == nil || !authRespB.Success || authRespB.Username != "bob" {
		t.Fatalf("unexpected authRespB: %+v", authRespB)
	}

	// Both join room "engineering"
	sendEnv(t, ctx, wsA, &chatpb.ClientEnvelope{
		RequestId: 2,
		Payload:   &chatpb.ClientEnvelope_JoinRoom{JoinRoom: &chatpb.JoinRoom{RoomId: "engineering"}},
	})
	_ = readEnv(t, ctx, wsA) // USER_JOINED alice

	sendEnv(t, ctx, wsB, &chatpb.ClientEnvelope{
		RequestId: 2,
		Payload:   &chatpb.ClientEnvelope_JoinRoom{JoinRoom: &chatpb.JoinRoom{RoomId: "engineering"}},
	})
	_ = readEnv(t, ctx, wsA) // USER_JOINED bob
	_ = readEnv(t, ctx, wsB) // USER_JOINED bob

	// Alice sends "hello"
	sendEnv(t, ctx, wsA, &chatpb.ClientEnvelope{
		RequestId: 3,
		Payload: &chatpb.ClientEnvelope_SendMsg{
			SendMsg: &chatpb.SendMessage{
				RoomId:      "engineering",
				Content:     "hello from alice",
				ClientMsgId: "c-1",
			},
		},
	})

	// Alice gets Ack + ChatMessage; Bob gets ChatMessage
	var gotAck, gotAliceMsg bool
	for range 2 {
		env := readEnv(t, ctx, wsA)
		if ack := env.GetAck(); ack != nil && ack.ClientMsgId == "c-1" {
			gotAck = true
		}
		if msg := env.GetMessage(); msg != nil && msg.Content == "hello from alice" {
			gotAliceMsg = true
		}
	}
	if !gotAck || !gotAliceMsg {
		t.Fatalf("alice expected ack & msg, gotAck=%v gotMsg=%v", gotAck, gotAliceMsg)
	}

	bobEnv := readEnv(t, ctx, wsB)
	if msg := bobEnv.GetMessage(); msg == nil || msg.Content != "hello from alice" || msg.SenderName != "alice" {
		t.Fatalf("bob expected alice's message, got %+v", bobEnv)
	}

	// Alice leaves room -> Bob receives USER_LEFT
	sendEnv(t, ctx, wsA, &chatpb.ClientEnvelope{
		RequestId: 4,
		Payload:   &chatpb.ClientEnvelope_LeaveRoom{LeaveRoom: &chatpb.LeaveRoom{RoomId: "engineering"}},
	})
	leaveEvt := readEnv(t, ctx, wsB).GetRoomEvent()
	if leaveEvt == nil || leaveEvt.Type != chatpb.RoomEvent_EVENT_TYPE_USER_LEFT || leaveEvt.Username != "alice" {
		t.Fatalf("expected USER_LEFT for alice, got %+v", leaveEvt)
	}
}

func TestCrossGatewayFanout(t *testing.T) {
	addr := os.Getenv("VALKEY_URL")
	if addr == "" {
		addr = "localhost:6379"
	}
	vc1, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}})
	if err != nil {
		t.Skipf("skipping cross-gateway Valkey test: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := vc1.Do(ctx, vc1.B().Ping().Build()).Error(); err != nil {
		vc1.Close()
		t.Skipf("skipping cross-gateway Valkey test (ping failed): %v", err)
	}
	defer vc1.Close()

	vc2, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}})
	if err != nil {
		t.Fatalf("valkey client 2: %v", err)
	}
	defer vc2.Close()

	jwtMgr := auth.NewJWTManager("test-gateway-secret")

	hub1 := gateway.NewHub(jwtMgr)
	hub1.EnableValkey("gw-1", vc1)
	defer hub1.Close()
	srv1 := httptest.NewServer(gateway.NewHandler(hub1, jwtMgr))
	defer srv1.Close()

	hub2 := gateway.NewHub(jwtMgr)
	hub2.EnableValkey("gw-2", vc2)
	defer hub2.Close()
	srv2 := httptest.NewServer(gateway.NewHandler(hub2, jwtMgr))
	defer srv2.Close()

	pairA, _ := jwtMgr.GenerateTokenPair("fanout-a", "alice")
	pairB, _ := jwtMgr.GenerateTokenPair("fanout-b", "bob")

	wsA, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv1.URL, "http")+"/ws/connect?token="+pairA.AccessToken, nil)
	if err != nil {
		t.Fatalf("dial gw-1: %v", err)
	}
	defer wsA.Close(websocket.StatusNormalClosure, "")

	wsB, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv2.URL, "http")+"/ws/connect?token="+pairB.AccessToken, nil)
	if err != nil {
		t.Fatalf("dial gw-2: %v", err)
	}
	defer wsB.Close(websocket.StatusNormalClosure, "")

	roomID := "cross-gw-" + time.Now().Format("150405.000")

	sendEnv(t, ctx, wsA, &chatpb.ClientEnvelope{
		RequestId: 1,
		Payload:   &chatpb.ClientEnvelope_JoinRoom{JoinRoom: &chatpb.JoinRoom{RoomId: roomID}},
	})
	_ = readEnv(t, ctx, wsA) // USER_JOINED alice

	sendEnv(t, ctx, wsB, &chatpb.ClientEnvelope{
		RequestId: 1,
		Payload:   &chatpb.ClientEnvelope_JoinRoom{JoinRoom: &chatpb.JoinRoom{RoomId: roomID}},
	})
	_ = readEnv(t, ctx, wsA) // USER_JOINED bob (via Valkey!)
	_ = readEnv(t, ctx, wsB) // USER_JOINED bob

	// Alice on gw-1 sends message -> Bob on gw-2 must receive it via Valkey Pub/Sub
	sendEnv(t, ctx, wsA, &chatpb.ClientEnvelope{
		RequestId: 2,
		Payload: &chatpb.ClientEnvelope_SendMsg{
			SendMsg: &chatpb.SendMessage{
				RoomId:      roomID,
				Content:     "cross-gateway hello!",
				ClientMsgId: "xgw-1",
			},
		},
	})

	bobEnv := readEnv(t, ctx, wsB)
	if msg := bobEnv.GetMessage(); msg == nil || msg.Content != "cross-gateway hello!" || msg.SenderName != "alice" {
		t.Fatalf("expected cross-gateway message on gw-2, got %+v", bobEnv)
	}
}
