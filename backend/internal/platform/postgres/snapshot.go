package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"tenebris.dev/backend/internal/character"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Snapshots is the PostgreSQL repository for character snapshots.
type Snapshots struct {
	pool *pgxpool.Pool
}

// NewSnapshots binds the repository to the process pool.
func NewSnapshots(pool *pgxpool.Pool) *Snapshots {
	return &Snapshots{pool: pool}
}

var _ character.SnapshotStore = (*Snapshots)(nil)

// Create inserts revision 1. A second insert for the same character_id conflicts.
func (s *Snapshots) Create(ctx context.Context, doc character.SnapshotDoc) error {
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO character_snapshot (
			character_id, account_id, snapshot_version, world_id, document
		) VALUES ($1, $2, $3, $4, $5::jsonb)`,
		doc.CharacterID, doc.AccountID, doc.SnapshotVersion, doc.WorldID, body)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return character.ErrCharacterExists
		}
		return err
	}
	return nil
}

// Load reads the current snapshot. The columns win if the document disagrees.
func (s *Snapshots) Load(ctx context.Context, characterID string) (character.SnapshotDoc, error) {
	var (
		account string
		version int64
		world   string
		body    []byte
	)
	err := s.pool.QueryRow(ctx, `
		SELECT account_id, snapshot_version, world_id, document
		FROM character_snapshot
		WHERE character_id = $1`, characterID).Scan(&account, &version, &world, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return character.SnapshotDoc{}, character.ErrNotFound
	}
	if err != nil {
		return character.SnapshotDoc{}, err
	}
	return decodeSnapshot(characterID, account, version, world, body)
}

// Save commits the snapshot and the idempotency row in one transaction.
func (s *Snapshots) Save(ctx context.Context, in character.SaveCall, confirm func(context.Context) error) ([]byte, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	inserted, err := insertIdempotency(ctx, tx, in)
	if err != nil {
		return nil, false, err
	}
	if !inserted {
		hash, status, response, err := lockIdempotency(ctx, tx, in.CharacterID, in.Key)
		if err != nil {
			return nil, false, err
		}
		if hash != in.PayloadHash {
			return nil, false, character.ErrIdempotencyMismatch
		}
		switch status {
		case "completed":
			return []byte(response), true, nil
		case "in_progress":
			return nil, false, character.ErrIdempotencyInProgress
		default:
			return nil, false, fmt.Errorf("idempotency status %q", status)
		}
	}

	if err := confirm(ctx); err != nil {
		return nil, false, err
	}
	stored, err := loadSnapshotTx(ctx, tx, in.CharacterID)
	if err != nil {
		return nil, false, err
	}
	next, response, err := in.Apply(stored)
	if err != nil {
		return nil, false, err
	}
	if next.SnapshotVersion != stored.SnapshotVersion+1 {
		return nil, false, fmt.Errorf("snapshot version step")
	}
	body, err := json.Marshal(next)
	if err != nil {
		return nil, false, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE character_snapshot
		SET account_id = $2,
			snapshot_version = $3,
			world_id = $4,
			document = $5::jsonb,
			updated_at = now()
		WHERE character_id = $1 AND snapshot_version = $6`,
		in.CharacterID, next.AccountID, next.SnapshotVersion, next.WorldID, body, stored.SnapshotVersion)
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() != 1 {
		return nil, false, character.ErrVersionConflict
	}
	tag, err = tx.Exec(ctx, `
		UPDATE character_idempotency
		SET status = 'completed', response_body = $3, updated_at = now()
		WHERE character_id = $1 AND idempotency_key = $2 AND status = 'in_progress'`,
		in.CharacterID, in.Key, string(response))
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() != 1 {
		return nil, false, fmt.Errorf("idempotency completion")
	}
	if err := confirm(ctx); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return response, false, nil
}

func insertIdempotency(ctx context.Context, tx pgx.Tx, in character.SaveCall) (bool, error) {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO character_idempotency (character_id, idempotency_key, payload_hash, status)
		VALUES ($1, $2, $3, 'in_progress')
		ON CONFLICT (character_id, idempotency_key) DO NOTHING
		RETURNING character_id`,
		in.CharacterID, in.Key, in.PayloadHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func lockIdempotency(ctx context.Context, tx pgx.Tx, characterID, key string) (string, string, string, error) {
	var hash, status, response string
	var body *string
	err := tx.QueryRow(ctx, `
		SELECT payload_hash, status, response_body
		FROM character_idempotency
		WHERE character_id = $1 AND idempotency_key = $2
		FOR UPDATE`, characterID, key).Scan(&hash, &status, &body)
	if err != nil {
		return "", "", "", err
	}
	if body != nil {
		response = *body
	}
	return hash, status, response, nil
}

func loadSnapshotTx(ctx context.Context, tx pgx.Tx, characterID string) (character.SnapshotDoc, error) {
	var (
		account string
		version int64
		world   string
		body    []byte
	)
	err := tx.QueryRow(ctx, `
		SELECT account_id, snapshot_version, world_id, document
		FROM character_snapshot
		WHERE character_id = $1
		FOR UPDATE`, characterID).Scan(&account, &version, &world, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return character.SnapshotDoc{}, character.ErrNotFound
	}
	if err != nil {
		return character.SnapshotDoc{}, err
	}
	return decodeSnapshot(characterID, account, version, world, body)
}

func decodeSnapshot(characterID, account string, version int64, world string, body []byte) (character.SnapshotDoc, error) {
	var doc character.SnapshotDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return character.SnapshotDoc{}, fmt.Errorf("snapshot document: %w", err)
	}
	if doc.CharacterID != characterID || doc.AccountID != account || doc.SnapshotVersion != version || doc.WorldID != world {
		return character.SnapshotDoc{}, fmt.Errorf("snapshot row diverged for %s", characterID)
	}
	return doc, nil
}
