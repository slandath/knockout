package seeders

import (
	"context"
	"strconv"
	"time"

	"uuid"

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
	if err := seedDemoPool(ctx, tournament.ID); err != nil {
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

// demoPicks says which slot each sample player picks in every match, in
// bracket order. The first slot always wins in the demo, so more zeros score
// higher, and Morgan's missing final is forfeited.
var demoPicks = []struct {
	name  string
	slots []int
}{
	{"Avery", []int{0, 0, 0, 0, 0, 0, 0}},
	{"Blake", []int{0, 1, 0, 0, 0, 0, 1}},
	{"Casey", []int{1, 0, 1, 0, 0, 1, 0}},
	{"Morgan", []int{0, 0, 1, 0, 0, 0}},
}

func seedDemoPool(ctx context.Context, tournamentID uuid.UUID) error {
	bracket, err := actions.LoadBracket(ctx, tournamentID)
	if err != nil {
		return err
	}
	points := map[string]string{}
	for i, rv := range bracket.Rounds {
		points[rv.Round.ID.String()] = strconv.Itoa(1 << i)
	}
	err = actions.OpenPool(ctx, tournamentID, actions.PoolSettings{
		LocksAt:  date.Now(ctx).UTC().Add(48 * time.Hour).Format("2006-01-02T15:04"),
		TimeZone: "UTC",
		Points:   points,
	})
	if err != nil {
		return err
	}

	for _, player := range demoPicks {
		token, err := actions.JoinPool(ctx, tournamentID, player.name)
		if err != nil {
			return err
		}
		slots := player.slots
		for i := range bracket.Rounds {
			entry, err := actions.PrivateEntry(ctx, token)
			if err != nil {
				return err
			}
			choices := map[uuid.UUID]uuid.UUID{}
			for _, m := range entry.Rounds[i].Matches {
				if len(slots) == 0 {
					break
				}
				choices[m.Match.ID] = m.Slots[slots[0]].Entrant.ID
				slots = slots[1:]
			}
			if _, err := actions.SavePicks(ctx, token, i+1, choices); err != nil {
				return err
			}
		}
	}

	return actions.LockPool(ctx, tournamentID)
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
