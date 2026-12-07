package actions

import (
	"context"
	"fmt"
	"strings"

	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type TournamentSummary struct {
	Tournament models.Tournament
	Status     models.TournamentStatus
	Champion   *models.Entrant
}

func (s TournamentSummary) StatusLabel() string {
	switch s.Status {
	case models.StatusSetup:
		return "Setup"
	case models.StatusInProgress:
		return "In progress"
	default:
		return "Completed"
	}
}

func BracketFromRoute(r *web.Request, param string) (*Bracket, error) {
	id, err := TournamentFromRouteID(r, param)
	if err != nil {
		return nil, err
	}

	return LoadBracket(r, id)
}

func TournamentFromRouteID(r *web.Request, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(param))
	if err != nil {
		_, notFound := model.Query[models.Tournament]().WhereEq("id", uuid.Nil()).First(r)
		return uuid.Nil(), notFound
	}

	_, err = model.Query[models.Tournament]().
		WhereEq("id", id).
		WhereNull("deleted_at").
		First(r)
	if err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

var validSizes = map[int]bool{2: true, 4: true, 8: true, 16: true, 32: true, 64: true, 128: true}

func ValidSizes() []int {
	return []int{2, 4, 8, 16, 32, 64, 128}
}

func CreateTournament(ctx context.Context, name, description string, entrantNames []string) (*models.Tournament, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("tournament name is required")
	}
	if !validSizes[len(entrantNames)] {
		return nil, fmt.Errorf("entrant count must be one of 2, 4, 8, 16, 32, 64, or 128")
	}
	seen := map[string]bool{}
	for _, n := range entrantNames {
		n = strings.TrimSpace(n)
		if n == "" {
			return nil, fmt.Errorf("every entrant needs a name")
		}
		if seen[n] {
			return nil, fmt.Errorf("entrant names must be unique")
		}
		seen[n] = true
	}

	rounds := 0
	for n := len(entrantNames); n > 1; n /= 2 {
		rounds++
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (*models.Tournament, error) {
		tournament := models.Tournament{Name: name}
		if strings.TrimSpace(description) != "" {
			tournament.Description = &description
		}
		if err := model.Create(ctx, &tournament); err != nil {
			return nil, err
		}

		entrants := make([]models.Entrant, len(entrantNames))
		for i, n := range entrantNames {
			entrants[i] = models.Entrant{TournamentID: tournament.ID, Name: strings.TrimSpace(n)}
			if err := model.Create(ctx, &entrants[i]); err != nil {
				return nil, err
			}
		}

		roundIDs := make([]uuid.UUID, rounds)
		for r := 0; r < rounds; r++ {
			roundName := fmt.Sprintf("Round %d", r+1)
			if r == rounds-1 {
				roundName = "Final"
				if rounds == 1 {
					roundName = "Final"
				}
			}
			round := models.Round{
				TournamentID: tournament.ID,
				Position:     r + 1,
				Name:         roundName,
			}
			if err := model.Create(ctx, &round); err != nil {
				return nil, err
			}
			roundIDs[r] = round.ID
		}

		matchIDs := make([][]uuid.UUID, rounds)
		for r := 0; r < rounds; r++ {
			count := len(entrantNames) >> (r + 1)
			matchIDs[r] = make([]uuid.UUID, count)
			for i := 0; i < count; i++ {
				match := models.Match{
					TournamentID: tournament.ID,
					RoundID:      roundIDs[r],
					Position:     i + 1,
				}
				if err := model.Create(ctx, &match); err != nil {
					return nil, err
				}
				matchIDs[r][i] = match.ID
			}
		}

		for r := 0; r < rounds-1; r++ {
			for i, matchID := range matchIDs[r] {
				next := matchIDs[r+1][i/2]
				slot := (i % 2) + 1
				m := models.Match{ID: matchID}
				if err := model.Update(ctx, &m, db.Values{"next_match_id": next, "next_slot": slot}); err != nil {
					return nil, err
				}
			}
		}

		for r := 0; r < rounds; r++ {
			for i, matchID := range matchIDs[r] {
				for s := 1; s <= 2; s++ {
					slot := models.Slot{MatchID: matchID, Position: s}
					if r == 0 {
						slot.EntrantID = &entrants[i*2+s-1].ID
					} else {
						sourceMatch := matchIDs[r-1][i*2+(s-1)]
						slot.SourceMatchID = &sourceMatch
					}
					if err := model.Create(ctx, &slot); err != nil {
						return nil, err
					}
				}
			}
		}

		return &tournament, nil
	})
}
