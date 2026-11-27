package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/metrics"
	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/rs/zerolog/log"
	"google.golang.org/protobuf/proto"
)

// Consumer pulls messages from the JetStream MESSAGES stream and persists them to PostgreSQL.
type Consumer struct {
	js        jetstream.JetStream
	msgStore  *store.MessageStore
	roomStore *store.RoomStore
	cc        jetstream.ConsumeContext
}

func NewConsumer(js jetstream.JetStream, msgStore *store.MessageStore, roomStore *store.RoomStore) *Consumer {
	return &Consumer{js: js, msgStore: msgStore, roomStore: roomStore}
}

func (c *Consumer) Start(ctx context.Context) error {
	cons, err := c.js.CreateOrUpdateConsumer(ctx, StreamName, jetstream.ConsumerConfig{
		Durable:       "persist-worker",
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       30 * time.Second,
		MaxDeliver:    5,
		FilterSubject: SubjectPattern,
	})
	if err != nil {
		return fmt.Errorf("create consumer: %w", err)
	}

	cc, err := cons.Consume(func(m jetstream.Msg) {
		chatMsg := &chatpb.ChatMessage{}
		if err := proto.Unmarshal(m.Data(), chatMsg); err != nil {
			log.Warn().Err(err).Msg("poison message in JetStream; terminating")
			_ = m.Term()
			return
		}

		insertCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		createdAt := time.UnixMilli(chatMsg.GetTimestampMs()).UTC()
		err := c.msgStore.Insert(insertCtx, &store.Message{
			ID:        chatMsg.GetMessageId(),
			RoomID:    chatMsg.GetRoomId(),
			SenderID:  chatMsg.GetSenderId(),
			Content:   chatMsg.GetContent(),
			Type:      int16(chatMsg.GetType()),
			CreatedAt: createdAt,
		})
		if err == nil && c.roomStore != nil {
			_ = c.roomStore.TouchActivity(insertCtx, chatMsg.GetRoomId(), createdAt)
		}
		cancel()

		if err != nil {
			log.Error().Err(err).Str("msg_id", chatMsg.GetMessageId()).Msg("failed to persist message; naking")
			_ = m.Nak()
			return
		}

		if err := m.Ack(); err != nil {
			log.Warn().Err(err).Str("msg_id", chatMsg.GetMessageId()).Msg("failed to ack message")
		} else {
			metrics.NATSMessagesConsumed.Inc()
		}
	})
	if err != nil {
		return fmt.Errorf("start consume: %w", err)
	}

	c.cc = cc
	log.Info().Str("stream", StreamName).Str("consumer", "persist-worker").Msg("NATS persist consumer started")
	return nil
}

func (c *Consumer) Stop() {
	if c.cc != nil {
		c.cc.Stop()
	}
}
