package queue_test

import (
	"context"
	"os"
	"testing"
	"time"

	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/am-saksham/networkchat-v2/internal/queue"
	"github.com/am-saksham/networkchat-v2/internal/store"
)

func TestPublishAndPersistToPostgres(t *testing.T) {
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = "nats://localhost:4222"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	nc, js, err := queue.Connect(ctx, natsURL)
	if err != nil {
		t.Skipf("skipping NATS test: %v", err)
	}
	defer nc.Close()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping NATS->PostgreSQL persistence test: set DATABASE_URL or TEST_DATABASE_URL")
	}

	db, err := store.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer db.Close()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}

	consumer := queue.NewConsumer(js, db.Messages, db.Rooms)
	if err := consumer.Start(ctx); err != nil {
		t.Fatalf("start consumer: %v", err)
	}
	defer consumer.Stop()

	producer := queue.NewProducer(js)
	roomID := "nats-room-" + store.NewULID()
	msgID := store.NewULID()

	err = producer.PublishMessage(ctx, &chatpb.ChatMessage{
		MessageId:   msgID,
		RoomId:      roomID,
		SenderId:    "user-nats-1",
		SenderName:  "saksham",
		Content:     "durable message via JetStream",
		TimestampMs: time.Now().UTC().UnixMilli(),
		Type:        chatpb.ChatMessage_MESSAGE_TYPE_TEXT,
	})
	if err != nil {
		t.Fatalf("publish message: %v", err)
	}

	// Poll PostgreSQL until the async consumer inserts the message
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		hist, err := db.Messages.GetHistory(ctx, roomID, time.Now().UTC().Add(time.Minute), 10)
		if err == nil && len(hist) == 1 && hist[0].ID == msgID {
			if hist[0].Content != "durable message via JetStream" {
				t.Fatalf("unexpected content: %q", hist[0].Content)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for message %s to be persisted to PostgreSQL", msgID)
}
