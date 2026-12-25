package actions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const maxSeed = 128

func findSeeding(ctx context.Context, tournamentID uuid.UUID) (*models.Seeding, error) {
	seeding, err := model.Query[models.Seeding]().WhereEq("tournament_id", tournamentID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &seeding, nil
}

// loadSeeds returns each entrant's number, or nothing while seeds are off.
func loadSeeds(ctx context.Context, tournamentID uuid.UUID) (map[uuid.UUID]int, error) {
	seeding, err := findSeeding(ctx, tournamentID)
	if err != nil || seeding == nil || !seeding.Enabled {
		return nil, err
	}
	rows, err := model.Query[models.Seed]().WhereEq("seeding_id", seeding.ID).Get(ctx)
	if err != nil {
		return nil, err
	}
	seeds := make(map[uuid.UUID]int, len(rows))
	for _, row := range rows {
		seeds[row.EntrantID] = row.Number
	}

	return seeds, nil
}

func seedLabel(name string, seed int) string {
	if seed == 0 {
		return name
	}

	return fmt.Sprintf("%s (seed %d)", name, seed)
}

// EntrantLabel names an entrant where markup isn't possible, such as a select.
func (b *Bracket) EntrantLabel(entrant models.Entrant) string {
	return seedLabel(entrant.Name, b.Seeds[entrant.ID])
}

func (sv SlotView) EntrantLabel() string { return seedLabel(sv.EntrantName(), sv.Seed) }

func SetSeedsEnabled(ctx context.Context, tournamentID uuid.UUID, enabled bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		seeding, err := findSeeding(ctx, tournamentID)
		if err != nil {
			return err
		}
		if seeding == nil {
			return model.Create(ctx, &models.Seeding{TournamentID: tournamentID, Enabled: enabled})
		}

		return model.Update(ctx, seeding, db.Values{"enabled": enabled})
	})
}

func parseSeed(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > maxSeed {
		return 0, UserError(fmt.Sprintf("Seeds must be whole numbers from 1 to %d, or blank.", maxSeed))
	}

	return n, nil
}

// SaveSeeds stores a number for each entrant given. A blank removes it.
func SaveSeeds(ctx context.Context, tournamentID uuid.UUID, values map[string]string) error {
	parsed, err := parseUUIDs(values)
	if err != nil {
		return UserError("One of those entrants isn't valid.")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		seeding, err := findSeeding(ctx, tournamentID)
		if err != nil {
			return err
		}
		if seeding == nil || !seeding.Enabled {
			return UserError("Turn on seeds first.")
		}
		entrants, err := model.Query[models.Entrant]().WhereEq("tournament_id", tournamentID).Get(ctx)
		if err != nil {
			return err
		}
		rows, err := model.Query[models.Seed]().WhereEq("seeding_id", seeding.ID).Get(ctx)
		if err != nil {
			return err
		}
		known := map[uuid.UUID]bool{}
		for _, e := range entrants {
			known[e.ID] = true
		}
		saved := map[uuid.UUID]models.Seed{}
		for _, row := range rows {
			saved[row.EntrantID] = row
		}

		for entrantID, value := range parsed {
			if !known[entrantID] {
				return UserError("One of those entrants isn't part of this tournament.")
			}
			number, err := parseSeed(value)
			if err != nil {
				return err
			}
			row, exists := saved[entrantID]
			switch {
			case number == 0 && exists:
				err = model.Delete(ctx, &row)
			case number != 0 && exists:
				err = model.Update(ctx, &row, db.Values{"number": number})
			case number != 0:
				err = model.Create(ctx, &models.Seed{SeedingID: seeding.ID, EntrantID: entrantID, Number: number})
			}
			if err != nil {
				return err
			}
		}

		return nil
	})
}

// seedOrder lists seeds from the top of the bracket down. Each pass splits
// every place into a match against the seed that keeps the pair's sum even
// across the round, which holds the top seeds apart for as long as possible.
func seedOrder(size int) []int {
	order := []int{1}
	for len(order) < size {
		sum := 2*len(order) + 1
		next := make([]int, 0, 2*len(order))
		for _, seed := range order {
			next = append(next, seed, sum-seed)
		}
		order = next
	}

	return order
}

// placementBlock says why entrants can't be placed by seed, or returns "".
func placementBlock(ctx context.Context, bracket *Bracket) (string, error) {
	if bracket.Status != models.StatusSetup {
		return "Entrants can't be placed by seed once a result is entered.", nil
	}
	if err := ensureFieldEditable(ctx, bracket.Tournament.ID); err != nil {
		if message, ok := err.(UserError); ok {
			return message.Error(), nil
		}
		return "", err
	}
	used := map[int]bool{}
	for _, seed := range bracket.Seeds {
		used[seed] = true
	}
	var missing []string
	for n := 1; n <= len(bracket.Entrants); n++ {
		if !used[n] {
			missing = append(missing, strconv.Itoa(n))
		}
	}
	if len(missing) > 0 {
		return fmt.Sprintf("Placing by seed needs each number from 1 to %d exactly once. Missing: %s.", len(bracket.Entrants), strings.Join(missing, ", ")), nil
	}

	return "", nil
}

func PlaceBySeed(ctx context.Context, tournamentID uuid.UUID) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		bracket, err := LoadBracket(ctx, tournamentID)
		if err != nil {
			return err
		}
		blocked, err := placementBlock(ctx, bracket)
		if err != nil {
			return err
		}
		if blocked != "" {
			return UserError(blocked)
		}

		entrants := map[int]uuid.UUID{}
		for entrantID, seed := range bracket.Seeds {
			entrants[seed] = entrantID
		}
		order := seedOrder(len(bracket.Entrants))
		assignments := map[string]string{}
		for i, m := range bracket.Rounds[0].Matches {
			for j, slot := range m.Slots {
				assignments[slot.ID] = entrants[order[i*2+j]].String()
			}
		}

		return ReassignSlots(ctx, tournamentID, assignments)
	})
}

// CreateSeededTournament takes names from strongest to weakest, numbers them
// in that order, and places them by seed.
func CreateSeededTournament(ctx context.Context, name, description string, entrantNames []string) (*models.Tournament, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.Tournament, error) {
		tournament, err := CreateTournament(ctx, name, description, entrantNames)
		if err != nil {
			return nil, err
		}
		if err := SetSeedsEnabled(ctx, tournament.ID, true); err != nil {
			return nil, err
		}
		bracket, err := LoadBracket(ctx, tournament.ID)
		if err != nil {
			return nil, err
		}
		seeds := map[string]string{}
		for i, slot := range firstRoundSlots(bracket) {
			seeds[slot.EntrantID()] = strconv.Itoa(i + 1)
		}
		if err := SaveSeeds(ctx, tournament.ID, seeds); err != nil {
			return nil, err
		}

		return tournament, PlaceBySeed(ctx, tournament.ID)
	})
}

func firstRoundSlots(bracket *Bracket) []SlotView {
	var slots []SlotView
	for _, m := range bracket.Rounds[0].Matches {
		slots = append(slots, m.Slots[:]...)
	}

	return slots
}

type SeedRow struct {
	EntrantID string
	Name      string
	Value     string
}

type SeedAdmin struct {
	Enabled bool
	// Open keeps the section expanded after a change made from inside it.
	Open     bool
	Rows     []SeedRow
	Repeated string
	Blocked  string
}

func LoadSeedAdmin(ctx context.Context, bracket *Bracket) (SeedAdmin, error) {
	seeding, err := findSeeding(ctx, bracket.Tournament.ID)
	if err != nil || seeding == nil || !seeding.Enabled {
		return SeedAdmin{}, err
	}
	admin := SeedAdmin{Enabled: true}
	counts := map[int]int{}
	for _, slot := range firstRoundSlots(bracket) {
		if slot.Entrant == nil {
			continue
		}
		row := SeedRow{EntrantID: slot.EntrantID(), Name: slot.EntrantName()}
		if slot.Seed != 0 {
			row.Value = strconv.Itoa(slot.Seed)
			counts[slot.Seed]++
		}
		admin.Rows = append(admin.Rows, row)
	}
	var repeated []int
	for seed, n := range counts {
		if n > 1 {
			repeated = append(repeated, seed)
		}
	}
	slices.Sort(repeated)
	labels := make([]string, len(repeated))
	for i, seed := range repeated {
		labels[i] = strconv.Itoa(seed)
	}
	admin.Repeated = strings.Join(labels, ", ")
	admin.Blocked, err = placementBlock(ctx, bracket)

	return admin, err
}

// Keep puts rejected input back in the form.
func (s *SeedAdmin) Keep(values map[string]string) {
	for i, row := range s.Rows {
		if value, ok := values[row.EntrantID]; ok {
			s.Rows[i].Value = value
		}
	}
}
