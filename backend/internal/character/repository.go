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

// Repository is the persistence port for character snapshots.
//
// PostgreSQL will store the snapshot and the idempotency record in one transaction.
// The live session lock is a separate Redis port: LockStore.
// Load and Commit stay unimplemented until the snapshot milestone.
// The UE client never opens either store.
type Repository interface {
	Load(ctx context.Context, characterID string) (Snapshot, error)
	Commit(ctx context.Context, save Save) error
}
