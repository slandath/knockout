package models

import (
	"time"

	"uuid"
)

type Seeding struct {
	ID           uuid.UUID `json:"id"`
	TournamentID uuid.UUID `json:"tournament_id"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Seed struct {
	ID        uuid.UUID `json:"id"`
	SeedingID uuid.UUID `json:"seeding_id"`
	EntrantID uuid.UUID `json:"entrant_id"`
	Number    int       `json:"number"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
