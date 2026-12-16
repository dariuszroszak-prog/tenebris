package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// Register exposes join-token issue. Login and dedicated-server verify routes
// stay unregistered until that milestone.
//
//	POST /v1/auth/join-tokens
//
// The UE client does not receive database credentials. The dedicated server
// presents the issued token when it acquires a character session lock.
func Register(mux *http.ServeMux, tokens *TokenService) {
	h := &tokenHandler{svc: tokens}
	mux.HandleFunc("POST /v1/auth/join-tokens", h.issue)
}

type tokenHandler struct {
	svc *TokenService
}

func (h *tokenHandler) issue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID   string `json:"account_id"`
		CharacterID string `json:"character_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_request"})
		return
	}
	token, err := h.svc.Issue(r.Context(), body.AccountID, body.CharacterID)
	if err != nil {
		if errors.Is(err, ErrInvalidRequest) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_request"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "internal"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"token":        token.Token,
		"account_id":   token.AccountID,
		"character_id": token.CharacterID,
		"expires_at":   token.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
