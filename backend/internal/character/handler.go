package character

import "net/http"

// Register reserves the character HTTP surface on the backend.
//
// No routes are served yet. Loads and saves will be called by the UE
// dedicated server. The UE client does not write inventory, gold, XP, or stats.
//
// Planned surface:
//
//	POST /v1/characters/{id}/session   acquire the single active session lock
//	GET  /v1/characters/{id}           load the authoritative snapshot
//	POST /v1/characters/{id}/saves     auto-save or logout save (idempotency key required)
//	POST /v1/characters/{id}/session/release
func Register(mux *http.ServeMux) {
	// Wiring point only. Handlers land here with the character-save milestone.
	_ = mux
}
