package auth

import "net/http"

// Register reserves the auth HTTP surface on the backend.
//
// No routes are served yet. When this module is built, the UE dedicated
// server will call it. The UE client will not receive database credentials.
//
// Planned surface:
//
//	POST /v1/auth/login              issue a login session
//	POST /v1/auth/join-tokens        issue a join token for one character
//	POST /v1/auth/join-tokens/verify dedicated server checks the token before spawn
func Register(mux *http.ServeMux) {
	// Wiring point only. Handlers land here with the auth milestone.
	_ = mux
}
