package character

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Register exposes the session lock.
//
// Contract routes, one character per path:
//
//	POST /v1/characters/{character_id}/session
//	POST /v1/characters/{character_id}/session/heartbeat
//	POST /v1/characters/{character_id}/session/release
//
// The same operations are also mounted at:
//
//	POST /api/v1/sessions/lock
//	POST /api/v1/sessions/heartbeat
//	POST /api/v1/sessions/release
//
// Snapshot routes:
//
//	POST /v1/characters
//	GET  /v1/characters/{character_id}
//	POST /v1/characters/{character_id}/saves
//
// The same snapshot operations are also mounted under /api/v1/characters.
// The UE client does not call these routes.
func Register(mux *http.ServeMux, locks *LockService, snaps *SnapshotService) {
	h := &lockHandler{svc: locks}
	mux.HandleFunc("POST /v1/characters/{character_id}/session", h.acquire)
	mux.HandleFunc("POST /v1/characters/{character_id}/session/heartbeat", h.heartbeat)
	mux.HandleFunc("POST /v1/characters/{character_id}/session/release", h.release)
	mux.HandleFunc("POST /api/v1/sessions/lock", h.acquire)
	mux.HandleFunc("POST /api/v1/sessions/heartbeat", h.heartbeat)
	mux.HandleFunc("POST /api/v1/sessions/release", h.release)
	registerSnapshots(mux, snaps)
}

type lockHandler struct {
	svc *LockService
}

type ownerRequest struct {
	CharacterID string `json:"character_id"`
	ServerID    string `json:"server_id"`
	SessionID   string `json:"session_id"`
	Fence       int64  `json:"fence"`
	JoinToken   string `json:"join_token"`
}

func (h *lockHandler) acquire(w http.ResponseWriter, r *http.Request) {
	var body ownerRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	characterID, ok := characterIDFrom(r, body.CharacterID)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	view, err := h.svc.Acquire(r.Context(), characterID, body.ServerID, body.JoinToken)
	if err != nil {
		writeLockErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lockResponse{
		CharacterID:              view.CharacterID,
		SessionID:                view.SessionID,
		ServerID:                 view.ServerID,
		AccountID:                view.AccountID,
		Fence:                    view.Fence,
		TTLSeconds:               int(LockTTL.Seconds()),
		HeartbeatIntervalSeconds: int(HeartbeatInterval.Seconds()),
		Renewed:                  view.Renewed,
	})
}

func (h *lockHandler) heartbeat(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerFrom(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Heartbeat(r.Context(), owner)
	if err != nil {
		writeLockErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lockResponse{
		CharacterID:              view.CharacterID,
		SessionID:                view.SessionID,
		ServerID:                 view.ServerID,
		AccountID:                view.AccountID,
		Fence:                    view.Fence,
		TTLSeconds:               int(LockTTL.Seconds()),
		HeartbeatIntervalSeconds: int(HeartbeatInterval.Seconds()),
	})
}

func (h *lockHandler) release(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerFrom(w, r)
	if !ok {
		return
	}
	alreadyAbsent, err := h.svc.Release(r.Context(), owner)
	if err != nil {
		writeLockErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, releaseResponse{Released: true, AlreadyAbsent: alreadyAbsent})
}

type releaseResponse struct {
	Released      bool `json:"released"`
	AlreadyAbsent bool `json:"already_absent,omitempty"`
}

func ownerFrom(w http.ResponseWriter, r *http.Request) (Owner, bool) {
	var body ownerRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return Owner{}, false
	}
	characterID, ok := characterIDFrom(r, body.CharacterID)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return Owner{}, false
	}
	return Owner{
		CharacterID: characterID,
		SessionID:   body.SessionID,
		ServerID:    body.ServerID,
		Fence:       body.Fence,
	}, true
}

func characterIDFrom(r *http.Request, bodyID string) (string, bool) {
	pathID := r.PathValue("character_id")
	switch {
	case pathID == "" && bodyID != "":
		return bodyID, true
	case pathID != "" && (bodyID == "" || bodyID == pathID):
		return pathID, true
	default:
		return "", false
	}
}

type lockResponse struct {
	CharacterID              string `json:"character_id"`
	SessionID                string `json:"session_id"`
	ServerID                 string `json:"server_id"`
	AccountID                string `json:"account_id"`
	Fence                    int64  `json:"fence"`
	TTLSeconds               int    `json:"ttl_seconds"`
	HeartbeatIntervalSeconds int    `json:"heartbeat_interval_seconds"`
	Renewed                  bool   `json:"renewed,omitempty"`
}

func writeLockErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		writeError(w, http.StatusBadRequest, "invalid_request", "")
	case errors.Is(err, ErrJoinTokenInvalid):
		writeError(w, http.StatusUnauthorized, "join_token_invalid", "")
	case errors.Is(err, ErrJoinTokenMismatch):
		writeError(w, http.StatusForbidden, "join_token_mismatch", "")
	default:
		var conflict *LockConflict
		if errors.As(err, &conflict) {
			status := http.StatusConflict
			if conflict.Code == "session_lock_expired" {
				status = http.StatusGone
			}
			writeError(w, status, conflict.Code, conflict.HolderServerID)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeError(w http.ResponseWriter, status int, code, serverID string) {
	body := map[string]string{"code": code}
	if serverID != "" {
		body["server_id"] = serverID
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
