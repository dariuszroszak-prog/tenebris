package auth

import "context"

// Repository is the persistence port for accounts and join tokens.
//
// The implementation will use PostgreSQL for accounts and Redis for
// short-lived tokens. It is not written yet. No UE type implements this port.
type Repository interface {
	FindAccountByLogin(ctx context.Context, login string) (Account, error)
	SaveJoinToken(ctx context.Context, token JoinToken) error
	FindJoinToken(ctx context.Context, token string) (JoinToken, error)
}
