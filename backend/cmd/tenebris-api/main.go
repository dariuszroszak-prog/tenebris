// Command tenebris-api is the Tenebris external backend.
//
// The game is three tiers. This process is the third:
// authoritative for accounts, login tokens, characters, inventory,
// currencies, and transactions. The UE client is untrusted for those
// facts and never opens a database connection. The UE dedicated server
// is authoritative for movement, collisions, combat, cooldowns, and AI,
// and will call this API to load and commit character state.
//
// Inside this process the code is also three layers:
//
//	transport     HTTP handlers (internal/transport, module handler.go)
//	application   module services (service.go) — rules and commits
//	persistence   repositories plus PostgreSQL and Redis
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tenebris.dev/backend/internal/auth"
	"tenebris.dev/backend/internal/character"
	"tenebris.dev/backend/internal/config"
	"tenebris.dev/backend/internal/platform/postgres"
	"tenebris.dev/backend/internal/platform/redis"
	"tenebris.dev/backend/internal/transport/httpapi"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()

	rdb, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer rdb.Close()

	if err := postgres.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		return
	}

	tokenSvc := auth.NewTokenService(redis.NewJoinTokens(rdb))
	lockSvc := character.NewLockService(redis.NewSessionLocks(rdb), tokenSvc)
	snapSvc := character.NewSnapshotService(postgres.NewSnapshots(pool), lockSvc)

	mux := http.NewServeMux()
	httpapi.RegisterHealth(mux, pool, rdb)
	auth.Register(mux, tokenSvc)
	character.Register(mux, lockSvc, snapSvc)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}
}
