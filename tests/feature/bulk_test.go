package feature_test

import (
	"testing"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestBulkUploadAppliesAtomically(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	round1 := roundMatchIDs(bracket, 1)

	payload := `{"results": [
		{"match_id": "` + round1[0].Match.ID.String() + `", "winner_entrant_id": "` + round1[0].Slots[0].Entrant.ID.String() + `", "score": "2-0"},
		{"match_id": "` + round1[1].Match.ID.String() + `", "winner_entrant_id": "00000000-0000-0000-0000-000000000000"}
	]}`
	entries, err := actions.ParseBulkPayload([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := actions.ApplyEntries(client.Context(), tournament.ID, entries, nil); err == nil {
		t.Fatal("expected an error for a winner who is not an occupant")
	}

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusSetup {
		t.Fatalf("status = %s, want setup (bulk must be all-or-nothing)", bracket.Status)
	}
}

func TestBulkUploadParsesAndValidates(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload string
		wantErr string
	}{
		{"empty", ``, "empty"},
		{"bad json", `{nope`, "invalid JSON"},
		{"no results", `{"results": []}`, "no results"},
		{"bad match id", `{"results": [{"match_id": "x", "winner_entrant_id": "y"}]}`, "invalid match_id"},
		{"repeat match", `{"results": [{"match_id": "00000000-0000-0000-0000-000000000001", "winner_entrant_id": "00000000-0000-0000-0000-000000000002"}, {"match_id": "00000000-0000-0000-0000-000000000001", "winner_entrant_id": "00000000-0000-0000-0000-000000000002"}]}`, "repeats a match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := actions.ParseBulkPayload([]byte(tc.payload))
			if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestBulkUploadHappyPath(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	round1 := roundMatchIDs(bracket, 1)

	payload := `{"results": [
		{"match_id": "` + round1[0].Match.ID.String() + `", "winner_entrant_id": "` + round1[0].Slots[0].Entrant.ID.String() + `", "score": "2-0"},
		{"match_id": "` + round1[1].Match.ID.String() + `", "winner_entrant_id": "` + round1[1].Slots[1].Entrant.ID.String() + `"}
	]}`
	entries, err := actions.ParseBulkPayload([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := actions.PreviewEntries(client.Context(), tournament.ID, entries)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Total != 2 {
		t.Fatalf("preview total = %d, want 2", preview.Total)
	}

	bracket, err = actions.ApplyEntries(client.Context(), tournament.ID, entries, nil)
	if err != nil {
		t.Fatal(err)
	}
	finals := roundMatchIDs(bracket, 2)
	if finals[0].Slots[0].EntrantName() != "A" || finals[0].Slots[1].EntrantName() != "D" {
		t.Fatalf("final = %s vs %s, want A vs D",
			finals[0].Slots[0].EntrantName(), finals[0].Slots[1].EntrantName())
	}
	if bracket.Status != models.StatusInProgress {
		t.Fatalf("status = %s, want in_progress", bracket.Status)
	}
}
