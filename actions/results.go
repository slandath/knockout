package actions

import (
	"context"
	"fmt"
	"sort"

	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

type applyState struct {
	tournamentID uuid.UUID
	tournament   models.Tournament
	entrants     []models.Entrant
	rounds       []models.Round
	matches      map[uuid.UUID]*models.Match
	slots        map[uuid.UUID]*models.Slot
	slotsByMatch map[uuid.UUID][]*models.Slot
	results      map[uuid.UUID]*models.Result
	roundPos     map[uuid.UUID]int
	roundNames   map[uuid.UUID]string
	entrantNames map[uuid.UUID]string
	downstream   map[uuid.UUID]uuid.UUID
	seeds        map[uuid.UUID]int
}

func loadApplyState(ctx context.Context, tournamentID uuid.UUID) (*applyState, error) {
	tournament, err := model.Query[models.Tournament]().
		WhereEq("id", tournamentID).
		WhereNull("deleted_at").
		First(ctx)
	if err != nil {
		return nil, err
	}

	entrants, err := model.Query[models.Entrant]().
		WhereEq("tournament_id", tournamentID).
		OrderBy("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	rounds, err := model.Query[models.Round]().
		WhereEq("tournament_id", tournamentID).
		OrderBy("position").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	matches, err := model.Query[models.Match]().
		WhereEq("tournament_id", tournamentID).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	seeds, err := loadSeeds(ctx, tournamentID)
	if err != nil {
		return nil, err
	}

	st := &applyState{
		tournamentID: tournament.ID,
		tournament:   tournament,
		entrants:     entrants,
		rounds:       rounds,
		matches:      map[uuid.UUID]*models.Match{},
		slots:        map[uuid.UUID]*models.Slot{},
		slotsByMatch: map[uuid.UUID][]*models.Slot{},
		results:      map[uuid.UUID]*models.Result{},
		roundPos:     map[uuid.UUID]int{},
		roundNames:   map[uuid.UUID]string{},
		entrantNames: map[uuid.UUID]string{},
		downstream:   map[uuid.UUID]uuid.UUID{},
		seeds:        seeds,
	}

	for _, e := range entrants {
		st.entrantNames[e.ID] = e.Name
	}
	for _, r := range rounds {
		rCopy := r
		st.roundPos[rCopy.ID] = rCopy.Position
		st.roundNames[rCopy.ID] = rCopy.DisplayName()
	}
	matchIDs := make([]uuid.UUID, 0, len(matches))
	for _, m := range matches {
		mCopy := m
		st.matches[mCopy.ID] = &mCopy
		matchIDs = append(matchIDs, mCopy.ID)
		if mCopy.NextMatchID != nil {
			st.downstream[mCopy.ID] = *mCopy.NextMatchID
		}
	}

	if len(matchIDs) > 0 {
		slots, err := model.Query[models.Slot]().
			WhereIn("match_id", matchIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range slots {
			sCopy := s
			st.slots[sCopy.ID] = &sCopy
			st.slotsByMatch[sCopy.MatchID] = append(st.slotsByMatch[sCopy.MatchID], &sCopy)
		}
		results, err := model.Query[models.Result]().
			WhereIn("match_id", matchIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, res := range results {
			resCopy := res
			st.results[resCopy.MatchID] = &resCopy
		}
	}

	return st, nil
}

type slotUpdate struct {
	slotID    uuid.UUID
	entrantID *uuid.UUID
}

type historyRow struct {
	matchID  uuid.UUID
	winnerID *uuid.UUID
	score    *string
	action   string
}

type applier struct {
	st        *applyState
	enteredBy *uuid.UUID
	// Overlays on top of the pristine state in st. st's own structs are
	// never mutated: model.Update writes only values that differ from the
	// struct it is given, so persisting needs pristine originals.
	newResults     map[uuid.UUID]*models.Result
	changedResults map[uuid.UUID]db.Values
	clearedResults map[uuid.UUID]models.Result
	slotEntrants   map[uuid.UUID]*uuid.UUID
	slotTouched    map[uuid.UUID]bool
	history        []historyRow
}

func newApplier(st *applyState, enteredBy *uuid.UUID) *applier {
	return &applier{
		st:             st,
		enteredBy:      enteredBy,
		newResults:     map[uuid.UUID]*models.Result{},
		changedResults: map[uuid.UUID]db.Values{},
		clearedResults: map[uuid.UUID]models.Result{},
		slotEntrants:   map[uuid.UUID]*uuid.UUID{},
		slotTouched:    map[uuid.UUID]bool{},
	}
}

// slotOccupant returns the effective occupant of a slot: the overlay wins
// over the loaded row. The second return is false when the slot is empty.
func (a *applier) slotOccupant(slotID uuid.UUID) (uuid.UUID, bool) {
	if a.slotTouched[slotID] {
		if v := a.slotEntrants[slotID]; v != nil {
			return *v, true
		}
		return uuid.Nil(), false
	}
	if s, ok := a.st.slots[slotID]; ok && s.EntrantID != nil {
		return *s.EntrantID, true
	}
	return uuid.Nil(), false
}

func (a *applier) matchOccupants(matchID uuid.UUID) (map[uuid.UUID]bool, error) {
	slots := a.st.slotsByMatch[matchID]
	if len(slots) != 2 {
		return nil, fmt.Errorf("match is not ready to be decided")
	}
	occupants := map[uuid.UUID]bool{}
	for _, s := range slots {
		entrantID, ok := a.slotOccupant(s.ID)
		if !ok {
			return nil, fmt.Errorf("match cannot be decided until both slots are filled")
		}
		occupants[entrantID] = true
	}
	return occupants, nil
}

// effectiveResult returns the winning entrant currently in force for a
// match, or false when the match has no result.
func (a *applier) effectiveResult(matchID uuid.UUID) (winner uuid.UUID, score *string, entered bool) {
	if _, ok := a.clearedResults[matchID]; ok {
		return uuid.Nil(), nil, false
	}
	if res, ok := a.newResults[matchID]; ok {
		return res.WinnerEntrantID, res.Score, true
	}
	if values, ok := a.changedResults[matchID]; ok {
		w, _ := values["winner_entrant_id"].(uuid.UUID)
		s, _ := values["score"].(*string)
		return w, s, true
	}
	if res, ok := a.st.results[matchID]; ok {
		return res.WinnerEntrantID, res.Score, true
	}
	return uuid.Nil(), nil, false
}

func (a *applier) downstreamSlot(matchID uuid.UUID) *models.Slot {
	m, ok := a.st.matches[matchID]
	if !ok || m.NextMatchID == nil || m.NextSlot == nil {
		return nil
	}
	for _, s := range a.st.slotsByMatch[*m.NextMatchID] {
		if s.Position == *m.NextSlot {
			return s
		}
	}
	return nil
}

func (a *applier) propagate(matchID uuid.UUID, newWinner, oldWinner *uuid.UUID) {
	slot := a.downstreamSlot(matchID)
	if slot != nil {
		current, filled := a.slotOccupant(slot.ID)
		if newWinner != nil {
			if !filled || current != *newWinner {
				w := *newWinner
				a.slotEntrants[slot.ID] = &w
				a.slotTouched[slot.ID] = true
			}
		} else if oldWinner != nil && filled && current == *oldWinner {
			a.slotEntrants[slot.ID] = nil
			a.slotTouched[slot.ID] = true
		}
	}

	next, ok := a.st.downstream[matchID]
	if !ok {
		return
	}
	if _, _, entered := a.effectiveResult(next); entered {
		a.voidResult(next)
	}
}

func (a *applier) voidResult(matchID uuid.UUID) {
	winner, score, entered := a.effectiveResult(matchID)
	if !entered {
		return
	}
	w := winner
	a.history = append(a.history, historyRow{matchID: matchID, winnerID: &w, score: score, action: models.HistoryVoided})
	if _, ok := a.newResults[matchID]; ok {
		delete(a.newResults, matchID)
	} else {
		a.clearedResults[matchID] = *a.st.results[matchID]
	}
	delete(a.changedResults, matchID)
	a.propagate(matchID, nil, &w)
}

func (a *applier) renderBracket() *Bracket {
	st := a.st
	slots := make([]models.Slot, 0, len(st.slots))
	for _, s := range st.slots {
		c := *s
		if a.slotTouched[s.ID] {
			c.EntrantID = a.slotEntrants[s.ID]
		}
		slots = append(slots, c)
	}
	results := make([]models.Result, 0, len(st.results)+len(a.newResults))
	for matchID, res := range st.results {
		if _, ok := a.clearedResults[matchID]; ok {
			continue
		}
		c := *res
		if values, ok := a.changedResults[matchID]; ok {
			if w, ok := values["winner_entrant_id"].(uuid.UUID); ok {
				c.WinnerEntrantID = w
			}
			if s, ok := values["score"].(*string); ok {
				c.Score = s
			}
		}
		results = append(results, c)
	}
	for _, res := range a.newResults {
		results = append(results, *res)
	}
	matches := make([]models.Match, 0, len(st.matches))
	for _, m := range st.matches {
		matches = append(matches, *m)
	}

	return assembleBracket(st.tournament, st.entrants, st.rounds, matches, slots, results, st.seeds)
}

func (a *applier) applyOne(entry MatchEntry) error {
	m, ok := a.st.matches[entry.MatchID]
	if !ok {
		return fmt.Errorf("match is not part of this tournament")
	}
	occupants, err := a.matchOccupants(m.ID)
	if err != nil {
		return err
	}
	if !occupants[entry.WinnerEntrantID] {
		return fmt.Errorf("winner must be one of the match's current entrants")
	}
	score, err := NormalizeScore(entry.Score)
	if err != nil {
		return err
	}

	if winner, curScore, entered := a.effectiveResult(m.ID); entered {
		if winner == entry.WinnerEntrantID && sameScore(curScore, score) {
			return nil
		}
		oldWinner := winner
		a.changedResults[m.ID] = db.Values{"winner_entrant_id": entry.WinnerEntrantID, "score": score}
		delete(a.clearedResults, m.ID)
		action := models.HistoryChanged
		if _, isNew := a.newResults[m.ID]; isNew {
			action = models.HistoryEntered
			a.newResults[m.ID].WinnerEntrantID = entry.WinnerEntrantID
			a.newResults[m.ID].Score = score
			delete(a.changedResults, m.ID)
		}
		a.history = append(a.history, historyRow{matchID: m.ID, winnerID: &entry.WinnerEntrantID, score: score, action: action})
		a.propagate(m.ID, &entry.WinnerEntrantID, &oldWinner)
		return nil
	}

	res := &models.Result{
		MatchID:         m.ID,
		WinnerEntrantID: entry.WinnerEntrantID,
		Score:           score,
		EnteredByID:     a.enteredBy,
	}
	delete(a.clearedResults, m.ID)
	delete(a.changedResults, m.ID)
	a.newResults[m.ID] = res
	a.history = append(a.history, historyRow{matchID: m.ID, winnerID: &entry.WinnerEntrantID, score: score, action: models.HistoryEntered})
	a.propagate(m.ID, &entry.WinnerEntrantID, nil)
	return nil
}

type HistoryEntry struct {
	Action     string
	MatchLabel string
	WinnerName string
	Score      string
	EnteredBy  string
	CreatedAt  string
}

func TournamentHistory(ctx context.Context, tournamentID uuid.UUID) ([]HistoryEntry, error) {
	st, err := loadApplyState(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	if len(st.matches) == 0 {
		return nil, nil
	}

	matchIDs := make([]uuid.UUID, 0, len(st.matches))
	for id := range st.matches {
		matchIDs = append(matchIDs, id)
	}
	rows, err := model.Query[models.ResultHistory]().
		WhereIn("match_id", matchIDs).
		OrderBy("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	users := map[uuid.UUID]string{}
	var userIDs []uuid.UUID
	for _, h := range rows {
		if h.EnteredByID != nil {
			userIDs = append(userIDs, *h.EnteredByID)
		}
	}
	if len(userIDs) > 0 {
		found, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range found {
			users[u.ID] = u.Name
		}
	}

	entries := make([]HistoryEntry, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		h := rows[i]
		m := st.matches[h.MatchID]
		entry := HistoryEntry{Action: h.Action, CreatedAt: h.CreatedAt.Format("2006-01-02 15:04")}
		if m != nil {
			entry.MatchLabel = fmt.Sprintf("%s · Match %d", st.roundNames[m.RoundID], m.Position)
		}
		if h.WinnerEntrantID != nil {
			entry.WinnerName = st.entrantNames[*h.WinnerEntrantID]
		}
		if h.Score != nil {
			entry.Score = *h.Score
		}
		if h.EnteredByID != nil {
			entry.EnteredBy = users[*h.EnteredByID]
		}
		entries = append(entries, entry)
	}

	return entries, nil
}

func ApplyEntries(ctx context.Context, tournamentID uuid.UUID, entries []MatchEntry, enteredBy *uuid.UUID) (*Bracket, error) {
	ordered := append([]MatchEntry{}, entries...)
	return db.TransactionValue(ctx, func(ctx context.Context) (*Bracket, error) {
		if err := lockTournament(ctx, tournamentID); err != nil {
			return nil, err
		}
		if err := ensurePicksClosed(ctx, tournamentID); err != nil {
			return nil, err
		}
		st, err := loadApplyState(ctx, tournamentID)
		if err != nil {
			return nil, err
		}

		sort.SliceStable(ordered, func(a, b int) bool {
			ma, oka := st.matches[ordered[a].MatchID]
			mb, okb := st.matches[ordered[b].MatchID]
			if !oka || !okb {
				return oka
			}
			if st.roundPos[ma.RoundID] != st.roundPos[mb.RoundID] {
				return st.roundPos[ma.RoundID] < st.roundPos[mb.RoundID]
			}
			return ma.Position < mb.Position
		})

		a := newApplier(st, enteredBy)
		for _, entry := range ordered {
			if err := a.applyOne(entry); err != nil {
				return nil, err
			}
		}

		for _, res := range a.clearedResults {
			existing := res
			if err := model.Delete(ctx, &existing); err != nil {
				return nil, err
			}
		}
		for slotID := range a.slotTouched {
			slot := *st.slots[slotID]
			var values db.Values
			if entrantID := a.slotEntrants[slotID]; entrantID == nil {
				values = db.Values{"entrant_id": nil}
			} else {
				values = db.Values{"entrant_id": *entrantID}
			}
			if err := model.Update(ctx, &slot, values); err != nil {
				return nil, err
			}
		}
		for _, res := range a.newResults {
			if err := model.Create(ctx, res); err != nil {
				return nil, err
			}
		}
		for matchID, values := range a.changedResults {
			original := *st.results[matchID]
			values["entered_by_id"] = enteredBy
			if err := model.Update(ctx, &original, values); err != nil {
				return nil, err
			}
		}
		for _, h := range a.history {
			row := models.ResultHistory{
				MatchID:         h.matchID,
				WinnerEntrantID: h.winnerID,
				Score:           h.score,
				EnteredByID:     enteredBy,
				Action:          h.action,
			}
			if err := model.Create(ctx, &row); err != nil {
				return nil, err
			}
		}

		return LoadBracket(ctx, tournamentID)
	})
}
