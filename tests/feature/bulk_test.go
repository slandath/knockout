package feature_test

import (
	"encoding/json"
	"testing"

	"uuid"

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

func TestBulkTemplateDownload(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})

	res := client.Get("/admin/t/" + tournament.ID.String() + "/bulk/template").AssertOK()
	res.AssertHeaderContains("Content-Disposition", "attachment")
	res.AssertHeaderContains("Content-Disposition", "test-cup-bulk-template.json")

	var payload struct {
		Help    string `json:"_help"`
		Results []struct {
			MatchID         string  `json:"match_id"`
			WinnerEntrantID string  `json:"winner_entrant_id"`
			Score           *string `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("template is not valid JSON: %v", err)
	}
	if payload.Help == "" {
		t.Fatal("template has no _help explanation")
	}
	if len(payload.Results) != 3 {
		t.Fatalf("template has %d results, want 3 (all matches)", len(payload.Results))
	}
	decided := 0
	placeholders := 0
	for _, r := range payload.Results {
		if r.WinnerEntrantID == "WINNER_ENTRANT_ID" {
			placeholders++
			continue
		}
		if _, err := uuid.Parse(r.WinnerEntrantID); err != nil {
			t.Fatalf("prefilled winner %q is not a UUID", r.WinnerEntrantID)
		}
		decided++
	}
	if decided != 2 || placeholders != 1 {
		t.Fatalf("want 2 prefilled winners and 1 placeholder, got %d and %d", decided, placeholders)
	}
	if _, err := actions.ParseBulkPayload([]byte(res.Body)); err == nil {
		t.Fatal("template with placeholders should not parse cleanly")
	}
}

func TestBulkGuideRenders(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	client.Get("/admin/t/" + tournament.ID.String() + "/bulk/guide").AssertOK().
		AssertSee("match_id").
		AssertSee("winner_entrant_id").
		AssertSee("atomic")

	client2 := tests.New(t)
	client2.Get("/admin/t/" + tournament.ID.String() + "/bulk/guide").AssertRedirect("/login")
}

func TestBulkTemplateRequiresAdmin(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	client.Get("/admin/t/" + tournament.ID.String() + "/bulk/template").AssertRedirect("/login")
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
