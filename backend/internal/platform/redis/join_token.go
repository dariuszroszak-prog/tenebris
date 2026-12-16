package redis

import (
	"context"
	"strconv"
	"time"

	"tenebris.dev/backend/internal/auth"

	goredis "github.com/redis/go-redis/v9"
)

// JoinTokens stores short-lived join tokens in Redis.
type JoinTokens struct {
	client *goredis.Client
}

// NewJoinTokens binds the token store to the process Redis client.
func NewJoinTokens(client *goredis.Client) *JoinTokens {
	return &JoinTokens{client: client}
}

var _ auth.TokenStore = (*JoinTokens)(nil)

func joinTokenKey(token string) string {
	return "auth:join-token:" + auth.HashJoinToken(token)
}

// SaveJoinToken writes the token hash. The raw token is not stored.
func (s *JoinTokens) SaveJoinToken(ctx context.Context, token auth.JoinToken) error {
	key := joinTokenKey(token.Token)
	ttl := time.Until(token.ExpiresAt)
	if ttl <= 0 {
		return auth.ErrJoinTokenInvalid
	}
	_, err := s.client.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.HSet(ctx, key,
			"account_id", token.AccountID,
			"character_id", token.CharacterID,
			"expires_at", strconv.FormatInt(token.ExpiresAt.UnixMilli(), 10),
		)
		pipe.PExpire(ctx, key, ttl)
		return nil
	})
	return err
}

// FindJoinToken loads a token by its raw value. A missing key is an invalid token.
func (s *JoinTokens) FindJoinToken(ctx context.Context, token string) (auth.JoinToken, error) {
	fields, err := s.client.HGetAll(ctx, joinTokenKey(token)).Result()
	if err != nil {
		return auth.JoinToken{}, err
	}
	if len(fields) == 0 {
		return auth.JoinToken{}, auth.ErrJoinTokenInvalid
	}
	expiresMS, err := strconv.ParseInt(fields["expires_at"], 10, 64)
	if err != nil {
		return auth.JoinToken{}, err
	}
	return auth.JoinToken{
		Token:       token,
		AccountID:   fields["account_id"],
		CharacterID: fields["character_id"],
		ExpiresAt:   time.UnixMilli(expiresMS),
	}, nil
}
