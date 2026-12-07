package models

import (
	"time"

	"uuid"
)

type TournamentStatus string

const (
	StatusSetup      TournamentStatus = "setup"
	StatusInProgress TournamentStatus = "in_progress"
	StatusCompleted  TournamentStatus = "completed"
)

type Tournament struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	DeletedAt   *time.Time `json:"deleted_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Rounds   []Round   `json:"rounds,omitzero" model:"has_many"`
	Entrants []Entrant `json:"entrants,omitzero" model:"has_many"`
}

type Round struct {
	ID           uuid.UUID `json:"id"`
	TournamentID uuid.UUID `json:"tournament_id"`
	Position     int       `json:"position"`
	Name         string    `json:"name"`
	Alias        *string   `json:"alias"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	Matches []Match `json:"matches,omitzero" model:"has_many"`
}

func (r *Round) DisplayName() string {
	if r.Alias != nil && *r.Alias != "" {
		return *r.Alias
	}
	return r.Name
}

type Match struct {
	ID           uuid.UUID  `json:"id"`
	TournamentID uuid.UUID  `json:"tournament_id"`
	RoundID      uuid.UUID  `json:"round_id"`
	Position     int        `json:"position"`
	NextMatchID  *uuid.UUID `json:"next_match_id"`
	NextSlot     *int       `json:"next_slot"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Slots  []Slot  `json:"slots,omitzero" model:"has_many"`
	Result *Result `json:"result,omitzero" model:"has_one"`
}

type Slot struct {
	ID            uuid.UUID  `json:"id"`
	MatchID       uuid.UUID  `json:"match_id"`
	Position      int        `json:"position"`
	EntrantID     *uuid.UUID `json:"entrant_id"`
	SourceMatchID *uuid.UUID `json:"source_match_id"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Entrant *Entrant `json:"entrant,omitzero" model:"belongs_to"`
}

type Entrant struct {
	ID           uuid.UUID `json:"id"`
	TournamentID uuid.UUID `json:"tournament_id"`
	Name         string    `json:"name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Result struct {
	ID              uuid.UUID  `json:"id"`
	MatchID         uuid.UUID  `json:"match_id"`
	WinnerEntrantID uuid.UUID  `json:"winner_entrant_id"`
	Score           *string    `json:"score"`
	EnteredByID     *uuid.UUID `json:"entered_by_id"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	WinnerEntrant *Entrant `json:"winner_entrant,omitzero" model:"belongs_to"`
	EnteredBy     *User    `json:"entered_by,omitzero" model:"belongs_to"`
}

type ResultHistory struct {
	ID              uuid.UUID  `json:"id"`
	MatchID         uuid.UUID  `json:"match_id"`
	WinnerEntrantID *uuid.UUID `json:"winner_entrant_id"`
	Score           *string    `json:"score"`
	EnteredByID     *uuid.UUID `json:"entered_by_id"`
	Action          string     `json:"action"`
	CreatedAt       time.Time  `json:"created_at"`
}

const (
	HistoryEntered = "entered"
	HistoryChanged = "changed"
	HistoryVoided  = "voided"
)
