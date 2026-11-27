package store_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping PostgreSQL integration test: set DATABASE_URL or TEST_DATABASE_URL")
	}

	ctx := context.Background()
	s, err := store.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect to postgres: %v", err)
	}
	t.Cleanup(s.Close)

	if err := s.RunMigrations(ctx); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	return s
}

func TestULIDMonotonic(t *testing.T) {
	a := store.NewULID()
	b := store.NewULID()
	if a >= b {
		t.Fatalf("expected monotonic ULIDs, got %q >= %q", a, b)
	}
}

func TestUserRoomMessageLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	suffix := store.NewULID()
	user, err := s.Users.Create(ctx, "user_"+suffix, "Test User", "secret123")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if !s.Users.CheckPassword(user, "secret123") {
		t.Fatal("expected password check to succeed")
	}

	room, err := s.Rooms.Create(ctx, "room_"+suffix, user.ID, "roompass", 50)
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if !room.IsPrivate() || !room.CheckPassword("roompass") || room.CheckPassword("wrong") {
		t.Fatal("room password verification failed")
	}

	msg := &store.Message{
		ID:        store.NewULID(),
		RoomID:    room.ID,
		SenderID:  user.ID,
		Content:   "hello partitioned postgres",
		Type:      0,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.Messages.Insert(ctx, msg); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	history, err := s.Messages.GetHistory(ctx, room.ID, time.Now().UTC().Add(time.Minute), 10)
	if err != nil {
		t.Fatalf("get history: %v", err)
	}
	if len(history) != 1 || history[0].Content != "hello partitioned postgres" {
		t.Fatalf("unexpected history: %+v", history)
	}

	// Verify active room search & lifecycle archival
	found, err := s.Rooms.ListForUser(ctx, user.ID, "room_"+suffix[:8], 10, 0)
	if err != nil || len(found) == 0 {
		t.Fatalf("expected room search to find room_%s, err=%v", suffix, err)
	}
	owned, err := s.Rooms.CountOwnedActive(ctx, user.ID)
	if err != nil || owned != 1 {
		t.Fatalf("expected 1 owned active room, got %d (err=%v)", owned, err)
	}
}
