package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
	"unicode"
)

const joinTokenTTL = 15 * time.Minute

var (
	// ErrJoinTokenInvalid means the token is unknown or expired.
	ErrJoinTokenInvalid = errors.New("join token invalid")
	// ErrJoinTokenMismatch means the token was issued for another character.
	ErrJoinTokenMismatch = errors.New("join token mismatch")
	// ErrInvalidRequest means account_id or character_id is not acceptable.
	ErrInvalidRequest = errors.New("invalid request")
)

// TokenStore is the Redis port for short-lived join tokens.
// Accounts stay in PostgreSQL and are not written here.
type TokenStore interface {
	SaveJoinToken(ctx context.Context, token JoinToken) error
	FindJoinToken(ctx context.Context, token string) (JoinToken, error)
}

// TokenService issues and checks join tokens. Login is a later milestone.
type TokenService struct {
	store TokenStore
	now   func() time.Time
}

// NewTokenService builds the join-token application service.
func NewTokenService(store TokenStore) *TokenService {
	return &TokenService{store: store, now: time.Now}
}

// Issue creates a token bound to one account and one character.
func (s *TokenService) Issue(ctx context.Context, accountID, characterID string) (JoinToken, error) {
	if !validOpaqueID(accountID, 64) || !validOpaqueID(characterID, 64) {
		return JoinToken{}, ErrInvalidRequest
	}
	raw, err := randomToken()
	if err != nil {
		return JoinToken{}, err
	}
	token := JoinToken{
		Token:       raw,
		AccountID:   accountID,
		CharacterID: characterID,
		ExpiresAt:   s.now().Add(joinTokenTTL),
	}
	if err := s.store.SaveJoinToken(ctx, token); err != nil {
		return JoinToken{}, err
	}
	return token, nil
}

// VerifyJoinToken checks the token and returns the account it names.
// characterID must be the character on the token.
func (s *TokenService) VerifyJoinToken(ctx context.Context, token, characterID string) (string, error) {
	if token == "" || !validOpaqueID(characterID, 64) {
		return "", ErrJoinTokenInvalid
	}
	found, err := s.store.FindJoinToken(ctx, token)
	if err != nil {
		if errors.Is(err, ErrJoinTokenInvalid) {
			return "", ErrJoinTokenInvalid
		}
		return "", err
	}
	if !found.ExpiresAt.After(s.now()) {
		return "", ErrJoinTokenInvalid
	}
	if found.CharacterID != characterID {
		return "", ErrJoinTokenMismatch
	}
	return found.AccountID, nil
}

// HashJoinToken is the SHA-256 hex digest stored on the session lock.
func HashJoinToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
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
