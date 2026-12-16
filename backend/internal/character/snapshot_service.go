package character

import (
	"context"
	"fmt"
)

// SnapshotService loads and commits authoritative character snapshots.
// Combat stays on the dedicated server. This service checks the Redis session
// lock, then commits the snapshot and the idempotency row in PostgreSQL.
type SnapshotService struct {
	store SnapshotStore
	locks *LockService
}

// NewSnapshotService builds the snapshot application service.
func NewSnapshotService(store SnapshotStore, locks *LockService) *SnapshotService {
	return &SnapshotService{store: store, locks: locks}
}

// Create stores the first revision. Instance ids and snapshot_version are assigned here.
func (s *SnapshotService) Create(ctx context.Context, doc SnapshotDoc) (SnapshotDoc, error) {
	prepared, err := prepareCreate(doc)
	if err != nil {
		return SnapshotDoc{}, err
	}
	if err := s.store.Create(ctx, prepared); err != nil {
		return SnapshotDoc{}, err
	}
	return prepared, nil
}

// Load returns the current snapshot for the lock owner and refreshes the lock TTL.
func (s *SnapshotService) Load(ctx context.Context, owner Owner) (SnapshotDoc, error) {
	if err := validateOwner(owner); err != nil {
		return SnapshotDoc{}, err
	}
	view, err := s.locks.Heartbeat(ctx, owner)
	if err != nil {
		return SnapshotDoc{}, err
	}
	doc, err := s.store.Load(ctx, owner.CharacterID)
	if err != nil {
		return SnapshotDoc{}, err
	}
	if doc.AccountID != view.AccountID {
		return SnapshotDoc{}, &LockConflict{Code: "session_lock_mismatch", HolderServerID: view.ServerID}
	}
	return doc, nil
}

// SaveInput is one dedicated-server save.
type SaveInput struct {
	CharacterID string
	Operation   string
	SessionID   string
	ServerID    string
	Fence       int64
	BaseVersion int64
	Snapshot    SnapshotDoc
	Grant       *Grant
	Key         string
}

// Save commits one idempotent mutation. A completed key with the same payload
// returns the stored body and does not write the snapshot again.
func (s *SnapshotService) Save(ctx context.Context, in SaveInput) ([]byte, error) {
	owner := Owner{CharacterID: in.CharacterID, SessionID: in.SessionID, ServerID: in.ServerID, Fence: in.Fence}
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	if !validUUID(in.Key) || in.BaseVersion < 1 {
		return nil, ErrInvalidRequest
	}
	if in.Operation != "auto_save" && in.Operation != "logout_save" && in.Operation != "loot" {
		return nil, ErrInvalidRequest
	}
	if in.Snapshot.CharacterID != in.CharacterID {
		return nil, ErrInvalidRequest
	}
	var grant *Grant
	if in.Operation == "loot" {
		if in.Grant == nil {
			return nil, reject("grant")
		}
		grant = in.Grant
	}
	hash, err := payloadHash(in.Operation, in.CharacterID, in.SessionID, in.BaseVersion, in.Snapshot, grant)
	if err != nil {
		return nil, err
	}

	var lockAccount string
	confirm := func(ctx context.Context) error {
		view, err := s.locks.Heartbeat(ctx, owner)
		if err != nil {
			return err
		}
		lockAccount = view.AccountID
		return nil
	}
	response, _, err := s.store.Save(ctx, SaveCall{
		CharacterID: in.CharacterID,
		Key:         in.Key,
		PayloadHash: hash,
		Apply: func(stored SnapshotDoc) (SnapshotDoc, []byte, error) {
			if lockAccount == "" || stored.AccountID != lockAccount {
				return SnapshotDoc{}, nil, &LockConflict{Code: "session_lock_mismatch"}
			}
			if stored.SnapshotVersion != in.BaseVersion {
				return SnapshotDoc{}, nil, ErrVersionConflict
			}
			next, err := buildNext(stored, in.Operation, in.BaseVersion, in.Snapshot, grant)
			if err != nil {
				return SnapshotDoc{}, nil, err
			}
			body, err := saveResponseBytes(in.CharacterID, in.Operation, next)
			if err != nil {
				return SnapshotDoc{}, nil, err
			}
			return next, body, nil
		},
	}, confirm)
	if err != nil {
		return nil, err
	}
	if in.Operation == "logout_save" {
		_, _ = s.locks.Release(ctx, owner)
	}
	return response, nil
}

func saveResponseBytes(characterID, operation string, doc SnapshotDoc) ([]byte, error) {
	body, err := marshalJSON(struct {
		CharacterID     string      `json:"character_id"`
		SnapshotVersion int64       `json:"snapshot_version"`
		Operation       string      `json:"operation"`
		Snapshot        SnapshotDoc `json:"snapshot"`
	}{
		CharacterID:     characterID,
		SnapshotVersion: doc.SnapshotVersion,
		Operation:       operation,
		Snapshot:        doc,
	})
	if err != nil {
		return nil, fmt.Errorf("save response: %w", err)
	}
	return body, nil
}
