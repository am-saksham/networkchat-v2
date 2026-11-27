package ratelimit

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/valkey-io/valkey-go"
)

//go:embed scripts/sliding_window.lua
var slidingWindowLua string

// Limiter enforces per-user sliding-window rate limits in Valkey.
type Limiter struct {
	client valkey.Client
	script *valkey.Lua
	seq    atomic.Uint64
}

func NewLimiter(client valkey.Client) *Limiter {
	return &Limiter{
		client: client,
		script: valkey.NewLuaScript(slidingWindowLua),
	}
}

// Allow returns true if userID is within maxCount actions per window.
func (l *Limiter) Allow(ctx context.Context, userID, action string, maxCount int, window time.Duration) (bool, error) {
	if l == nil || l.client == nil {
		return true, nil
	}

	nowMs := time.Now().UnixMilli()
	seq := l.seq.Add(1)
	key := fmt.Sprintf("ratelimit:%s:%s", userID, action)
	member := fmt.Sprintf("%d:%d", nowMs, seq)

	res, err := l.script.Exec(
		ctx,
		l.client,
		[]string{key},
		[]string{
			strconv.Itoa(maxCount),
			strconv.Itoa(int(window.Seconds())),
			strconv.FormatInt(nowMs, 10),
			member,
		},
	).AsInt64()
	if err != nil {
		return false, fmt.Errorf("eval ratelimit script: %w", err)
	}
	return res == 1, nil
}
