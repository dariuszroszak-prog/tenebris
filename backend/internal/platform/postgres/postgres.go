// Package postgres is the PostgreSQL connection for durable authoritative state
// (accounts, characters, inventory, currencies, transactions).
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a pool and pings the database, retrying while the container starts.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	var last error
	for attempt := 1; attempt <= 20; attempt++ {
		pool, err := pgxpool.New(ctx, databaseURL)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err = pool.Ping(pingCtx)
			cancel()
			if err == nil {
				return pool, nil
			}
			pool.Close()
		}
		last = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, fmt.Errorf("connect after retries: %w", last)
}
