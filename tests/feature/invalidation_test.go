package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/models"
	"app/tests"
)

func decide(t *testing.T, client *laraveltest.Client, bracket *actions.Bracket, round int, winners []string) *actions.Bracket {
	t.Helper()
	byName := map[string]bool{}
	for _, w := range winners {
		byName[w] = true
	}
	matches := roundMatchIDs(bracket, round)
	if len(matches) != len(winners) {
		t.Fatalf("round %d has %d matches, want %d winners", round, len(matches), len(winners))
	}
	var entries []actions.MatchEntry
	for i, m := range matches {
		var winnerID = m.Slots[0].Entrant.ID
		if !byName[m.Slots[0].EntrantName()] {
			if !byName[m.Slots[1].EntrantName()] {
				t.Fatalf("winner %q is not an occupant of round %d match %d", winners[i], round, m.Match.Position)
			}
			winnerID = m.Slots[1].Entrant.ID
		}
		score := "2-1"
		entries = append(entries, actions.MatchEntry{MatchID: m.Match.ID, WinnerEntrantID: winnerID, Score: &score})
	}
	updated, err := actions.ApplyEntries(client.Context(), bracket.Tournament.ID, entries, nil)
	if err != nil {
		t.Fatal(err)
	}

	return updated
}

func TestChangingResultVoidsDownstream(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D", "E", "F", "G", "H")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C", "E", "G"})
	bracket = decide(t, client, bracket, 2, []string{"A", "E"})
	bracket = decide(t, client, bracket, 3, []string{"A"})
	if bracket.Status != models.StatusCompleted {
		t.Fatalf("status = %s, want completed", bracket.Status)
	}

	round1 := roundMatchIDs(bracket, 1)
	changed := []actions.MatchEntry{{
		MatchID:         round1[0].Match.ID,
		WinnerEntrantID: round1[0].Slots[1].Entrant.ID,
	}}

	preview, err := actions.PreviewEntries(client.Context(), tournament.ID, changed)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Impacts) != 1 {
		t.Fatalf("preview has %d impacts, want 1", len(preview.Impacts))
	}
	if len(preview.Impacts[0].Voided) != 2 {
		t.Fatalf("preview voids %d results, want 2 (semifinal + final)", len(preview.Impacts[0].Voided))
	}

	bracket, err = actions.ApplyEntries(client.Context(), tournament.ID, changed, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusInProgress {
		t.Fatalf("status = %s, want in_progress", bracket.Status)
	}
	semis := roundMatchIDs(bracket, 2)
	if semis[0].Slots[0].EntrantName() != "B" {
		t.Fatalf("semifinal slot = %s, want B re-propagated", semis[0].Slots[0].EntrantName())
	}
	if semis[0].Entered {
		t.Fatal("semifinal result should be voided")
	}
	finals := roundMatchIDs(bracket, 3)
	if finals[0].Entered {
		t.Fatal("final result should be voided")
	}
	if finals[0].Slots[0].Entrant != nil {
		t.Fatal("final slot fed by the voided semifinal should be cleared")
	}
}

func TestIdenticalResubmissionIsNoop(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})

	before, err := actions.TournamentHistory(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}

	bracket = decide(t, client, bracket, 1, []string{"A", "C"})

	after, err := actions.TournamentHistory(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("history grew from %d to %d on identical resubmission", len(before), len(after))
	}
}

func TestScoreOnlyChangeVoidsNothing(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})
	bracket = decide(t, client, bracket, 2, []string{"A"})
	if bracket.Status != models.StatusCompleted {
		t.Fatalf("status = %s, want completed", bracket.Status)
	}

	finals := roundMatchIDs(bracket, 2)
	score := "3-2"
	changed := []actions.MatchEntry{{
		MatchID:         finals[0].Match.ID,
		WinnerEntrantID: finals[0].Slots[0].Entrant.ID,
		Score:           &score,
	}}
	preview, err := actions.PreviewEntries(client.Context(), tournament.ID, changed)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Impacts[0].Voided) != 0 {
		t.Fatalf("score-only change voids %d results, want 0", len(preview.Impacts[0].Voided))
	}

	bracket, err = actions.ApplyEntries(client.Context(), tournament.ID, changed, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusCompleted {
		t.Fatalf("status = %s, want completed", bracket.Status)
	}
	finals = roundMatchIDs(bracket, 2)
	if finals[0].Score() != "3-2" {
		t.Fatalf("final score = %q, want 3-2", finals[0].Score())
	}
}

func TestPreviewRendersPendingWinnersAndPropagation(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	round1 := roundMatchIDs(bracket, 1)
	entries := []actions.MatchEntry{
		{MatchID: round1[0].Match.ID, WinnerEntrantID: round1[0].Slots[0].Entrant.ID},
		{MatchID: round1[1].Match.ID, WinnerEntrantID: round1[1].Slots[1].Entrant.ID},
	}

	preview, err := actions.PreviewEntries(client.Context(), tournament.ID, entries)
	if err != nil {
		t.Fatal(err)
	}
	finals := roundMatchIDs(preview.Bracket, 2)
	if finals[0].Slots[0].EntrantName() != "A" || finals[0].Slots[1].EntrantName() != "D" {
		t.Fatalf("preview final = %s vs %s, want A vs D",
			finals[0].Slots[0].EntrantName(), finals[0].Slots[1].EntrantName())
	}
	if finals[0].Entered {
		t.Fatal("preview must not mark the final as decided")
	}
	decided := roundMatchIDs(preview.Bracket, 1)
	if decided[0].WinnerName() != "A" || decided[1].WinnerName() != "D" {
		t.Fatal("preview must show the pending winners in round 1")
	}

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusSetup {
		t.Fatalf("preview must not persist anything, status = %s", bracket.Status)
	}
}

func TestPreviewChangeShowsVoidsAndRepropagation(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})
	bracket = decide(t, client, bracket, 2, []string{"A"})

	round1 := roundMatchIDs(bracket, 1)
	changed := []actions.MatchEntry{{
		MatchID:         round1[0].Match.ID,
		WinnerEntrantID: round1[0].Slots[1].Entrant.ID,
	}}
	preview, err := actions.PreviewEntries(client.Context(), tournament.ID, changed)
	if err != nil {
		t.Fatal(err)
	}
	finals := roundMatchIDs(preview.Bracket, 2)
	if finals[0].Slots[0].EntrantName() != "B" {
		t.Fatalf("preview final slot = %s, want B re-propagated", finals[0].Slots[0].EntrantName())
	}
	if finals[0].Entered {
		t.Fatal("preview must show the voided final as undecided")
	}
}

func TestUnfilledSlotBlocksEntry(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	finals := roundMatchIDs(bracket, 2)
	entries := []actions.MatchEntry{{
		MatchID:         finals[0].Match.ID,
		WinnerEntrantID: bracket.Entrants[0].ID,
	}}
	if _, err := actions.ApplyEntries(client.Context(), tournament.ID, entries, nil); err == nil {
		t.Fatal("expected an error entering a result with unfilled slots")
	}

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusSetup {
		t.Fatalf("status = %s, want setup (nothing applied)", bracket.Status)
	}
}
