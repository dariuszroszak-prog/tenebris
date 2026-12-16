package character

import "context"

// SnapshotStore is the PostgreSQL port for character snapshots and idempotency rows.
// Save commits both rows in one transaction. The Redis session lock is not this port.
type SnapshotStore interface {
	Create(ctx context.Context, doc SnapshotDoc) error
	Load(ctx context.Context, characterID string) (SnapshotDoc, error)
	// Save inserts or replays the idempotency row, then updates the snapshot.
	// confirm runs before the mutation and again immediately before commit.
	// It is not called when a completed key is replayed.
	// response is the stored HTTP body. replayed is true when that body already existed.
	Save(ctx context.Context, in SaveCall, confirm func(context.Context) error) (response []byte, replayed bool, err error)
}

// SaveCall is one idempotent snapshot mutation.
type SaveCall struct {
	CharacterID string
	Key         string
	PayloadHash string
	Apply       func(stored SnapshotDoc) (next SnapshotDoc, response []byte, err error)
}
