package actions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// UserError is a message for the person using an add-on, unlike a database or
// system failure, which is never shown.
type UserError string

func (e UserError) Error() string { return string(e) }

type PoolState string

const (
	PoolOff    PoolState = "off"
	PoolOpen   PoolState = "open"
	PoolLocked PoolState = "locked"
)

const (
	DefaultPoolTimeZone = "America/New_York"
	lockInputLayout     = "2006-01-02T15:04"
	maxRoundPoints      = 1000
)

var poolTimeZones = []string{
	"America/New_York", "America/Chicago", "America/Denver", "America/Phoenix",
	"America/Los_Angeles", "America/Anchorage", "Pacific/Honolulu",
	"Europe/London", "Europe/Paris", "Asia/Tokyo", "Australia/Sydney", "UTC",
}

func PoolTimeZones() []string { return slices.Clone(poolTimeZones) }

type PoolSettings struct {
	LocksAt  string
	TimeZone string
	Points   map[string]string
}

func (s PoolSettings) lockTime(ctx context.Context) (time.Time, error) {
	if !slices.Contains(poolTimeZones, s.TimeZone) {
		return time.Time{}, UserError("Choose a time zone from the list.")
	}
	location, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		return time.Time{}, err
	}
	locksAt, err := time.ParseInLocation(lockInputLayout, s.LocksAt, location)
	if err != nil {
		return time.Time{}, UserError("Enter the date and time picks lock.")
	}
	if !locksAt.After(date.Now(ctx)) {
		return time.Time{}, UserError("The lock time must be in the future.")
	}

	return locksAt, nil
}

func (s PoolSettings) roundPoints(rounds []RoundView) (map[uuid.UUID]int, error) {
	points := make(map[uuid.UUID]int, len(rounds))
	for _, rv := range rounds {
		n, err := strconv.Atoi(strings.TrimSpace(s.Points[rv.Round.ID.String()]))
		if err != nil || n < 0 || n > maxRoundPoints {
			return nil, UserError(fmt.Sprintf("Points for %s must be a whole number from 0 to %d.", rv.Round.DisplayName(), maxRoundPoints))
		}
		points[rv.Round.ID] = n
	}

	return points, nil
}

func poolState(ctx context.Context, pool *models.Pool) PoolState {
	switch {
	case pool == nil || !pool.Enabled:
		return PoolOff
	case poolPastLock(ctx, pool):
		return PoolLocked
	default:
		return PoolOpen
	}
}

func poolPastLock(ctx context.Context, pool *models.Pool) bool {
	return !date.Now(ctx).Before(pool.LocksAt)
}

func findPool(ctx context.Context, tournamentID uuid.UUID) (*models.Pool, error) {
	pool, err := model.Query[models.Pool]().WhereEq("tournament_id", tournamentID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &pool, nil
}

func countPoolEntries(ctx context.Context, pool *models.Pool) (int, error) {
	if pool == nil {
		return 0, nil
	}

	return model.Query[models.PoolEntry]().
		WhereEq("pool_id", pool.ID).
		WhereNull("deleted_at").
		Count(ctx)
}

// lockTournament serializes the writes that depend on each other across the
// engine and the pool: results, placements, and pool settings.
func lockTournament(ctx context.Context, tournamentID uuid.UUID) error {
	_, err := model.Query[models.Tournament]().
		WhereEq("id", tournamentID).
		WhereNull("deleted_at").
		LockForUpdate().
		First(ctx)

	return err
}

func ensurePicksClosed(ctx context.Context, tournamentID uuid.UUID) error {
	pool, err := findPool(ctx, tournamentID)
	if err != nil {
		return err
	}
	if poolState(ctx, pool) == PoolOpen {
		return UserError("Results can't be entered while picks are open. Lock picks first.")
	}

	return nil
}

func ensureFieldEditable(ctx context.Context, tournamentID uuid.UUID) error {
	pool, err := findPool(ctx, tournamentID)
	if err != nil {
		return err
	}
	fixed, err := fieldFixed(ctx, pool)
	if err != nil {
		return err
	}
	if fixed {
		return UserError("Placements are fixed by the pick'em pool.")
	}

	return nil
}

func fieldFixed(ctx context.Context, pool *models.Pool) (bool, error) {
	if pool == nil {
		return false, nil
	}
	if pool.Enabled {
		return true, nil
	}
	count, err := countPoolEntries(ctx, pool)

	return count > 0, err
}

// OpenPool turns a pool on. A pool that already has entries comes back with
// its settings untouched; otherwise it is opened afresh from settings.
func OpenPool(ctx context.Context, tournamentID uuid.UUID, settings PoolSettings) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		bracket, err := LoadBracket(ctx, tournamentID)
		if err != nil {
			return err
		}
		pool, err := findPool(ctx, tournamentID)
		if err != nil {
			return err
		}
		if pool != nil && pool.Enabled {
			return UserError("Pick'em is already on.")
		}
		entries, err := countPoolEntries(ctx, pool)
		if err != nil {
			return err
		}
		if entries > 0 {
			values := db.Values{"enabled": true}
			// Results may have been entered while the pool was off, so
			// picking can't resume.
			if bracket.Status != models.StatusSetup && !poolPastLock(ctx, pool) {
				values["locks_at"] = lockMoment(ctx)
			}
			return model.Update(ctx, pool, values)
		}

		if bracket.Status != models.StatusSetup {
			return UserError("Pick'em can only be turned on before the first result.")
		}
		if len(bracket.Rounds) == 0 || !firstRoundFilled(bracket) {
			return UserError("Every first-round slot needs an entrant first.")
		}
		locksAt, err := settings.lockTime(ctx)
		if err != nil {
			return err
		}
		points, err := settings.roundPoints(bracket.Rounds)
		if err != nil {
			return err
		}
		if pool == nil {
			pool = &models.Pool{TournamentID: tournamentID, Enabled: true, LocksAt: locksAt, TimeZone: settings.TimeZone}
			if err := model.Create(ctx, pool); err != nil {
				return err
			}
		} else if err := model.Update(ctx, pool, db.Values{"enabled": true, "locks_at": locksAt, "time_zone": settings.TimeZone}); err != nil {
			return err
		}

		return saveRoundPoints(ctx, pool.ID, points)
	})
}

func firstRoundFilled(bracket *Bracket) bool {
	for _, m := range bracket.Rounds[0].Matches {
		for _, s := range m.Slots {
			if s.Entrant == nil {
				return false
			}
		}
	}

	return true
}

// lockMoment is the current time cut to the second, because the database
// rounds and a rounded-up lock would leave picks open for a moment.
func lockMoment(ctx context.Context) time.Time {
	return date.Now(ctx).Truncate(time.Second)
}

func saveRoundPoints(ctx context.Context, poolID uuid.UUID, points map[uuid.UUID]int) error {
	existing, err := model.Query[models.PoolRound]().WhereEq("pool_id", poolID).Get(ctx)
	if err != nil {
		return err
	}
	saved := map[uuid.UUID]models.PoolRound{}
	for _, row := range existing {
		saved[row.RoundID] = row
	}
	for roundID, n := range points {
		if row, ok := saved[roundID]; ok {
			if err := model.Update(ctx, &row, db.Values{"points": n}); err != nil {
				return err
			}
			continue
		}
		if err := model.Create(ctx, &models.PoolRound{PoolID: poolID, RoundID: roundID, Points: n}); err != nil {
			return err
		}
	}

	return nil
}

// changeOpenPool runs change on a pool that is still taking picks.
func changeOpenPool(ctx context.Context, tournamentID uuid.UUID, change func(ctx context.Context, pool *models.Pool) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		pool, err := findPool(ctx, tournamentID)
		if err != nil {
			return err
		}
		if poolState(ctx, pool) != PoolOpen {
			return UserError("Picks aren't open.")
		}

		return change(ctx, pool)
	})
}

func UpdatePool(ctx context.Context, tournamentID uuid.UUID, settings PoolSettings) error {
	return changeOpenPool(ctx, tournamentID, func(ctx context.Context, pool *models.Pool) error {
		bracket, err := LoadBracket(ctx, tournamentID)
		if err != nil {
			return err
		}
		locksAt, err := settings.lockTime(ctx)
		if err != nil {
			return err
		}
		points, err := settings.roundPoints(bracket.Rounds)
		if err != nil {
			return err
		}
		if err := model.Update(ctx, pool, db.Values{"locks_at": locksAt, "time_zone": settings.TimeZone}); err != nil {
			return err
		}

		return saveRoundPoints(ctx, pool.ID, points)
	})
}

func LockPool(ctx context.Context, tournamentID uuid.UUID) error {
	return changeOpenPool(ctx, tournamentID, func(ctx context.Context, pool *models.Pool) error {
		return model.Update(ctx, pool, db.Values{"locks_at": lockMoment(ctx)})
	})
}

func ClosePool(ctx context.Context, tournamentID uuid.UUID) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return err
		}
		pool, err := findPool(ctx, tournamentID)
		if err != nil {
			return err
		}
		if pool == nil || !pool.Enabled {
			return UserError("Pick'em is already off.")
		}

		return model.Update(ctx, pool, db.Values{"enabled": false})
	})
}

type PoolSummary struct {
	State      PoolState
	EntryCount int
	LocksAt    string
}

func formatLock(pool *models.Pool, layout string) string {
	location, err := time.LoadLocation(pool.TimeZone)
	if err != nil {
		location = time.UTC
	}

	return pool.LocksAt.In(location).Format(layout)
}

const lockLabelLayout = "Mon, Jan 2, 2006 at 3:04 PM MST"

func LoadPoolSummary(ctx context.Context, tournamentID uuid.UUID) (PoolSummary, error) {
	pool, err := findPool(ctx, tournamentID)
	if err != nil {
		return PoolSummary{}, err
	}
	summary := PoolSummary{State: poolState(ctx, pool)}
	if summary.State == PoolOff {
		return summary, nil
	}
	summary.LocksAt = formatLock(pool, lockLabelLayout)
	summary.EntryCount, err = countPoolEntries(ctx, pool)

	return summary, err
}

type PoolRoundSetting struct {
	RoundID uuid.UUID
	Name    string
	Points  int
}

type PoolAdminEntry struct {
	Standing
	Total int
}

func (e PoolAdminEntry) Complete() bool { return e.Picked == e.Total }

// PoolAdmin is what the manage page shows. It counts picks but never holds
// them, so the admin can't see anyone's bracket before the lock.
type PoolAdmin struct {
	PoolSummary
	FieldFixed   bool
	LocksAtInput string
	TimeZone     string
	TimeZones    []string
	Rounds       []PoolRoundSetting
	Entries      []PoolAdminEntry
	// Winner names whoever finished first, once the tournament is completed.
	Winner       string
	WinnerPoints int
}

func LoadPoolAdmin(ctx context.Context, bracket *Bracket) (PoolAdmin, error) {
	pool, err := findPool(ctx, bracket.Tournament.ID)
	if err != nil {
		return PoolAdmin{}, err
	}
	admin := PoolAdmin{
		PoolSummary: PoolSummary{State: poolState(ctx, pool)},
		TimeZone:    DefaultPoolTimeZone,
		TimeZones:   PoolTimeZones(),
	}
	points := map[uuid.UUID]int{}
	if pool != nil {
		admin.TimeZone = pool.TimeZone
		admin.LocksAt = formatLock(pool, lockLabelLayout)
		admin.LocksAtInput = formatLock(pool, lockInputLayout)
		if points, err = loadRoundPoints(ctx, pool.ID); err != nil {
			return PoolAdmin{}, err
		}
		standings, err := loadStandings(ctx, pool.ID)
		if err != nil {
			return PoolAdmin{}, err
		}
		if admin.State == PoolLocked {
			ranked, forfeited := rankStandings(standings, bracket.matchCount())
			if bracket.Status == models.StatusCompleted {
				admin.Winner, admin.WinnerPoints = poolWinner(ranked)
			}
			standings = append(ranked, forfeited...)
		}
		for _, s := range standings {
			admin.Entries = append(admin.Entries, PoolAdminEntry{Standing: s, Total: bracket.matchCount()})
		}
		admin.EntryCount = len(admin.Entries)
	}
	admin.FieldFixed = pool != nil && (pool.Enabled || admin.EntryCount > 0)
	for i, rv := range bracket.Rounds {
		setting := PoolRoundSetting{RoundID: rv.Round.ID, Name: rv.Round.DisplayName(), Points: 1 << i}
		if n, ok := points[rv.Round.ID]; ok {
			setting.Points = n
		}
		admin.Rounds = append(admin.Rounds, setting)
	}

	return admin, nil
}

func poolWinner(ranked []Standing) (names string, points int) {
	var winners []string
	for _, s := range ranked {
		if s.Rank == 1 {
			winners = append(winners, s.Name)
			points = s.Points
		}
	}

	return strings.Join(winners, ", "), points
}

func loadRoundPoints(ctx context.Context, poolID uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := model.Query[models.PoolRound]().WhereEq("pool_id", poolID).Get(ctx)
	if err != nil {
		return nil, err
	}
	points := make(map[uuid.UUID]int, len(rows))
	for _, row := range rows {
		points[row.RoundID] = row.Points
	}

	return points, nil
}

type ManagePage struct {
	Bracket   *Bracket
	History   []HistoryEntry
	Pool      PoolAdmin
	Seeds     SeedAdmin
	Notice    string
	EntryLink string
	FormError string
}

func LoadManagePage(ctx context.Context, tournamentID uuid.UUID) (ManagePage, error) {
	bracket, err := LoadBracket(ctx, tournamentID)
	if err != nil {
		return ManagePage{}, err
	}
	history, err := TournamentHistory(ctx, tournamentID)
	if err != nil {
		return ManagePage{}, err
	}
	pool, err := LoadPoolAdmin(ctx, bracket)
	if err != nil {
		return ManagePage{}, err
	}

	seeds, err := LoadSeedAdmin(ctx, bracket)
	if err != nil {
		return ManagePage{}, err
	}

	return ManagePage{Bracket: bracket, History: history, Pool: pool, Seeds: seeds}, nil
}
