package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const maxEntryName = 40

func newEntryToken() (token, hash string) {
	secret := make([]byte, 32)
	rand.Read(secret)
	token = base64.RawURLEncoding.EncodeToString(secret)

	return token, hashEntryToken(token)
}

func hashEntryToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

func normalizeEntryName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", UserError("Enter a display name.")
	}
	if len([]rune(name)) > maxEntryName {
		return "", UserError(fmt.Sprintf("Display names can be at most %d characters.", maxEntryName))
	}
	if strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", UserError("Display names can only use letters, numbers and symbols.")
	}

	return name, nil
}

func nameTaken(err error) error {
	if db.IsUniqueViolation(err) {
		return UserError("That name is already taken in this pool.")
	}

	return err
}

// openPoolForPicks holds a shared lock, so the admin can't lock the pool
// between this check and the caller's commit.
func openPoolForPicks(ctx context.Context, column string, id uuid.UUID) (*models.Pool, error) {
	pool, err := model.Query[models.Pool]().
		WhereEq(column, id).
		WhereEq("enabled", true).
		SharedLock().
		First(ctx)
	if err != nil {
		return nil, err
	}
	if poolPastLock(ctx, &pool) {
		return nil, UserError("Picks are locked.")
	}

	return &pool, nil
}

// JoinPool creates an entry and returns the token for its private link. Only
// the token's hash is stored, so this is the one time it is available.
func JoinPool(ctx context.Context, tournamentID uuid.UUID, name string) (string, error) {
	name, err := normalizeEntryName(name)
	if err != nil {
		return "", err
	}
	token, hash := newEntryToken()
	err = db.Transaction(ctx, func(ctx context.Context) error {
		pool, err := openPoolForPicks(ctx, "tournament_id", tournamentID)
		if err != nil {
			return err
		}

		return model.Create(ctx, &models.PoolEntry{PoolID: pool.ID, Name: name, TokenHash: &hash})
	})
	if err != nil {
		return "", nameTaken(err)
	}

	return token, nil
}

func changeEntry(ctx context.Context, tournamentID, entryID uuid.UUID, change func(ctx context.Context, pool *models.Pool, entry *models.PoolEntry) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		pool, err := findPool(ctx, tournamentID)
		if err != nil {
			return err
		}
		if pool == nil {
			return UserError("Unknown entry.")
		}
		entry, err := model.Query[models.PoolEntry]().
			WhereEq("id", entryID).
			WhereEq("pool_id", pool.ID).
			WhereNull("deleted_at").
			LockForUpdate().
			First(ctx)
		if db.IsNotFound(err) {
			return UserError("Unknown entry.")
		}
		if err != nil {
			return err
		}

		return change(ctx, pool, &entry)
	})
}

func RenameEntry(ctx context.Context, tournamentID, entryID uuid.UUID, name string) error {
	name, err := normalizeEntryName(name)
	if err != nil {
		return err
	}
	err = changeEntry(ctx, tournamentID, entryID, func(ctx context.Context, _ *models.Pool, entry *models.PoolEntry) error {
		return model.Update(ctx, entry, db.Values{"name": name})
	})

	return nameTaken(err)
}

func RemoveEntry(ctx context.Context, tournamentID, entryID uuid.UUID) error {
	return changeEntry(ctx, tournamentID, entryID, func(ctx context.Context, _ *models.Pool, entry *models.PoolEntry) error {
		return model.Update(ctx, entry, db.Values{"deleted_at": date.Now(ctx)})
	})
}

func ReplaceEntryLink(ctx context.Context, tournamentID, entryID uuid.UUID) (token, name string, err error) {
	token, hash := newEntryToken()
	err = changeEntry(ctx, tournamentID, entryID, func(ctx context.Context, pool *models.Pool, entry *models.PoolEntry) error {
		if poolState(ctx, pool) != PoolOpen {
			return UserError("New links are only useful while picks are open.")
		}
		name = entry.Name

		return model.Update(ctx, entry, db.Values{"token_hash": hash})
	})
	if err != nil {
		return "", "", err
	}

	return token, name, nil
}

type PickSlot struct {
	Entrant *models.Entrant
	Seed    int
	Picked  bool
}

func (s PickSlot) Name() string {
	if s.Entrant == nil {
		return "TBD"
	}

	return s.Entrant.Name
}

type PickMatch struct {
	Match  models.Match
	Slots  [2]PickSlot
	Picked *models.Entrant
	// Outcome is "correct" or "wrong" once the match has a result.
	Outcome string
}

func (m PickMatch) Ready() bool { return m.Slots[0].Entrant != nil && m.Slots[1].Entrant != nil }

type PickRound struct {
	Round   models.Round
	Matches []PickMatch
	Points  int
	IsFinal bool
}

func (r PickRound) Missing() int {
	missing := 0
	for _, m := range r.Matches {
		if m.Picked == nil {
			missing++
		}
	}

	return missing
}

func (b *Bracket) matchCount() int {
	n := 0
	for _, rv := range b.Rounds {
		n += len(rv.Matches)
	}

	return n
}

// predictBracket fills later rounds from the player's own picks. A pick for an
// entrant the player's bracket doesn't put in that match is left out.
func predictBracket(bracket *Bracket, picks map[uuid.UUID]uuid.UUID, points map[uuid.UUID]int) []PickRound {
	rounds := make([]PickRound, 0, len(bracket.Rounds))
	for ri, rv := range bracket.Rounds {
		round := PickRound{Round: rv.Round, IsFinal: rv.IsFinal, Points: points[rv.Round.ID]}
		for mi, mv := range rv.Matches {
			match := PickMatch{Match: mv.Match}
			for i := range match.Slots {
				entrant := mv.Slots[i].Entrant
				if ri > 0 {
					entrant = rounds[ri-1].Matches[mi*2+i].Picked
				}
				match.Slots[i].Entrant = entrant
				if entrant == nil {
					continue
				}
				match.Slots[i].Seed = bracket.Seeds[entrant.ID]
				if picks[mv.Match.ID] == entrant.ID {
					match.Slots[i].Picked = true
					match.Picked = entrant
				}
			}
			if mv.Entered && match.Picked != nil {
				match.Outcome = "wrong"
				if match.Picked.ID == mv.Result.WinnerEntrantID {
					match.Outcome = "correct"
				}
			}
			round.Matches = append(round.Matches, match)
		}
		rounds = append(rounds, round)
	}

	return rounds
}

type EntryView struct {
	Entry      models.PoolEntry
	Tournament models.Tournament
	State      PoolState
	LocksAt    string
	Rounds     []PickRound
	Points     int
	Correct    int
}

func (v EntryView) Missing() int {
	missing := 0
	for _, r := range v.Rounds {
		missing += r.Missing()
	}

	return missing
}

func (v EntryView) Started() bool {
	for _, r := range v.Rounds {
		if r.Missing() < len(r.Matches) {
			return true
		}
	}

	return false
}

func (v EntryView) Forfeited() bool { return v.State == PoolLocked && v.Missing() > 0 }

func (v EntryView) StatusLabel() string {
	switch {
	case v.Missing() == 0:
		return "Complete"
	case v.State == PoolLocked:
		return "Forfeited"
	default:
		return "Incomplete"
	}
}

func loadPicks(ctx context.Context, entryID uuid.UUID) (map[uuid.UUID]models.Pick, error) {
	rows, err := model.Query[models.Pick]().WhereEq("pool_entry_id", entryID).Get(ctx)
	if err != nil {
		return nil, err
	}
	picks := make(map[uuid.UUID]models.Pick, len(rows))
	for _, p := range rows {
		picks[p.MatchID] = p
	}

	return picks, nil
}

func pickedEntrants(picks map[uuid.UUID]models.Pick) map[uuid.UUID]uuid.UUID {
	entrants := make(map[uuid.UUID]uuid.UUID, len(picks))
	for matchID, p := range picks {
		entrants[matchID] = p.EntrantID
	}

	return entrants
}

func loadEntryView(ctx context.Context, pool *models.Pool, entry models.PoolEntry) (*EntryView, error) {
	bracket, err := LoadBracket(ctx, pool.TournamentID)
	if err != nil {
		return nil, err
	}
	points, err := loadRoundPoints(ctx, pool.ID)
	if err != nil {
		return nil, err
	}
	picks, err := loadPicks(ctx, entry.ID)
	if err != nil {
		return nil, err
	}

	view := &EntryView{
		Entry:      entry,
		Tournament: bracket.Tournament,
		State:      poolState(ctx, pool),
		LocksAt:    formatLock(pool, lockLabelLayout),
		Rounds:     predictBracket(bracket, pickedEntrants(picks), points),
	}
	for _, r := range view.Rounds {
		for _, m := range r.Matches {
			if m.Outcome == "correct" {
				view.Correct++
				view.Points += r.Points
			}
		}
	}

	return view, nil
}

func entryByToken(token string) *model.Builder[models.PoolEntry] {
	return model.Query[models.PoolEntry]().
		WhereEq("token_hash", hashEntryToken(token)).
		WhereNull("deleted_at")
}

// PrivateEntry finds the entry behind a private link.
func PrivateEntry(ctx context.Context, token string) (*EntryView, error) {
	entry, err := entryByToken(token).First(ctx)
	if err != nil {
		return nil, err
	}
	pool, err := model.Query[models.Pool]().WhereEq("id", entry.PoolID).WhereEq("enabled", true).First(ctx)
	if err != nil {
		return nil, err
	}

	return loadEntryView(ctx, &pool, entry)
}

// PublicEntry finds an entry anyone may view, which means after the lock.
func PublicEntry(ctx context.Context, tournamentID, entryID uuid.UUID) (*EntryView, error) {
	pool, err := lockedPool(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	entry, err := model.Query[models.PoolEntry]().
		WhereEq("id", entryID).
		WhereEq("pool_id", pool.ID).
		WhereNull("deleted_at").
		First(ctx)
	if err != nil {
		return nil, err
	}

	return loadEntryView(ctx, pool, entry)
}

func lockedPool(ctx context.Context, tournamentID uuid.UUID) (*models.Pool, error) {
	pool, err := model.Query[models.Pool]().
		WhereEq("tournament_id", tournamentID).
		WhereEq("enabled", true).
		Where("locks_at", "<=", date.Now(ctx)).
		First(ctx)
	if err != nil {
		return nil, err
	}

	return &pool, nil
}

type ClearedPick struct {
	RoundName     string
	MatchPosition int
	EntrantName   string
}

func (c ClearedPick) String() string {
	return fmt.Sprintf("%s match %d (%s)", c.RoundName, c.MatchPosition, c.EntrantName)
}

// SavePicks stores the player's choices for one round and clears any later
// pick that no longer follows from them.
func SavePicks(ctx context.Context, token string, roundPosition int, choices map[uuid.UUID]uuid.UUID) ([]ClearedPick, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]ClearedPick, error) {
		found, err := entryByToken(token).First(ctx)
		if err != nil {
			return nil, err
		}
		pool, err := openPoolForPicks(ctx, "id", found.PoolID)
		if err != nil {
			return nil, err
		}
		// Read again under a lock: two tabs may save at once, and the admin
		// may have just removed the entry or replaced its link.
		entry, err := entryByToken(token).LockForUpdate().First(ctx)
		if err != nil {
			return nil, err
		}
		bracket, err := LoadBracket(ctx, pool.TournamentID)
		if err != nil {
			return nil, err
		}
		saved, err := loadPicks(ctx, entry.ID)
		if err != nil {
			return nil, err
		}

		picks := pickedEntrants(saved)
		for matchID, entrantID := range choices {
			picks[matchID] = entrantID
		}

		var cleared []ClearedPick
		accepted := 0
		names := map[uuid.UUID]string{}
		for _, e := range bracket.Entrants {
			names[e.ID] = e.Name
		}
		for _, round := range predictBracket(bracket, picks, nil) {
			for _, m := range round.Matches {
				old, had := saved[m.Match.ID]
				if _, chosen := choices[m.Match.ID]; chosen {
					if round.Round.Position != roundPosition || m.Picked == nil {
						return nil, UserError("One of those picks doesn't fit your bracket any more. Check this round and save again.")
					}
					accepted++
				}
				switch {
				case m.Picked == nil && had:
					if err := model.Delete(ctx, &old); err != nil {
						return nil, err
					}
					cleared = append(cleared, ClearedPick{RoundName: round.Round.DisplayName(), MatchPosition: m.Match.Position, EntrantName: names[old.EntrantID]})
				case m.Picked != nil && !had:
					if err := model.Create(ctx, &models.Pick{PoolEntryID: entry.ID, MatchID: m.Match.ID, EntrantID: m.Picked.ID}); err != nil {
						return nil, err
					}
				case m.Picked != nil && old.EntrantID != m.Picked.ID:
					if err := model.Update(ctx, &old, db.Values{"entrant_id": m.Picked.ID}); err != nil {
						return nil, err
					}
				}
			}
		}
		if accepted != len(choices) {
			return nil, UserError("One of those picks isn't part of this tournament.")
		}

		return cleared, nil
	})
}

type Standing struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Picked    int       `json:"picked"`
	Correct   int       `json:"correct"`
	Points    int       `json:"points"`
	Rank      int       `json:"-"`
	Forfeited bool      `json:"-"`
}

// loadStandings scores every entry from current results, so nothing needs
// recalculating when a result is corrected or voided.
func loadStandings(ctx context.Context, poolID uuid.UUID) ([]Standing, error) {
	return db.Select[Standing](ctx, `
		select e.id, e.name,
			count(p.id) as picked,
			count(r.id) as correct,
			coalesce(sum(pr.points) filter (where r.id is not null), 0) as points
		from pool_entries e
		left join picks p on p.pool_entry_id = e.id
		left join matches m on m.id = p.match_id
		left join pool_rounds pr on pr.pool_id = e.pool_id and pr.round_id = m.round_id
		left join results r on r.match_id = p.match_id and r.winner_entrant_id = p.entrant_id
		where e.pool_id = ? and e.deleted_at is null
		group by e.id, e.name
		order by lower(e.name)`, poolID)
}

type Leaderboard struct {
	Tournament models.Tournament
	Ranked     []Standing
	Forfeited  []Standing
}

func LoadLeaderboard(ctx context.Context, tournamentID uuid.UUID) (*Leaderboard, error) {
	pool, err := lockedPool(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	bracket, err := LoadBracket(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	standings, err := loadStandings(ctx, pool.ID)
	if err != nil {
		return nil, err
	}

	board := &Leaderboard{Tournament: bracket.Tournament}
	board.Ranked, board.Forfeited = rankStandings(standings, bracket.matchCount())

	return board, nil
}

// rankStandings orders complete entries by points, then correct picks. Entries
// level on both share a rank. Incomplete entries are forfeited and unranked.
func rankStandings(standings []Standing, matches int) (ranked, forfeited []Standing) {
	for _, s := range standings {
		if s.Picked < matches {
			s.Forfeited = true
			forfeited = append(forfeited, s)
			continue
		}
		ranked = append(ranked, s)
	}
	slices.SortStableFunc(ranked, func(a, b Standing) int {
		if a.Points != b.Points {
			return b.Points - a.Points
		}
		return b.Correct - a.Correct
	})
	for i := range ranked {
		s := &ranked[i]
		s.Rank = i + 1
		if i > 0 && s.Points == ranked[i-1].Points && s.Correct == ranked[i-1].Correct {
			s.Rank = ranked[i-1].Rank
		}
	}

	return ranked, forfeited
}
