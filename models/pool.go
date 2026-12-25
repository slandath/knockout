package models

import (
	"time"

	"uuid"
)

type Pool struct {
	ID           uuid.UUID `json:"id"`
	TournamentID uuid.UUID `json:"tournament_id"`
	Enabled      bool      `json:"enabled"`
	LocksAt      time.Time `json:"locks_at"`
	TimeZone     string    `json:"time_zone"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type PoolRound struct {
	ID        uuid.UUID `json:"id"`
	PoolID    uuid.UUID `json:"pool_id"`
	RoundID   uuid.UUID `json:"round_id"`
	Points    int       `json:"points"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PoolEntry struct {
	ID        uuid.UUID  `json:"id"`
	PoolID    uuid.UUID  `json:"pool_id"`
	UserID    *uuid.UUID `json:"user_id"`
	Name      string     `json:"name"`
	TokenHash *string    `json:"-"`
	DeletedAt *time.Time `json:"deleted_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type Pick struct {
	ID          uuid.UUID `json:"id"`
	PoolEntryID uuid.UUID `json:"pool_entry_id"`
	MatchID     uuid.UUID `json:"match_id"`
	EntrantID   uuid.UUID `json:"entrant_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
