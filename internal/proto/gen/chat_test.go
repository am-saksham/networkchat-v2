package chatpb_test

import (
	"testing"

	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"google.golang.org/protobuf/proto"
)

func TestClientEnvelopeRoundTrip(t *testing.T) {
	original := &chatpb.ClientEnvelope{
		RequestId: 42,
		Payload: &chatpb.ClientEnvelope_SendMsg{
			SendMsg: &chatpb.SendMessage{
				RoomId:      "room-123",
				Content:     "Hello, world! 🎉 with /slashes/ and special chars",
				ClientMsgId: "cli-001",
			},
		},
	}

	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	decoded := &chatpb.ClientEnvelope{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.GetRequestId() != 42 {
		t.Errorf("request_id mismatch: %d", decoded.GetRequestId())
	}

	msg := decoded.GetSendMsg()
	if msg == nil {
		t.Fatal("expected SendMessage payload, got nil")
	}
	if msg.Content != "Hello, world! 🎉 with /slashes/ and special chars" {
		t.Errorf("content mismatch: %q", msg.Content)
	}
	if msg.RoomId != "room-123" {
		t.Errorf("room_id mismatch: %q", msg.RoomId)
	}
	if msg.ClientMsgId != "cli-001" {
		t.Errorf("client_msg_id mismatch: %q", msg.ClientMsgId)
	}

	t.Logf("✓ Wire size: %d bytes", len(data))
}

func TestServerEnvelopeRoundTrip(t *testing.T) {
	original := &chatpb.ServerEnvelope{
		RequestId: 99,
		Payload: &chatpb.ServerEnvelope_Message{
			Message: &chatpb.ChatMessage{
				MessageId:   "01JX0000000000000000000001",
				RoomId:      "room-123",
				SenderId:    "user-1",
				SenderName:  "saksham/admin",
				Content:     "Test /m/Room/Content/e/ injection safe",
				TimestampMs: 1764059900000,
				Type:        chatpb.ChatMessage_MESSAGE_TYPE_TEXT,
			},
		},
	}

	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	decoded := &chatpb.ServerEnvelope{}
	if err := proto.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	msg := decoded.GetMessage()
	if msg == nil {
		t.Fatal("expected ChatMessage payload, got nil")
	}
	if msg.SenderName != "saksham/admin" {
		t.Errorf("sender_name mismatch: %q", msg.SenderName)
	}
	if msg.Content != "Test /m/Room/Content/e/ injection safe" {
		t.Errorf("content mismatch: %q", msg.Content)
	}
}
