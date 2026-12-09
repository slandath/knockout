package feature_test

import (
	"testing"

	"app/actions"
	"app/models"
	"app/tests"
)

func roundMatchIDs(bracket *actions.Bracket, position int) []actions.MatchView {
	for _, r := range bracket.Rounds {
		if r.Round.Position == position {
			return r.Matches
		}
	}

	return nil
}

func TestScriptedTournamentWalkthrough(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D", "E", "F", "G", "H")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusSetup {
		t.Fatalf("status = %s, want setup", bracket.Status)
	}

	quarterfinals := roundMatchIDs(bracket, 1)
	if len(quarterfinals) != 4 {
		t.Fatalf("round 1 has %d matches, want 4", len(quarterfinals))
	}
	var round1 []actions.MatchEntry
	for _, m := range quarterfinals {
		winner := m.Slots[0].Entrant
		score := "2-0"
		round1 = append(round1, actions.MatchEntry{MatchID: m.Match.ID, WinnerEntrantID: winner.ID, Score: &score})
	}
	if _, err := actions.ApplyEntries(client.Context(), tournament.ID, round1, nil); err != nil {
		t.Fatal(err)
	}

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusInProgress {
		t.Fatalf("status = %s, want in_progress", bracket.Status)
	}
	semifinals := roundMatchIDs(bracket, 2)
	wantSemis := [][]string{{"A", "C"}, {"E", "G"}}
	for i, m := range semifinals {
		var got []string
		for _, s := range m.Slots {
			got = append(got, s.EntrantName())
		}
		if got[0] != wantSemis[i][0] || got[1] != wantSemis[i][1] {
			t.Fatalf("semifinal %d = %v, want %v", i+1, got, wantSemis[i])
		}
	}

	var round2 []actions.MatchEntry
	for _, m := range semifinals {
		round2 = append(round2, actions.MatchEntry{MatchID: m.Match.ID, WinnerEntrantID: m.Slots[0].Entrant.ID})
	}
	if _, err := actions.ApplyEntries(client.Context(), tournament.ID, round2, nil); err != nil {
		t.Fatal(err)
	}

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	finals := roundMatchIDs(bracket, 3)
	if len(finals) != 1 {
		t.Fatalf("final round has %d matches, want 1", len(finals))
	}
	if finals[0].Slots[0].EntrantName() != "A" || finals[0].Slots[1].EntrantName() != "E" {
		t.Fatalf("final = %s vs %s, want A vs E",
			finals[0].Slots[0].EntrantName(), finals[0].Slots[1].EntrantName())
	}

	var round3 []actions.MatchEntry
	round3 = append(round3, actions.MatchEntry{MatchID: finals[0].Match.ID, WinnerEntrantID: finals[0].Slots[0].Entrant.ID})
	if _, err := actions.ApplyEntries(client.Context(), tournament.ID, round3, nil); err != nil {
		t.Fatal(err)
	}

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusCompleted {
		t.Fatalf("status = %s, want completed", bracket.Status)
	}
	if bracket.Champion == nil || bracket.Champion.Name != "A" {
		t.Fatalf("champion = %+v, want A", bracket.Champion)
	}

	history, err := actions.TournamentHistory(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 7 {
		t.Fatalf("history has %d rows, want 7", len(history))
	}

	client.Get("/t/" + tournament.ID.String()).AssertOK().AssertSee("Champion: A").
		AssertSee("round-2").AssertSee("round-final")
}
