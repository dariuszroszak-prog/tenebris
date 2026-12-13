// Package auth is the application layer for accounts and login tokens.
//
// This backend is the authority for those records. A join token checked here
// is what allows the dedicated server to spawn a character. Prediction and
// combat results on the UE client do not create accounts or tokens.
package auth

import "time"

// Account is an authoritative player account. It is not a character.
type Account struct {
	ID    string
	Login string
}

// JoinToken is a short-lived credential the dedicated server verifies before spawn.
// One token names one account and one character. Holding a character session
// lock (see package character) blocks a second live session for that character.
type JoinToken struct {
	Token       string
	AccountID   string
	CharacterID string
	ExpiresAt   time.Time
}

// Service will validate credentials and issue tokens.
// Persistence goes through Repository. Redis may cache the live token;
// PostgreSQL remains the durable account store.
type Service struct {
	repo Repository
}

// NewService builds the auth application service. It has no routes yet.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}
