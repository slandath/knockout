package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/database/seeders"
	"app/models"
	"app/tests"
)

func poolSettings(t *testing.T, client *laraveltest.Client, tournament uuid.UUID, points ...int) actions.PoolSettings {
	t.Helper()
	settings := actions.PoolSettings{
		LocksAt:  client.Now().UTC().Add(24 * time.Hour).Format("2006-01-02T15:04"),
		TimeZone: "UTC",
		Points:   map[string]string{},
	}
	for i, rv := range mustBracket(t, client, tournament).Rounds {
		n := 1 << i
		if len(points) > 0 {
			n = points[i]
		}
		settings.Points[rv.Round.ID.String()] = strconv.Itoa(n)
	}

	return settings
}

func mustBracket(t *testing.T, client *laraveltest.Client, tournament uuid.UUID) *actions.Bracket {
	t.Helper()
	bracket, err := actions.LoadBracket(client.Context(), tournament)
	if err != nil {
		t.Fatal(err)
	}

	return bracket
}

func openPool(t *testing.T, client *laraveltest.Client, names ...string) *models.Tournament {
	t.Helper()
	tournament := createTournament(t, client, names...)
	if err := actions.OpenPool(client.Context(), tournament.ID, poolSettings(t, client, tournament.ID)); err != nil {
		t.Fatal(err)
	}

	return tournament
}

func join(t *testing.T, client *laraveltest.Client, tournament uuid.UUID, name string) string {
	t.Helper()
	token, err := actions.JoinPool(client.Context(), tournament, name)
	if err != nil {
		t.Fatal(err)
	}

	return token
}

// pickWinners saves one round of picks by entrant name.
func pickWinners(t *testing.T, client *laraveltest.Client, token string, round int, winners ...string) ([]actions.ClearedPick, error) {
	t.Helper()
	entry, err := actions.PrivateEntry(client.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	choices := map[uuid.UUID]uuid.UUID{}
	for i, m := range entry.Rounds[round-1].Matches {
		if i >= len(winners) {
			break
		}
		for _, s := range m.Slots {
			if s.Name() == winners[i] {
				choices[m.Match.ID] = s.Entrant.ID
			}
		}
		if _, ok := choices[m.Match.ID]; !ok {
			t.Fatalf("round %d match %d has no %s", round, i+1, winners[i])
		}
	}

	return actions.SavePicks(client.Context(), token, round, choices)
}

func fillBracket(t *testing.T, client *laraveltest.Client, token string, rounds ...[]string) {
	t.Helper()
	for i, winners := range rounds {
		if _, err := pickWinners(t, client, token, i+1, winners...); err != nil {
			t.Fatal(err)
		}
	}
}

func standings(t *testing.T, client *laraveltest.Client, tournament uuid.UUID) string {
	t.Helper()
	board, err := actions.LoadLeaderboard(client.Context(), tournament)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, s := range board.Ranked {
		rows = append(rows, fmt.Sprintf("%d %s %d/%d", s.Rank, s.Name, s.Points, s.Correct))
	}
	for _, s := range board.Forfeited {
		rows = append(rows, "forfeited "+s.Name)
	}

	return strings.Join(rows, ", ")
}

func assertStandings(t *testing.T, client *laraveltest.Client, tournament uuid.UUID, want string) {
	t.Helper()
	if got := standings(t, client, tournament); got != want {
		t.Fatalf("standings = %s, want %s", got, want)
	}
}

func TestScriptedPoolWalkthrough(t *testing.T) {
	client, admin := adminClient(t)
	client.FreezeSecond()
	tournament := createTournament(t, client, "A", "B", "C", "D", "E", "F", "G", "H")
	path := "/t/" + tournament.ID.String()
	adminPath := "/admin" + path

	client.Get(path).AssertOK().AssertDontSee("Join and make picks")
	settings := poolSettings(t, client, tournament.ID)
	form := url.Values{"locks_at": {settings.LocksAt}, "time_zone": {"UTC"}}
	for id, n := range settings.Points {
		form.Set("points["+id+"]", n)
	}
	adminBrowser := client.NewBrowser().ActingAs(admin)
	adminBrowser.Get(adminPath).AssertOK().AssertSee("Open picks")
	adminBrowser.Post(adminPath+"/pool", form).AssertRedirect(adminPath)

	brackets := map[string][][]string{
		"Ann": {{"A", "C", "E", "G"}, {"A", "E"}, {"A"}},
		"Bob": {{"A", "C", "E", "H"}, {"C", "E"}, {"E"}},
		"Cat": {{"B", "D", "F", "H"}, {"B", "F"}, {"B"}},
	}
	for _, name := range []string{"Ann", "Bob", "Cat"} {
		player := client.NewBrowser()
		player.Get(path).AssertOK().AssertSee("Join and make picks")
		link := player.WithoutRedirects().Post(path+"/entries", url.Values{"name": {name}}).Header.Get("Location")
		token := link[strings.LastIndex(link, "/")+1:]
		for i, winners := range brackets[name] {
			entry, err := actions.PrivateEntry(client.Context(), token)
			if err != nil {
				t.Fatal(err)
			}
			picks := url.Values{}
			for j, m := range entry.Rounds[i].Matches {
				for _, s := range m.Slots {
					if s.Name() == winners[j] {
						picks.Set("picks["+m.Match.ID.String()+"]", s.Entrant.ID.String())
					}
				}
			}
			player.Post(fmt.Sprintf("/e/%s/rounds/%d", token, i+1), picks).AssertRedirect("/e/" + token)
		}
		player.Get("/e/"+token).AssertOK().AssertSee("Complete").
			AssertHeader("Referrer-Policy", "no-referrer").AssertHeader("X-Robots-Tag", "noindex")
	}

	client.Get(path).AssertOK().AssertSee("3 entries so far").AssertDontSee("Ann")
	adminBrowser.Post(adminPath+"/pool/lock", nil).AssertRedirect(adminPath)

	assertStandings(t, client, tournament.ID, "1 Ann 0/0, 1 Bob 0/0, 1 Cat 0/0")
	bracket := decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"A", "C", "E", "G"})
	assertStandings(t, client, tournament.ID, "1 Ann 4/4, 2 Bob 3/3, 3 Cat 0/0")
	bracket = decide(t, client, bracket, 2, []string{"C", "E"})
	assertStandings(t, client, tournament.ID, "1 Bob 7/5, 2 Ann 6/5, 3 Cat 0/0")
	decide(t, client, bracket, 3, []string{"E"})
	assertStandings(t, client, tournament.ID, "1 Bob 11/6, 2 Ann 6/5, 3 Cat 0/0")

	client.Get(path).AssertOK().AssertSee("Pick'em leaderboard")
	client.Get(path + "/leaderboard").AssertOK().AssertSee("Bob").AssertSee("11")
}

func TestFull64EntrantBracketThroughForms(t *testing.T) {
	client := tests.New(t)
	names := make([]string, 64)
	for i := range names {
		names[i] = fmt.Sprintf("Entrant %d", i+1)
	}
	token := join(t, client, openPool(t, client, names...).ID, "Ann")
	for round := range 6 {
		entry, err := actions.PrivateEntry(client.Context(), token)
		if err != nil {
			t.Fatal(err)
		}
		picks := url.Values{}
		for _, m := range entry.Rounds[round].Matches {
			picks.Set("picks["+m.Match.ID.String()+"]", m.Slots[1].Entrant.ID.String())
		}
		client.Post(fmt.Sprintf("/e/%s/rounds/%d", token, round+1), picks).AssertOK().AssertSee("Picks saved.")
	}
	client.AssertDatabaseCount("picks", 63)
	client.Get("/e/" + token).AssertOK().AssertSee("Every pick is in").AssertDontSee("<script")
}

func TestCorrectedResultsRescore(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B", "C", "D")
	fillBracket(t, client, join(t, client, tournament.ID, "Ann"), []string{"A", "C"}, []string{"A"})
	fillBracket(t, client, join(t, client, tournament.ID, "Bob"), []string{"B", "C"}, []string{"B"})
	if err := actions.LockPool(client.Context(), tournament.ID); err != nil {
		t.Fatal(err)
	}

	bracket := decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"A", "C"})
	bracket = decide(t, client, bracket, 2, []string{"A"})
	assertStandings(t, client, tournament.ID, "1 Ann 4/3, 2 Bob 1/1")

	decide(t, client, bracket, 1, []string{"B", "C"})
	assertStandings(t, client, tournament.ID, "1 Bob 2/2, 2 Ann 1/1")
}

func TestAdminSeesScoresAndTheWinner(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := openPool(t, client, "A", "B", "C", "D")
	path := "/admin/t/" + tournament.ID.String()
	fillBracket(t, client, join(t, client, tournament.ID, "Ann"), []string{"B", "D"}, []string{"B"})
	fillBracket(t, client, join(t, client, tournament.ID, "Bob"), []string{"A", "C"}, []string{"A"})
	fillBracket(t, client, join(t, client, tournament.ID, "Cat"), []string{"A", "C"}, []string{"A"})
	join(t, client, tournament.ID, "Dee")
	client.Get(path).AssertOK().AssertDontSee("<th>Points</th>")

	if err := actions.LockPool(client.Context(), tournament.ID); err != nil {
		t.Fatal(err)
	}
	bracket := decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"A", "C"})
	client.Get(path).AssertOK().AssertSee("<th>Points</th>").AssertDontSee("Winner: Bob")

	decide(t, client, bracket, 2, []string{"A"})
	client.Get(path).AssertOK().AssertSee("Winner: Bob, Cat · 4 points")
	page, err := actions.LoadManagePage(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, e := range page.Pool.Entries {
		rows = append(rows, fmt.Sprintf("%d %s %d", e.Rank, e.Name, e.Points))
	}
	if got, want := strings.Join(rows, ", "), "1 Bob 4, 1 Cat 4, 3 Ann 0, 0 Dee 0"; got != want {
		t.Fatalf("entries = %s, want %s", got, want)
	}
}

func TestTiesShareRankAfterCorrectPicks(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")
	if err := actions.OpenPool(client.Context(), tournament.ID, poolSettings(t, client, tournament.ID, 1, 1)); err != nil {
		t.Fatal(err)
	}
	fillBracket(t, client, join(t, client, tournament.ID, "Ann"), []string{"A", "D"}, []string{"A"})
	fillBracket(t, client, join(t, client, tournament.ID, "Bob"), []string{"A", "C"}, []string{"C"})
	fillBracket(t, client, join(t, client, tournament.ID, "Cat"), []string{"B", "D"}, []string{"D"})
	if err := actions.LockPool(client.Context(), tournament.ID); err != nil {
		t.Fatal(err)
	}
	bracket := decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"A", "C"})
	decide(t, client, bracket, 2, []string{"A"})
	assertStandings(t, client, tournament.ID, "1 Ann 2/2, 1 Bob 2/2, 3 Cat 0/0")
}

func TestIncompleteEntriesAreForfeited(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B", "C", "D")
	fillBracket(t, client, join(t, client, tournament.ID, "Done"), []string{"B", "D"}, []string{"B"})
	join(t, client, tournament.ID, "Empty")
	undone := join(t, client, tournament.ID, "Undone")
	fillBracket(t, client, undone, []string{"A", "C"}, []string{"A"})
	cleared, err := pickWinners(t, client, undone, 1, "B")
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared) != 1 || cleared[0].String() != "Final match 1 (A)" {
		t.Fatalf("cleared = %v, want the final pick of A", cleared)
	}
	client.Get("/e/" + undone).AssertOK().AssertSee("Incomplete").AssertSee("1 pick to go")

	if err := actions.LockPool(client.Context(), tournament.ID); err != nil {
		t.Fatal(err)
	}
	decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"B", "C"})
	assertStandings(t, client, tournament.ID, "1 Done 1/1, forfeited Empty, forfeited Undone")
	client.Get("/t/" + tournament.ID.String() + "/leaderboard").AssertOK().AssertSee("Forfeited")
	client.Get("/e/" + undone).AssertOK().AssertSee("so it doesn't score")
}

func TestClearedPicksAreListedOnThePage(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B", "C", "D")
	token := join(t, client, tournament.ID, "Ann")
	fillBracket(t, client, token, []string{"A", "C"}, []string{"A"})
	first := roundMatchIDs(mustBracket(t, client, tournament.ID), 1)[0]

	client.Post("/e/"+token+"/rounds/1", url.Values{"picks[" + first.Match.ID.String() + "]": {first.Slots[1].EntrantID()}}).
		AssertSee("were cleared: Final match 1 (A)")
}

func TestPicksMustFitThePlayersBracket(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B", "C", "D")
	token := join(t, client, tournament.ID, "Ann")
	bracket := mustBracket(t, client, tournament.ID)
	first, second := roundMatchIDs(bracket, 1)[0], roundMatchIDs(bracket, 1)[1]
	final := roundMatchIDs(bracket, 2)[0]
	other := createTournament(t, client, "X", "Y")
	foreign := roundMatchIDs(mustBracket(t, client, other.ID), 1)[0]
	fillBracket(t, client, token, []string{"A", "C"})

	for name, attempt := range map[string]struct {
		round int
		match uuid.UUID
		pick  uuid.UUID
	}{
		"eliminated entrant":   {2, final.Match.ID, first.Slots[1].Entrant.ID},
		"entrant from another": {1, first.Match.ID, second.Slots[0].Entrant.ID},
		"wrong round":          {1, final.Match.ID, first.Slots[0].Entrant.ID},
		"other tournament":     {1, foreign.Match.ID, foreign.Slots[0].Entrant.ID},
	} {
		if _, err := actions.SavePicks(client.Context(), token, attempt.round, map[uuid.UUID]uuid.UUID{attempt.match: attempt.pick}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	client.AssertDatabaseCount("picks", 2)
}

func TestPicksCloseAtTheLockTime(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B", "C", "D")
	token := join(t, client, tournament.ID, "Ann")
	entry, err := actions.PrivateEntry(client.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	match := entry.Rounds[0].Matches[0]

	client.Travel(25 * time.Hour)
	client.Post("/e/"+token+"/rounds/1", url.Values{"picks[" + match.Match.ID.String() + "]": {match.Slots[0].Entrant.ID.String()}})
	client.AssertDatabaseEmpty("picks")
	client.Post("/t/"+tournament.ID.String()+"/entries", url.Values{"name": {"Late"}}).AssertUnprocessable()
	client.AssertDatabaseMissing("pool_entries", db.Values{"name": "Late"})
	if err := actions.UpdatePool(client.Context(), tournament.ID, poolSettings(t, client, tournament.ID)); err == nil {
		t.Fatal("a locked pool was reopened")
	}
}

func TestOpenPoolBlocksResultsAndPlacements(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := openPool(t, client, "A", "B")
	path := "/admin/t/" + tournament.ID.String()
	match := roundMatchIDs(mustBracket(t, client, tournament.ID), 1)[0]
	round := path + "/rounds/" + match.Match.RoundID.String() + "/entries"
	manual := url.Values{"entries[0][match_id]": {match.Match.ID.String()}, "entries[0][winner_id]": {match.Slots[0].EntrantID()}, "certify": {"on"}}
	bulk := url.Values{"payload": {fmt.Sprintf(`{"results":[{"match_id":%q,"winner_entrant_id":%q}]}`, match.Match.ID, match.Slots[0].EntrantID())}, "certify": {"on"}}

	client.Post(round, manual).AssertUnprocessable()
	client.Post(round+"/confirm", manual).AssertUnprocessable().AssertSee("while picks are open")
	client.Post(path+"/bulk", bulk).AssertUnprocessable()
	client.Post(path+"/bulk/confirm", bulk).AssertUnprocessable()
	client.AssertDatabaseEmpty("results")

	swap := map[string]string{match.Slots[0].ID: match.Slots[1].EntrantID(), match.Slots[1].ID: match.Slots[0].EntrantID()}
	if err := actions.ReassignSlots(client.Context(), tournament.ID, swap); err == nil {
		t.Fatal("placements moved while picks were open")
	}
	client.Post(path+"/entrants", url.Values{"names[" + match.Slots[0].EntrantID() + "]": {"Alpha"}}).AssertRedirect(path)

	token := join(t, client, tournament.ID, "Ann")
	client.Post(path+"/pool/close", nil).AssertRedirect(path)
	client.Get("/e/" + token).AssertNotFound()
	if err := actions.ReassignSlots(client.Context(), tournament.ID, swap); err == nil {
		t.Fatal("placements moved while the pool had an entry")
	}
	entry, err := actions.LoadManagePage(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(path+"/pool/entries/"+entry.Pool.Entries[0].ID.String()+"/remove", nil).AssertRedirect(path)
	if err := actions.ReassignSlots(client.Context(), tournament.ID, swap); err != nil {
		t.Fatal(err)
	}
}

func TestPoolReturnsLockedAfterResults(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B")
	token := join(t, client, tournament.ID, "Ann")
	fillBracket(t, client, token, []string{"A"})
	if err := actions.ClosePool(client.Context(), tournament.ID); err != nil {
		t.Fatal(err)
	}
	decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"A"})
	if err := actions.OpenPool(client.Context(), tournament.ID, actions.PoolSettings{}); err != nil {
		t.Fatal(err)
	}
	assertStandings(t, client, tournament.ID, "1 Ann 1/1")
	if _, err := pickWinners(t, client, token, 1, "B"); err == nil {
		t.Fatal("a pick changed after the result was known")
	}
}

func TestPoolCannotOpenAfterResults(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")
	decide(t, client, mustBracket(t, client, tournament.ID), 1, []string{"A", "C"})
	if err := actions.OpenPool(client.Context(), tournament.ID, poolSettings(t, client, tournament.ID)); err == nil {
		t.Fatal("a pool opened after results were entered")
	}
}

func TestPicksStayPrivateUntilTheLock(t *testing.T) {
	client, admin := adminClient(t)
	tournament := openPool(t, client, "Alder", "Birch")
	token := join(t, client, tournament.ID, "Ann")
	fillBracket(t, client, token, []string{"Birch"})
	page, err := actions.LoadManagePage(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := "/t/" + tournament.ID.String()
	entryPath := path + "/entries/" + page.Pool.Entries[0].ID.String()

	for _, viewer := range []*laraveltest.Client{client.NewBrowser(), client.NewBrowser().ActingAs(admin)} {
		viewer.Get(path + "/leaderboard").AssertNotFound()
		viewer.Get(entryPath).AssertNotFound()
	}
	client.NewBrowser().ActingAs(admin).Get("/admin" + path).AssertOK().AssertSee("Ann").AssertSee("1 of 1").AssertDontSee("slot-pick")

	client.Travel(25 * time.Hour)
	client.NewBrowser().Get(path + "/leaderboard").AssertOK().AssertSee("Ann")
	client.NewBrowser().Get(entryPath).AssertOK().AssertSee("slot-pick")
}

func TestAdminReplacesALostLink(t *testing.T) {
	client, admin := adminClient(t)
	tournament := openPool(t, client, "A", "B")
	old := join(t, client, tournament.ID, "Ann")
	page, err := actions.LoadManagePage(client.Context(), tournament.ID)
	if err != nil {
		t.Fatal(err)
	}
	entryPath := "/admin/t/" + tournament.ID.String() + "/pool/entries/" + page.Pool.Entries[0].ID.String()
	client.AssertDatabaseMissing("pool_entries", db.Values{"token_hash": old})

	client.NewBrowser().Post(entryPath+"/link", nil).AssertRedirect("/login")
	client.Get("/e/" + old).AssertOK()
	client.NewBrowser().ActingAs(admin).Post(entryPath+"/link", nil).AssertOK().AssertSee("New private link for Ann")
	client.Get("/e/" + old).AssertNotFound()
	if _, err := actions.SavePicks(client.Context(), old, 1, nil); err == nil {
		t.Fatal("the old link still saves picks")
	}
}

func TestEntryNames(t *testing.T) {
	client := tests.New(t)
	tournament := openPool(t, client, "A", "B")
	join(t, client, tournament.ID, "  Ann   Lee ")
	client.AssertDatabaseHas("pool_entries", db.Values{"name": "Ann Lee"})
	for _, name := range []string{"ann lee", "", "   ", strings.Repeat("x", 41)} {
		if _, err := actions.JoinPool(client.Context(), tournament.ID, name); err == nil {
			t.Errorf("name %q was accepted", name)
		}
	}
	client.Post("/t/"+tournament.ID.String()+"/entries", url.Values{"name": {"ANN LEE"}}).
		AssertUnprocessable().AssertSee("already taken").AssertSee("ANN LEE")
}

func TestJoiningIsRateLimited(t *testing.T) {
	client := tests.New(t)
	client.Freeze()
	tournament := openPool(t, client, "A", "B")
	browser := client.WithoutRedirects()
	for i := range 30 {
		browser.Post("/t/"+tournament.ID.String()+"/entries", url.Values{"name": {fmt.Sprintf("Player %d", i)}})
	}
	browser.Post("/t/"+tournament.ID.String()+"/entries", url.Values{"name": {"One more"}}).AssertStatus(429)
	client.AssertDatabaseCount("pool_entries", 30)
}

func TestPlayersCannotManageThePool(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	tournament := openPool(t, client, "A", "B")
	client.ActingAs(&user).Post("/admin/t/"+tournament.ID.String()+"/pool/lock", nil).AssertForbidden()
}

func TestDemoHasAFinishedLeaderboard(t *testing.T) {
	client := tests.New(t)
	if err := seeders.SeedDemoTournament(client.Context()); err != nil {
		t.Fatal(err)
	}
	tournament, err := db.SelectOne[models.Tournament](client.Context(), "select * from tournaments where name = ?", seeders.DemoTournamentName)
	if err != nil {
		t.Fatal(err)
	}
	assertStandings(t, client, tournament.ID, "1 Avery 12/7, 2 Blake 7/5, 3 Casey 2/2, forfeited Morgan")
}
