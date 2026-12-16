// Package character is the application layer for persistent character state.
//
// The dedicated server resolves movement and combat. This package commits the
// outcome: level, XP, stats, inventory, currency, and loot. Critical writes
// use an idempotency key and a database transaction.
//
// One active session lock per character blocks a second live session. That lock
// is the duplication guard. Logout save releases it.
package character
