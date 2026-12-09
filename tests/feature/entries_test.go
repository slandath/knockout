package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"

	"app/actions"
	"app/models"
)

func TestEntrantRenamePropagates(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})

	names := url.Values{}
	for _, e := range bracket.Entrants {
		name := e.Name
		if name == "A" {
			name = "Alpha"
		}
		names.Set("names["+e.ID.String()+"]", name)
	}
	client.
		Post("/admin/t/"+tournament.ID.String()+"/entrants", names).
		AssertRedirect("/admin/t/" + tournament.ID.String())

	client.Get("/t/" + tournament.ID.String()).AssertOK().AssertSee("Alpha").AssertDontSee(">A<")

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	semis := roundMatchIDs(bracket, 2)
	if semis[0].Slots[0].EntrantName() != "Alpha" {
		t.Fatalf("propagated name = %s, want Alpha", semis[0].Slots[0].EntrantName())
	}
}

func TestPlacementLockedAfterResults(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})

	round1 := roundMatchIDs(bracket, 1)
	slots := url.Values{}
	for _, m := range round1 {
		for _, s := range m.Slots {
			slots.Set("slots["+s.ID+"]", s.EntrantID())
		}
	}
	client.
		Post("/admin/t/"+tournament.ID.String()+"/entrants", slots).
		AssertUnprocessable()
}

func TestRoundAliasUpdate(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	finals := roundMatchIDs(bracket, 2)

	client.
		Post("/admin/t/"+tournament.ID.String()+"/rounds/"+finals[0].Match.RoundID.String()+"/alias",
			url.Values{"alias": {"Grand Final"}}).
		AssertRedirect("/admin/t/" + tournament.ID.String())

	client.AssertDatabaseHas("rounds", db.Values{"alias": "Grand Final"})
	client.Get("/t/" + tournament.ID.String()).AssertOK().AssertSee("Grand Final")
}

func TestRoundEntryFormRoundTrip(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	round1 := roundMatchIDs(bracket, 1)

	form := url.Values{}
	for i, m := range round1 {
		prefix := "entries[" + strconv.Itoa(i) + "]"
		form.Set(prefix+"[match_id]", m.Match.ID.String())
		form.Set(prefix+"[winner_id]", m.Slots[0].EntrantID())
		form.Set(prefix+"[score]", "2-0")
	}
	roundID := round1[0].Match.RoundID.String()

	client.
		Post("/admin/t/"+tournament.ID.String()+"/rounds/"+roundID+"/entries", form).
		AssertOK().
		AssertSee("Confirm results").
		AssertSee("btn btn-danger")

	confirm := url.Values{"certify": {"on"}}
	for i, m := range round1 {
		prefix := "entries[" + strconv.Itoa(i) + "]"
		confirm.Set(prefix+"[match_id]", m.Match.ID.String())
		confirm.Set(prefix+"[winner_id]", m.Slots[0].EntrantID())
		confirm.Set(prefix+"[score]", "2-0")
	}
	client.
		Post("/admin/t/"+tournament.ID.String()+"/rounds/"+roundID+"/entries/confirm", confirm).
		AssertRedirect("/admin/t/" + tournament.ID.String())

	client.Get("/t/" + tournament.ID.String()).AssertOK().AssertSee("In progress")
}

func TestManageOpensOnlyCurrentTask(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	client.Get("/admin/t/" + tournament.ID.String()).AssertOK().
		AssertSee(`data-round="1" open`).
		AssertDontSee(`data-round="2" open`).
		AssertSee(`data-task="entrants" open`)

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	bracket = decide(t, client, bracket, 1, []string{"A", "C"})

	client.Get("/admin/t/" + tournament.ID.String()).AssertOK().
		AssertSee(`data-round="2" open`).
		AssertDontSee(`data-round="1" open`).
		AssertDontSee(`data-task="entrants" open`)
}

func TestMatchReferenceShowsIDs(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}

	round1 := roundMatchIDs(bracket, 1)
	client.Get("/admin/t/" + tournament.ID.String()).AssertOK().
		AssertSee(round1[0].Match.ID.String()).
		AssertSee(bracket.Entrants[0].ID.String()).
		AssertSee("bulk template")
}

func TestUncertifiedConfirmStaysOnPage(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	round1 := roundMatchIDs(bracket, 1)
	roundID := round1[0].Match.RoundID.String()
	form := url.Values{}
	for i, m := range round1 {
		prefix := "entries[" + strconv.Itoa(i) + "]"
		form.Set(prefix+"[match_id]", m.Match.ID.String())
		form.Set(prefix+"[winner_id]", m.Slots[0].EntrantID())
	}

	client.Post("/admin/t/"+tournament.ID.String()+"/rounds/"+roundID+"/entries/confirm", form).
		AssertUnprocessable().
		AssertSee("certify the results are correct").
		AssertSee("A")

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusSetup {
		t.Fatalf("uncertified submit must not persist, status = %s", bracket.Status)
	}
}

func TestUncertifiedBulkConfirmStaysOnPage(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	bracket, err := actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	round1 := roundMatchIDs(bracket, 1)
	payload := `{"results": [{"match_id": "` + round1[0].Match.ID.String() + `", "winner_entrant_id": "` + round1[0].Slots[0].EntrantID() + `"}]}`

	client.Post("/admin/t/"+tournament.ID.String()+"/bulk/confirm", url.Values{"payload": {payload}}).
		AssertUnprocessable().
		AssertSee("certify the results are correct")

	bracket, err = actions.LoadBracket(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bracket.Status != models.StatusSetup {
		t.Fatalf("uncertified submit must not persist, status = %s", bracket.Status)
	}
}
