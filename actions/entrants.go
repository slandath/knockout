package actions

import (
	"context"
	"fmt"
	"strings"

	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

func parseUUIDs(values map[string]string) (map[uuid.UUID]string, error) {
	parsed := make(map[uuid.UUID]string, len(values))
	for k, v := range values {
		id, err := uuid.Parse(k)
		if err != nil {
			return nil, fmt.Errorf("invalid identifier")
		}
		parsed[id] = v
	}

	return parsed, nil
}

func UpdateEntrantNames(ctx context.Context, tournamentID uuid.UUID, names map[string]string) error {
	parsed, err := parseUUIDs(names)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		entrants, err := model.Query[models.Entrant]().
			WhereEq("tournament_id", tournamentID).
			Get(ctx)
		if err != nil {
			return err
		}
		known := map[uuid.UUID]models.Entrant{}
		for _, e := range entrants {
			known[e.ID] = e
		}

		final := map[uuid.UUID]string{}
		for _, e := range entrants {
			final[e.ID] = e.Name
		}
		for id, name := range parsed {
			if _, ok := known[id]; !ok {
				return fmt.Errorf("entrant is not part of this tournament")
			}
			name = strings.TrimSpace(name)
			if name == "" {
				return fmt.Errorf("every entrant needs a name")
			}
			final[id] = name
		}
		seen := map[string]bool{}
		for _, name := range final {
			if seen[name] {
				return fmt.Errorf("entrant names must be unique")
			}
			seen[name] = true
		}
		updates := parsed

		for id, raw := range updates {
			name := strings.TrimSpace(raw)
			e := known[id]
			if e.Name == name {
				continue
			}
			if err := model.Update(ctx, &e, db.Values{"name": name}); err != nil {
				return err
			}
		}

		return nil
	})
}

func ReassignSlots(ctx context.Context, tournamentID uuid.UUID, assignments map[string]string) error {
	parsed, err := parseUUIDs(assignments)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		if err := ensureFieldEditable(ctx, tournamentID); err != nil {
			return err
		}
		st, err := loadApplyState(ctx, tournamentID)
		if err != nil {
			return err
		}

		for _, res := range st.results {
			_ = res
			return fmt.Errorf("placements are locked once results are entered")
		}

		var firstRound []uuid.UUID
		for id, pos := range st.roundPos {
			if pos == 1 {
				firstRound = append(firstRound, id)
			}
		}
		allowed := map[uuid.UUID]bool{}
		for _, roundID := range firstRound {
			for matchID, m := range st.matches {
				if m.RoundID == roundID {
					for _, s := range st.slotsByMatch[matchID] {
						allowed[s.ID] = true
					}
				}
			}
		}

		used := map[uuid.UUID]bool{}
		for slotID, entrantStr := range parsed {
			if !allowed[slotID] {
				return fmt.Errorf("only first-round slots can be reassigned")
			}
			entrantID, err := uuid.Parse(entrantStr)
			if err != nil {
				return fmt.Errorf("invalid entrant selected")
			}
			if _, ok := st.entrantNames[entrantID]; !ok {
				return fmt.Errorf("entrant is not part of this tournament")
			}
			if used[entrantID] {
				return fmt.Errorf("each entrant can only occupy one slot")
			}
			used[entrantID] = true
		}
		if len(parsed) != len(allowed) {
			return fmt.Errorf("every first-round slot needs an entrant")
		}

		for slotID, entrantStr := range parsed {
			entrantID, _ := uuid.Parse(entrantStr)
			slot := st.slots[slotID]
			if slot.EntrantID != nil && *slot.EntrantID == entrantID {
				continue
			}
			w := entrantID
			if err := model.Update(ctx, slot, db.Values{"entrant_id": w}); err != nil {
				return err
			}
		}

		return nil
	})
}

func SetRoundAlias(ctx context.Context, tournamentID, roundID uuid.UUID, alias string) error {
	alias = strings.TrimSpace(alias)
	if len([]rune(alias)) > 60 {
		return fmt.Errorf("alias must be at most 60 characters")
	}

	round, err := model.Query[models.Round]().
		WhereEq("id", roundID).
		WhereEq("tournament_id", tournamentID).
		First(ctx)
	if err != nil {
		return err
	}

	if alias == "" {
		return model.Update(ctx, &round, db.Values{"alias": nil})
	}

	return model.Update(ctx, &round, db.Values{"alias": alias})
}

func SoftDeleteTournament(ctx context.Context, tournamentID uuid.UUID, confirmName string) error {
	tournament, err := model.Query[models.Tournament]().
		WhereEq("id", tournamentID).
		WhereNull("deleted_at").
		First(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirmName) != tournament.Name {
		return fmt.Errorf("confirmation name does not match")
	}

	return model.Update(ctx, &tournament, db.Values{"deleted_at": date.Now(ctx)})
}
