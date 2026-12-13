package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
)

type pinger interface {
	Ping(ctx context.Context) error
}

type poolPinger struct {
	pool *pgxpool.Pool
}

func (p poolPinger) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

type redisPinger struct {
	client *goredis.Client
}

func (r redisPinger) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

type healthResponse struct {
	Status   string `json:"status"`
	Postgres string `json:"postgres"`
	Redis    string `json:"redis"`
}

// RegisterHealth exposes GET /health.
// status is OK only when both PostgreSQL and Redis answer a ping.
func RegisterHealth(mux *http.ServeMux, pool *pgxpool.Pool, client *goredis.Client) {
	h := &healthHandler{
		postgres: poolPinger{pool: pool},
		redis:    redisPinger{client: client},
	}
	mux.HandleFunc("GET /health", h.serve)
}

type healthHandler struct {
	postgres pinger
	redis    pinger
}

func (h *healthHandler) serve(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	body := healthResponse{Status: "OK", Postgres: "OK", Redis: "OK"}
	if err := h.postgres.Ping(ctx); err != nil {
		body.Postgres = "ERROR"
		body.Status = "UNAVAILABLE"
	}
	if err := h.redis.Ping(ctx); err != nil {
		body.Redis = "ERROR"
		body.Status = "UNAVAILABLE"
	}

	w.Header().Set("Content-Type", "application/json")
	if body.Status != "OK" {
		w.WriteHeader(http.StatusServiceUnavailable)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	_ = json.NewEncoder(w).Encode(body)
}
