package character

import "context"

// Save is one committed write of character state.
// IdempotencyKey makes a retried auto-save, logout save, loot grant, or
// transfer apply once. SessionID must be the lock held for that character.
type Save struct {
	CharacterID    string
	SessionID      string
	IdempotencyKey string
	Snapshot       Snapshot
	Logout         bool
}

// Repository is the persistence port for characters.
//
// PostgreSQL stores the snapshot and the idempotency record in one transaction.
// Redis stores the active session lock. Neither store is reachable from the UE client.
type Repository interface {
	Load(ctx context.Context, characterID string) (Snapshot, error)
	AcquireSession(ctx context.Context, characterID, sessionID string) error
	Commit(ctx context.Context, save Save) error
	ReleaseSession(ctx context.Context, characterID, sessionID string) error
}
