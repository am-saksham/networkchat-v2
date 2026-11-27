package ratelimit_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/ratelimit"
	"github.com/valkey-io/valkey-go"
)

func TestSlidingWindowLimiter(t *testing.T) {
	addr := os.Getenv("VALKEY_URL")
	if addr == "" {
		addr = "localhost:6379"
	}
	c, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}})
	if err != nil {
		t.Skipf("skipping Valkey test: %v", err)
	}
	ctx := context.Background()
	if err := c.Do(ctx, c.B().Ping().Build()).Error(); err != nil {
		c.Close()
		t.Skipf("skipping Valkey test (ping failed): %v", err)
	}
	defer c.Close()

	userID := "rl-test-" + time.Now().Format("150405.000")
	limiter := ratelimit.NewLimiter(c)

	for i := range 3 {
		ok, err := limiter.Allow(ctx, userID, "msg", 3, 10*time.Second)
		if err != nil {
			t.Fatalf("allow %d: %v", i, err)
		}
		if !ok {
			t.Fatalf("expected request %d to be allowed", i+1)
		}
	}

	// 4th request within window must be rejected
	ok, err := limiter.Allow(ctx, userID, "msg", 3, 10*time.Second)
	if err != nil {
		t.Fatalf("allow 4th: %v", err)
	}
	if ok {
		t.Fatal("expected 4th request to be rate-limited")
	}
}
