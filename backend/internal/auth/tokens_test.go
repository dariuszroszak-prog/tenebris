package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"
)

type memoryTokenStore struct {
	tokens map[string]JoinToken
}

func (m *memoryTokenStore) SaveJoinToken(_ context.Context, token JoinToken) error {
	if m.tokens == nil {
		m.tokens = make(map[string]JoinToken)
	}
	m.tokens[token.Token] = token
	return nil
}

func (m *memoryTokenStore) FindJoinToken(_ context.Context, token string) (JoinToken, error) {
	found, ok := m.tokens[token]
	if !ok {
		return JoinToken{}, ErrJoinTokenInvalid
	}
	return found, nil
}

func TestTokenServiceIssueAndVerify(t *testing.T) {
	ctx := context.Background()
	store := &memoryTokenStore{}
	now := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)

	svc := NewTokenService(store)
	svc.now = func() time.Time { return now }

	issued, err := svc.Issue(ctx, "acc_01", "chr_01")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if issued.Token == "" {
		t.Fatal("expected non-empty token")
	}
	if !issued.ExpiresAt.Equal(now.Add(joinTokenTTL)) {
		t.Fatalf("expected expiry %v, got %v", now.Add(joinTokenTTL), issued.ExpiresAt)
	}

	accountID, err := svc.VerifyJoinToken(ctx, issued.Token, "chr_01")
	if err != nil {
		t.Fatalf("VerifyJoinToken failed: %v", err)
	}
	if accountID != "acc_01" {
		t.Fatalf("expected account_id acc_01, got %q", accountID)
	}

	_, err = svc.VerifyJoinToken(ctx, issued.Token, "chr_02")
	if !errors.Is(err, ErrJoinTokenMismatch) {
		t.Fatalf("expected ErrJoinTokenMismatch, got %v", err)
	}

	now = now.Add(joinTokenTTL + time.Second)
	_, err = svc.VerifyJoinToken(ctx, issued.Token, "chr_01")
	if !errors.Is(err, ErrJoinTokenInvalid) {
		t.Fatalf("expected ErrJoinTokenInvalid for expired token, got %v", err)
	}
}

func TestTokenServiceIssueInvalidIDs(t *testing.T) {
	ctx := context.Background()
	svc := NewTokenService(&memoryTokenStore{})

	for _, tc := range []struct {
		accountID string
		charID    string
	}{
		{"", "chr_01"},
		{"acc_01", ""},
		{"acc/bad", "chr_01"},
		{"acc_01", "chr space"},
	} {
		if _, err := svc.Issue(ctx, tc.accountID, tc.charID); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("Issue(%q, %q) expected ErrInvalidRequest, got %v", tc.accountID, tc.charID, err)
		}
	}
}

func TestHashJoinToken(t *testing.T) {
	raw := "sample-join-token"
	sum := sha256.Sum256([]byte(raw))
	want := hex.EncodeToString(sum[:])

	if got := HashJoinToken(raw); got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
}