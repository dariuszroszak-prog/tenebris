package character

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
)

func registerSnapshots(mux *http.ServeMux, snaps *SnapshotService) {
	h := &snapshotHandler{svc: snaps}
	mux.HandleFunc("POST /v1/characters", h.create)
	mux.HandleFunc("GET /v1/characters/{character_id}", h.load)
	mux.HandleFunc("POST /v1/characters/{character_id}/saves", h.save)
	mux.HandleFunc("POST /api/v1/characters", h.create)
	mux.HandleFunc("GET /api/v1/characters/{character_id}", h.load)
	mux.HandleFunc("POST /api/v1/characters/{character_id}/saves", h.save)
}

type snapshotHandler struct {
	svc *SnapshotService
}

func (h *snapshotHandler) create(w http.ResponseWriter, r *http.Request) {
	var doc SnapshotDoc
	if err := decodeBody(w, r, &doc); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	created, err := h.svc.Create(r.Context(), doc)
	if err != nil {
		writeSnapshotErr(w, err)
		return
	}
	body, err := marshalJSON(created)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	writeRawJSON(w, http.StatusCreated, body)
}

func (h *snapshotHandler) load(w http.ResponseWriter, r *http.Request) {
	owner, err := ownerFromHeaders(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	doc, err := h.svc.Load(r.Context(), owner)
	if err != nil {
		writeSnapshotErr(w, err)
		return
	}
	body, err := marshalJSON(doc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	writeRawJSON(w, http.StatusOK, body)
}

type saveBody struct {
	Operation           string       `json:"operation"`
	SessionID           string       `json:"session_id"`
	ServerID            string       `json:"server_id"`
	Fence               int64        `json:"fence"`
	BaseSnapshotVersion int64        `json:"base_snapshot_version"`
	Snapshot            *SnapshotDoc `json:"snapshot"`
	Grant               *Grant       `json:"grant"`
}

func (h *snapshotHandler) save(w http.ResponseWriter, r *http.Request) {
	var body saveBody
	if err := decodeBody(w, r, &body); err != nil || body.Snapshot == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	characterID := r.PathValue("character_id")
	if characterID == "" || body.Snapshot.CharacterID != characterID {
		writeError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	response, err := h.svc.Save(r.Context(), SaveInput{
		CharacterID: characterID,
		Operation:   body.Operation,
		SessionID:   body.SessionID,
		ServerID:    body.ServerID,
		Fence:       body.Fence,
		BaseVersion: body.BaseSnapshotVersion,
		Snapshot:    *body.Snapshot,
		Grant:       body.Grant,
		Key:         r.Header.Get("Idempotency-Key"),
	})
	if err != nil {
		writeSnapshotErr(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, response)
}

func ownerFromHeaders(r *http.Request) (Owner, error) {
	fence, err := strconv.ParseInt(r.Header.Get("X-Fence"), 10, 64)
	if err != nil {
		return Owner{}, ErrInvalidRequest
	}
	return Owner{
		CharacterID: r.PathValue("character_id"),
		SessionID:   r.Header.Get("X-Session-Id"),
		ServerID:    r.Header.Get("X-Server-Id"),
		Fence:       fence,
	}, nil
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing json")
	}
	return nil
}

func writeSnapshotErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		writeError(w, http.StatusBadRequest, "invalid_request", "")
	case errors.Is(err, ErrInvalidSnapshot):
		log.Printf("snapshot rejected: %v", err)
		writeError(w, http.StatusBadRequest, "invalid_snapshot", "")
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "snapshot_not_found", "")
	case errors.Is(err, ErrCharacterExists):
		writeError(w, http.StatusConflict, "character_exists", "")
	case errors.Is(err, ErrVersionConflict):
		writeError(w, http.StatusConflict, "snapshot_version_conflict", "")
	case errors.Is(err, ErrIdempotencyMismatch):
		writeError(w, http.StatusConflict, "idempotency_mismatch", "")
	case errors.Is(err, ErrIdempotencyInProgress):
		writeError(w, http.StatusConflict, "idempotency_in_progress", "")
	default:
		writeLockErr(w, err)
	}
}

func writeRawJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
	if len(body) == 0 || body[len(body)-1] != '\n' {
		_, _ = w.Write([]byte("\n"))
	}
}
