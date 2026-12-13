// Package redis is the Redis connection for ephemeral authoritative state.
// Session locks and short-lived join tokens belong here once those modules exist.
// Durable inventory and currency commits stay in PostgreSQL.
package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Connect opens a client and pings Redis, retrying while the container starts.
func Connect(ctx context.Context, redisURL string) (*goredis.Client, error) {
	opt, err := goredis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}

	var last error
	for attempt := 1; attempt <= 20; attempt++ {
		client := goredis.NewClient(opt)
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = client.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			return client, nil
		}
		last = err
		_ = client.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, fmt.Errorf("connect after retries: %w", last)
}
