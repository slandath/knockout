package actions

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"uuid"

	"go.laravel.com/model"

	"app/models"
)

type SlotView struct {
	ID       string
	Position int
	Entrant  *models.Entrant
	Seed     int
	State    string
}

type MatchView struct {
	Match   models.Match
	Slots   [2]SlotView
	Result  *models.Result
	Entered bool
}

type RoundView struct {
	Round   models.Round
	Matches []MatchView
	IsFinal bool
}

type Bracket struct {
	Tournament models.Tournament
	Entrants   []models.Entrant
	Seeds      map[uuid.UUID]int
	Rounds     []RoundView
	Status     models.TournamentStatus
	Champion   *models.Entrant
}

func LoadBracket(ctx context.Context, tournamentID uuid.UUID) (*Bracket, error) {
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
	matchIDs := make([]uuid.UUID, 0, len(matches))
	for _, m := range matches {
		matchIDs = append(matchIDs, m.ID)
	}

	var slots []models.Slot
	var results []models.Result
	if len(matchIDs) > 0 {
		slots, err = model.Query[models.Slot]().
			WhereIn("match_id", matchIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		results, err = model.Query[models.Result]().
			WhereIn("match_id", matchIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
	}

	seeds, err := loadSeeds(ctx, tournamentID)
	if err != nil {
		return nil, err
	}

	return assembleBracket(tournament, entrants, rounds, matches, slots, results, seeds), nil
}

func assembleBracket(tournament models.Tournament, entrants []models.Entrant, rounds []models.Round, matches []models.Match, slots []models.Slot, results []models.Result, seeds map[uuid.UUID]int) *Bracket {
	byEntrant := make(map[uuid.UUID]models.Entrant, len(entrants))
	for _, e := range entrants {
		byEntrant[e.ID] = e
	}

	slotsByMatch := map[uuid.UUID][]models.Slot{}
	for _, s := range slots {
		slotsByMatch[s.MatchID] = append(slotsByMatch[s.MatchID], s)
	}
	for id := range slotsByMatch {
		sort.Slice(slotsByMatch[id], func(a, b int) bool {
			return slotsByMatch[id][a].Position < slotsByMatch[id][b].Position
		})
	}
	resultsByMatch := map[uuid.UUID]models.Result{}
	for _, res := range results {
		resultsByMatch[res.MatchID] = res
	}
	matchesByRound := map[uuid.UUID][]models.Match{}
	for _, m := range matches {
		matchesByRound[m.RoundID] = append(matchesByRound[m.RoundID], m)
	}

	bracket := &Bracket{Tournament: tournament, Entrants: entrants, Seeds: seeds}
	resultCount := 0
	for ri, round := range rounds {
		rv := RoundView{Round: round, IsFinal: ri == len(rounds)-1}
		for _, m := range matchesByRound[round.ID] {
			mv := MatchView{Match: m}
			if res, ok := resultsByMatch[m.ID]; ok {
				resCopy := res
				mv.Result = &resCopy
				mv.Entered = true
				resultCount++
			}
			for i, s := range slotsByMatch[m.ID] {
				if i > 1 {
					break
				}
				sv := SlotView{ID: s.ID.String(), Position: s.Position, State: "tbd"}
				if s.EntrantID != nil {
					if e, ok := byEntrant[*s.EntrantID]; ok {
						eCopy := e
						sv.Entrant = &eCopy
						sv.Seed = seeds[e.ID]
						sv.State = "filled"
					}
				}
				mv.Slots[i] = sv
			}
			for i := range mv.Slots {
				if mv.Slots[i].Position == 0 {
					mv.Slots[i].Position = i + 1
				}
				if mv.Entered && mv.Slots[i].Entrant != nil {
					if mv.Slots[i].Entrant.ID == mv.Result.WinnerEntrantID {
						mv.Slots[i].State = "winner"
					} else {
						mv.Slots[i].State = "loser"
					}
				}
			}
			rv.Matches = append(rv.Matches, mv)
		}
		sort.Slice(rv.Matches, func(a, b int) bool {
			return rv.Matches[a].Match.Position < rv.Matches[b].Match.Position
		})
		bracket.Rounds = append(bracket.Rounds, rv)
	}

	switch {
	case resultCount == 0:
		bracket.Status = models.StatusSetup
	default:
		bracket.Status = models.StatusInProgress
		if n := len(bracket.Rounds); n > 0 {
			if final := bracket.Rounds[n-1].Matches; len(final) == 1 && final[0].Entered {
				bracket.Status = models.StatusCompleted
				if w, ok := byEntrant[final[0].Result.WinnerEntrantID]; ok {
					wCopy := w
					bracket.Champion = &wCopy
				}
			}
		}
	}

	return bracket
}

type MatchEntry struct {
	MatchID         uuid.UUID
	WinnerEntrantID uuid.UUID
	Score           *string
}

type VoidedResult struct {
	MatchPosition int
	RoundName     string
	WinnerName    string
}

type EntryImpact struct {
	MatchPosition int
	RoundName     string
	Voided        []VoidedResult
}

func (rv RoundView) Pending() int {
	n := 0
	for _, m := range rv.Matches {
		if !m.Entered {
			n++
		}
	}

	return n
}

func (b *Bracket) CurrentRound() int {
	for _, r := range b.Rounds {
		for _, m := range r.Matches {
			if !m.Entered {
				return r.Round.Position
			}
		}
	}

	return 0
}

func (b *Bracket) StatusLabel() string {
	switch b.Status {
	case models.StatusSetup:
		return "Setup"
	case models.StatusInProgress:
		return "In progress"
	default:
		return "Completed"
	}
}

func (mv MatchView) WinnerID() string {
	if !mv.Entered || mv.Result == nil {
		return ""
	}

	return mv.Result.WinnerEntrantID.String()
}

func (mv MatchView) Score() string {
	if !mv.Entered || mv.Result == nil || mv.Result.Score == nil {
		return ""
	}

	return *mv.Result.Score
}

func (sv SlotView) EntrantID() string {
	if sv.Entrant == nil {
		return ""
	}

	return sv.Entrant.ID.String()
}

func (sv SlotView) EntrantName() string {
	if sv.Entrant == nil {
		return "TBD"
	}

	return sv.Entrant.Name
}

func (mv MatchView) WinnerName() string {
	if !mv.Entered || mv.Result == nil {
		return ""
	}
	for _, s := range mv.Slots {
		if s.Entrant != nil && s.Entrant.ID == mv.Result.WinnerEntrantID {
			return s.Entrant.Name
		}
	}

	return ""
}

type EntryPreview struct {
	Bracket *Bracket
	Impacts []EntryImpact
	Total   int
}

func NormalizeScore(score *string) (*string, error) {
	if score == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*score)
	if s == "" {
		return nil, nil
	}
	if len([]rune(s)) > 7 {
		return nil, fmt.Errorf("score must be at most 7 characters")
	}
	return &s, nil
}

func sameScore(a, b *string) bool {
	na, _ := NormalizeScore(a)
	nb, _ := NormalizeScore(b)
	if na == nil || nb == nil {
		return na == nb
	}
	return *na == *nb
}

func PreviewEntries(ctx context.Context, tournamentID uuid.UUID, entries []MatchEntry) (*EntryPreview, error) {
	if err := ensurePicksClosed(ctx, tournamentID); err != nil {
		return nil, err
	}
	bracket, err := LoadBracket(ctx, tournamentID)
	if err != nil {
		return nil, err
	}

	matchViews := map[uuid.UUID]*MatchView{}
	roundNames := map[uuid.UUID]string{}
	for ri := range bracket.Rounds {
		roundNames[bracket.Rounds[ri].Round.ID] = bracket.Rounds[ri].Round.DisplayName()
		for mi := range bracket.Rounds[ri].Matches {
			mv := &bracket.Rounds[ri].Matches[mi]
			matchViews[mv.Match.ID] = mv
		}
	}

	downstream := map[uuid.UUID]uuid.UUID{}
	for _, mv := range matchViews {
		if mv.Match.NextMatchID != nil {
			downstream[mv.Match.ID] = *mv.Match.NextMatchID
		}
	}

	entrantNames := map[uuid.UUID]string{}
	for _, e := range bracket.Entrants {
		entrantNames[e.ID] = e.Name
	}

	preview := &EntryPreview{Bracket: bracket}
	for _, entry := range entries {
		mv, ok := matchViews[entry.MatchID]
		if !ok {
			return nil, fmt.Errorf("match is not part of this tournament")
		}
		occupants := map[uuid.UUID]bool{}
		for _, s := range mv.Slots {
			if s.Entrant == nil {
				return nil, fmt.Errorf("match %d cannot be decided until both slots are filled", mv.Match.Position)
			}
			occupants[s.Entrant.ID] = true
		}
		if !occupants[entry.WinnerEntrantID] {
			return nil, fmt.Errorf("winner must be one of the match's current entrants")
		}
		score, err := NormalizeScore(entry.Score)
		if err != nil {
			return nil, err
		}

		impact := EntryImpact{MatchPosition: mv.Match.Position, RoundName: roundNames[mv.Match.RoundID]}
		if mv.Entered && (mv.Result.WinnerEntrantID != entry.WinnerEntrantID || !sameScore(mv.Result.Score, score)) {
			for cur := mv.Match.ID; ; {
				next, ok := downstream[cur]
				if !ok {
					break
				}
				dmv := matchViews[next]
				if dmv.Entered && dmv.Result != nil {
					impact.Voided = append(impact.Voided, VoidedResult{
						MatchPosition: dmv.Match.Position,
						RoundName:     roundNames[dmv.Match.RoundID],
						WinnerName:    entrantNames[dmv.Result.WinnerEntrantID],
					})
				}
				cur = next
			}
		}
		preview.Impacts = append(preview.Impacts, impact)
		preview.Total++
	}

	st, err := loadApplyState(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	dry := newApplier(st, nil)
	for _, entry := range entries {
		if err := dry.applyOne(entry); err != nil {
			return nil, err
		}
	}
	preview.Bracket = dry.renderBracket()

	return preview, nil
}
