package queue

import (
	"context"
	"fmt"

	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/protobuf/proto"
)

// Producer publishes chat messages to NATS JetStream for durable persistence.
type Producer struct {
	js jetstream.JetStream
}

func NewProducer(js jetstream.JetStream) *Producer {
	return &Producer{js: js}
}

func (p *Producer) PublishMessage(ctx context.Context, msg *chatpb.ChatMessage) error {
	if p == nil || p.js == nil {
		return nil
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal chat message: %w", err)
	}

	subject := SubjectPrefix + msg.GetRoomId()
	if _, err := p.js.Publish(ctx, subject, data, jetstream.WithMsgID(msg.GetMessageId())); err != nil {
		return fmt.Errorf("publish to jetstream %s: %w", subject, err)
	}
	return nil
}
