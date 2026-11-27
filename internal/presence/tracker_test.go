package presence_test

import (
	"context"
	"os"
	"testing"

	"github.com/am-saksham/networkchat-v2/internal/presence"
	"github.com/valkey-io/valkey-go"
)

func openValkey(t *testing.T) valkey.Client {
	t.Helper()
	addr := os.Getenv("VALKEY_URL")
	if addr == "" {
		addr = "localhost:6379"
	}
	c, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}})
	if err != nil {
		t.Skipf("skipping Valkey test: %v", err)
	}
	if err := c.Do(context.Background(), c.B().Ping().Build()).Error(); err != nil {
		c.Close()
		t.Skipf("skipping Valkey test (ping failed): %v", err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestPresenceLifecycle(t *testing.T) {
	c := openValkey(t)
	tracker := presence.NewTracker(c)
	ctx := context.Background()

	if err := tracker.SetOnline(ctx, "u-test-1", "alice", "gw-1", []string{"engineering"}); err != nil {
		t.Fatalf("set online: %v", err)
	}
	t.Cleanup(func() { _ = tracker.SetOffline(ctx, "u-test-1") })

	users, err := tracker.GetOnlineUsers(ctx)
	if err != nil {
		t.Fatalf("get online users: %v", err)
	}

	var found bool
	for _, u := range users {
		if u.UserID == "u-test-1" && u.Username == "alice" && u.Status == "ONLINE" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected u-test-1 in online users, got %+v", users)
	}

	if err := tracker.SetOffline(ctx, "u-test-1"); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	users, err = tracker.GetOnlineUsers(ctx)
	if err != nil {
		t.Fatalf("get online users after offline: %v", err)
	}
	for _, u := range users {
		if u.UserID == "u-test-1" {
			t.Fatal("expected u-test-1 to be removed after SetOffline")
		}
	}
}
