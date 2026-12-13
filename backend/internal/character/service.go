// Package character is the application layer for persistent character state.
//
// The dedicated server resolves movement and combat. This package commits the
// outcome: level, XP, stats, inventory, currency, and loot. Critical writes
// (loot, trades, crafting, zone transfer, auto-save, logout save) will require
// an idempotency key and a database transaction.
//
// One active session lock per character blocks a second live session. That lock
// is the duplication guard. Logout save releases it.
package character

// Stats are the primary attributes. Secondary combat numbers are derived on
// the dedicated server from class, level, equipment, and specialization.
type Stats struct {
	STR int
	DEX int
	INT int
	WIS int
	VIT int
}

// Snapshot is the authoritative character record loaded when a join token is accepted.
// The vertical slice uses one zone and levels 1–5. The shape still matches the
// long-term record: race does not lock class, alignment does not flip freely.
type Snapshot struct {
	ID        string
	AccountID string
	Name      string
	Race      string // Human, Elf, Orc, Forged
	Alignment string // Light, Miasma
	ClassPath string // empty until awakening; slice prototype uses Guardian
	Level     int
	XP        int
	Stats     Stats
}

// Service will load snapshots, commit saves, and hold the session lock.
// It does not apply combat. Callers are the dedicated server, through HTTP.
type Service struct {
	repo Repository
}

// NewService builds the character application service. It has no routes yet.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}
