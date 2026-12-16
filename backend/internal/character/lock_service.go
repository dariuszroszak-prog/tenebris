package character

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"
	"unicode"

	"tenebris.dev/backend/internal/auth"
)

// LockService is the application layer for the Redis session lock.
// It checks the join token, then asks LockStore for the atomic Redis update.
// It does not write character snapshots.
type LockService struct {
	store  LockStore
	tokens JoinTokenChecker
	now    func() time.Time
}

// NewLockService builds the session-lock application service.
func NewLockService(store LockStore, tokens JoinTokenChecker) *LockService {
	return &LockService{store: store, tokens: tokens, now: time.Now}
}

// LockView is the owner record returned to the dedicated server.
type LockView struct {
	CharacterID string
	SessionID   string
	ServerID    string
	AccountID   string
	Fence       int64
	Renewed     bool
}

// Acquire creates the character lock, or refreshes it when the same join token
// and the same server already own it.
func (s *LockService) Acquire(ctx context.Context, characterID, serverID, joinToken string) (LockView, error) {
	if !validOpaqueID(characterID, 64) || !validOpaqueID(serverID, 128) || !validJoinToken(joinToken) {
		return LockView{}, ErrInvalidRequest
	}
	accountID, err := s.tokens.VerifyJoinToken(ctx, joinToken, characterID)
	if err != nil {
		return LockView{}, mapTokenErr(err)
	}
	if !validOpaqueID(accountID, 64) {
		return LockView{}, ErrJoinTokenInvalid
	}
	sessionID, err := newUUIDv4()
	if err != nil {
		return LockView{}, err
	}
	status, lock, holder, err := s.store.Acquire(ctx, characterID, serverID, accountID, auth.HashJoinToken(joinToken), sessionID, s.now())
	if err != nil {
		return LockView{}, err
	}
	switch status {
	case "acquired":
		return viewOf(lock, false), nil
	case "renewed":
		return viewOf(lock, true), nil
	case "mismatch":
		return LockView{}, &LockConflict{Code: "session_lock_mismatch", HolderServerID: holder}
	case "conflict":
		return LockView{}, &LockConflict{Code: "session_lock_held", HolderServerID: holder}
	default:
		return LockView{}, fmt.Errorf("lock acquire status %q", status)
	}
}

// Heartbeat extends the TTL when the caller is the current owner.
func (s *LockService) Heartbeat(ctx context.Context, owner Owner) (LockView, error) {
	if err := validateOwner(owner); err != nil {
		return LockView{}, err
	}
	lock, holder, err := s.store.Heartbeat(ctx, owner, s.now())
	if err != nil {
		return LockView{}, mapStoreErr(err, holder)
	}
	return viewOf(lock, false), nil
}

// Release drops the lock when the caller is the current owner.
// A second release by that same owner, after the key is already gone, succeeds.
func (s *LockService) Release(ctx context.Context, owner Owner) (alreadyAbsent bool, err error) {
	if err := validateOwner(owner); err != nil {
		return false, err
	}
	alreadyAbsent, holder, err := s.store.Release(ctx, owner)
	if err != nil {
		return false, mapStoreErr(err, holder)
	}
	return alreadyAbsent, nil
}

// Current reads the live lock for a later snapshot write. It does not refresh the TTL.
func (s *LockService) Current(ctx context.Context, characterID string) (Lock, error) {
	if !validOpaqueID(characterID, 64) {
		return Lock{}, ErrInvalidRequest
	}
	return s.store.Get(ctx, characterID)
}

func viewOf(lock Lock, renewed bool) LockView {
	return LockView{
		CharacterID: lock.CharacterID,
		SessionID:   lock.SessionID,
		ServerID:    lock.ServerID,
		AccountID:   lock.AccountID,
		Fence:       lock.Fence,
		Renewed:     renewed,
	}
}

func mapTokenErr(err error) error {
	switch {
	case errors.Is(err, auth.ErrJoinTokenMismatch):
		return ErrJoinTokenMismatch
	case errors.Is(err, auth.ErrJoinTokenInvalid):
		return ErrJoinTokenInvalid
	default:
		return err
	}
}

func mapStoreErr(err error, holder string) error {
	switch {
	case errors.Is(err, ErrLockExpired):
		return &LockConflict{Code: "session_lock_expired"}
	case errors.Is(err, ErrLockHeld):
		return &LockConflict{Code: "session_lock_held", HolderServerID: holder}
	case errors.Is(err, ErrLockMismatch):
		return &LockConflict{Code: "session_lock_mismatch", HolderServerID: holder}
	default:
		return err
	}
}

func validateOwner(owner Owner) error {
	if !validOpaqueID(owner.CharacterID, 64) || !validOpaqueID(owner.ServerID, 128) || !validUUID(owner.SessionID) || owner.Fence < 1 {
		return ErrInvalidRequest
	}
	return nil
}

func validOpaqueID(v string, max int) bool {
	if len(v) == 0 || len(v) > max {
		return false
	}
	for _, r := range v {
		if r > unicode.MaxASCII || !isIDChar(byte(r)) {
			return false
		}
	}
	return true
}

func isIDChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.'
}

func validUUID(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !isHex(c) {
				return false
			}
		}
	}
	return true
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func validJoinToken(v string) bool {
	if len(v) < 32 || len(v) > 256 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < 0x21 || v[i] > 0x7e {
			return false
		}
	}
	return true
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
