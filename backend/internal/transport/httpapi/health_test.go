package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func TestHealthHandler(t *testing.T) {
	tests := []struct {
		name       string
		pgErr      error
		redisErr   error
		wantStatus int
		wantBody   healthResponse
	}{
		{
			name:       "ok when both dependencies respond",
			wantStatus: http.StatusOK,
			wantBody:   healthResponse{Status: "OK", Postgres: "OK", Redis: "OK"},
		},
		{
			name:       "unavailable when postgres fails",
			pgErr:      errors.New("pg down"),
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   healthResponse{Status: "UNAVAILABLE", Postgres: "ERROR", Redis: "OK"},
		},
		{
			name:       "unavailable when redis fails",
			redisErr:   errors.New("redis down"),
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   healthResponse{Status: "UNAVAILABLE", Postgres: "OK", Redis: "ERROR"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := &healthHandler{
				postgres: stubPinger{err: tc.pgErr},
				redis:    stubPinger{err: tc.redisErr},
			}

			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			rec := httptest.NewRecorder()
			h.serve(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.wantStatus, rec.Code, rec.Body.String())
			}

			var got healthResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			if got != tc.wantBody {
				t.Fatalf("expected body %+v, got %+v", tc.wantBody, got)
			}
		})
	}
}