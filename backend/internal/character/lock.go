package character

import (
	"context"
	"errors"
	"time"
)

const (
	// LockTTL is how long a lock lives after the last accepted acquire or heartbeat.
	LockTTL = 60 * time.Second
	// HeartbeatInterval is how often the owning dedicated server refreshes the lock.
	HeartbeatInterval = 20 * time.Second
)

var (
	// ErrInvalidRequest means the caller sent a field the contract does not accept.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrJoinTokenInvalid means the token is missing, unknown, or expired.
	ErrJoinTokenInvalid = errors.New("join token invalid")
	// ErrJoinTokenMismatch means the token belongs to another character.
	ErrJoinTokenMismatch = errors.New("join token mismatch")
	// ErrLockExpired means the lock key is missing. The fence counter may still exist.
	ErrLockExpired = errors.New("session lock expired")
	// ErrLockHeld means another session owns the live lock.
	ErrLockHeld = errors.New("session lock held")
	// ErrLockMismatch means the session matches but server_id or fence does not.
	ErrLockMismatch = errors.New("session lock mismatch")
)

// LockConflict is a refused lock operation. Code is the contract error code.
// HolderServerID is set when another owner holds the key. SessionID is never filled.
type LockConflict struct {
	Code           string
	HolderServerID string
}

func (e *LockConflict) Error() string { return e.Code }

// Lock is the live owner record for one character.
// JoinTokenHash stays inside the backend. HTTP responses omit it.
type Lock struct {
	CharacterID   string
	SessionID     string
	ServerID      string
	AccountID     string
	Fence         int64
	AcquiredAt    time.Time
	RenewedAt     time.Time
	JoinTokenHash string
}

// Owner is the dedicated server that claims the current term.
type Owner struct {
	CharacterID string
	SessionID   string
	ServerID    string
	Fence       int64
}

// JoinTokenChecker is the auth check that runs before a new lock term.
// The implementation reads the join token from the auth store.
type JoinTokenChecker interface {
	VerifyJoinToken(ctx context.Context, token, characterID string) (accountID string, err error)
}

// LockStore is the Redis port for the single character session lock.
type LockStore interface {
	Acquire(ctx context.Context, characterID, serverID, accountID, joinTokenHash, newSessionID string, now time.Time) (status string, lock Lock, holderServerID string, err error)
	Heartbeat(ctx context.Context, owner Owner, now time.Time) (lock Lock, holderServerID string, err error)
	Release(ctx context.Context, owner Owner) (alreadyAbsent bool, holderServerID string, err error)
	Get(ctx context.Context, characterID string) (Lock, error)
}
