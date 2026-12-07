package seeders

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

const DemoTournamentName = "Demo Cup"

var demoEntrants = []string{"Alder", "Birch", "Cedar", "Dogwood", "Elm", "Fir", "Grove", "Holly"}

func SeedDemoTournament(ctx context.Context) error {
	tournament, err := actions.CreateTournament(ctx, DemoTournamentName, "A completed sample bracket showing the full shape of a Knockout tournament.", demoEntrants)
	if err != nil {
		return err
	}

	for round := 1; ; round++ {
		bracket, err := actions.LoadBracket(ctx, tournament.ID)
		if err != nil {
			return err
		}
		if round > len(bracket.Rounds) {
			break
		}
		var entries []actions.MatchEntry
		for _, m := range bracket.Rounds[round-1].Matches {
			slotA := m.Slots[0]
			if slotA.Entrant == nil {
				continue
			}
			score := "2-0"
			entries = append(entries, actions.MatchEntry{
				MatchID:         m.Match.ID,
				WinnerEntrantID: slotA.Entrant.ID,
				Score:           &score,
			})
		}
		if len(entries) == 0 {
			break
		}
		if _, err := actions.ApplyEntries(ctx, tournament.ID, entries, nil); err != nil {
			return err
		}
	}

	return nil
}

func ResetDemoTournament(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		existing, err := model.Query[models.Tournament]().
			WhereEq("name", DemoTournamentName).
			WhereNull("deleted_at").
			First(ctx)
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"deleted_at": date.Now(ctx)}); err != nil {
				return err
			}
		} else if !db.IsNotFound(err) {
			return err
		}

		return SeedDemoTournament(ctx)
	})
}
