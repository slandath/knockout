package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"uuid"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func createSeeded(t *testing.T, client *laraveltest.Client, names ...string) *models.Tournament {
	t.Helper()
	tournament, err := actions.CreateSeededTournament(client.Context(), "Seeded Cup", "", names)
	if err != nil {
		t.Fatal(err)
	}

	return tournament
}

// seedForm fills the Seeds section from numbers keyed by entrant name.
func seedForm(bracket *actions.Bracket, numbers map[string]string) url.Values {
	form := url.Values{}
	for _, e := range bracket.Entrants {
		if number, ok := numbers[e.Name]; ok {
			form.Set("seeds["+e.ID.String()+"]", number)
		}
	}

	return form
}

// fieldLine lists the first round as "name:seed" in slot order.
func fieldLine(bracket *actions.Bracket) string {
	var field []string
	for _, m := range bracket.Rounds[0].Matches {
		for _, s := range m.Slots {
			field = append(field, fmt.Sprintf("%s:%d", s.EntrantName(), s.Seed))
		}
	}

	return strings.Join(field, " ")
}

func assertField(t *testing.T, client *laraveltest.Client, tournament uuid.UUID, want string) {
	t.Helper()
	if got := fieldLine(mustBracket(t, client, tournament)); got != want {
		t.Fatalf("field = %s, want %s", got, want)
	}
}

func seedMarkup(seed int, name string) string {
	return fmt.Sprintf(`<span class="seed"><span class="sr-only">seed </span>%d</span>
<span class="slot-name">%s</span>`, seed, name)
}

func TestSeededTournamentsPlaceEverySize(t *testing.T) {
	client := tests.New(t)
	for _, size := range actions.ValidSizes() {
		names := make([]string, size)
		for i := range names {
			names[i] = "Rank " + strconv.Itoa(i+1)
		}
		bracket := mustBracket(t, client, createSeeded(t, client, names...).ID)

		position := map[int]int{}
		for i, m := range bracket.Rounds[0].Matches {
			if sum := m.Slots[0].Seed + m.Slots[1].Seed; sum != size+1 {
				t.Fatalf("size %d match %d seeds sum to %d", size, i+1, sum)
			}
			for j, s := range m.Slots {
				if s.EntrantName() != "Rank "+strconv.Itoa(s.Seed) {
					t.Fatalf("size %d: %s has seed %d", size, s.EntrantName(), s.Seed)
				}
				position[s.Seed] = i*2 + j
			}
		}
		if len(position) != size {
			t.Fatalf("size %d placed %d seeds", size, len(position))
		}
		if position[1]*2/size == position[2]*2/size {
			t.Fatalf("size %d: seeds 1 and 2 share a half", size)
		}
		if size < 4 {
			continue
		}
		quarters := map[int]bool{}
		for seed := 1; seed <= 4; seed++ {
			quarters[position[seed]*4/size] = true
		}
		if len(quarters) != 4 {
			t.Fatalf("size %d: the top four share a quarter", size)
		}
	}
}

func TestAdminCreatesSeededTournament(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	form := url.Values{"name": {"Ranked Cup"}, "entrants": {"A\nB\nC\nD\nE\nF\nG\nH"}, "seeded": {"on"}}
	client.Post("/admin/tournaments", form)

	tournament, err := model.Query[models.Tournament]().WhereEq("name", "Ranked Cup").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	assertField(t, client, tournament.ID, "A:1 H:8 D:4 E:5 B:2 G:7 C:3 F:6")

	form.Set("entrants", "A\nB\nC")
	client.Post("/admin/tournaments", form).
		AssertStatus(422).AssertSee(`name="seeded" value="on" checked`).AssertSee("A\nB\nC</textarea>")
}

func TestTournamentsStartWithoutSeeds(t *testing.T) {
	client, admin := adminClient(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")
	assertField(t, client, tournament.ID, "A:0 B:0 C:0 D:0")
	client.Get("/t/" + tournament.ID.String()).AssertOK().AssertDontSee(`class="seed"`)
	client.ActingAs(admin).Get("/admin/t/" + tournament.ID.String()).AssertOK().
		AssertSee("Add-ons").AssertSee("Turn on seeds").AssertDontSee("Save seeds").AssertDontSee(`class="seed"`)
}

func TestSeedsOnAnExistingTournament(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")
	path := "/admin/t/" + tournament.ID.String() + "/seeds"
	bracket := mustBracket(t, client, tournament.ID)

	client.Post(path, seedForm(bracket, map[string]string{"A": "1"})).AssertStatus(422).AssertSee("Turn on seeds first.")
	client.Post(path+"/enable", nil).AssertSee("Seeds are on.").AssertSee(`data-task="seeds" open`)
	assertField(t, client, tournament.ID, "A:0 B:0 C:0 D:0")

	client.Post(path, seedForm(bracket, map[string]string{"A": "4", "B": " 1 ", "C": "1", "D": ""})).
		AssertSee("Seeds saved.").
		AssertSee("Used more than once: 1.").
		AssertSee("Missing: 2, 3.").
		AssertDontSee("Place entrants by seed</button>")
	assertField(t, client, tournament.ID, "A:4 B:1 C:1 D:0")

	for _, bad := range []string{"0", "129", "-1", "1.5", "one"} {
		client.Post(path, seedForm(bracket, map[string]string{"A": "2", "B": bad})).
			AssertStatus(422).
			AssertSee("whole numbers from 1 to 128").
			AssertSee(`value="` + bad + `"`)
	}
	client.Post(path, url.Values{"seeds[" + uuid.New().String() + "]": {"1"}}).AssertStatus(422)
	client.Post(path+"/place", nil).AssertStatus(422).AssertSee("Missing: 2, 3.")
	assertField(t, client, tournament.ID, "A:4 B:1 C:1 D:0")

	client.Post(path+"/disable", nil).AssertSee("Seeds are off.")
	client.Get("/t/" + tournament.ID.String()).AssertDontSee(`class="seed"`)
	client.Post(path+"/enable", nil)
	assertField(t, client, tournament.ID, "A:4 B:1 C:1 D:0")

	client.Post(path, seedForm(bracket, map[string]string{"C": "2", "D": "3"}))
	assertField(t, client, tournament.ID, "A:4 B:1 C:2 D:3")
	client.Post(path+"/place", nil).AssertSee("Entrants placed by seed.")
	assertField(t, client, tournament.ID, "B:1 A:4 C:2 D:3")
	if err := actions.UpdateEntrantNames(client.Context(), tournament.ID, map[string]string{bracket.Entrants[0].ID.String(): bracket.Entrants[0].Name + "2"}); err != nil {
		t.Fatal(err)
	}
	if got := fieldLine(mustBracket(t, client, tournament.ID)); strings.Contains(got, ":0") {
		t.Fatalf("a rename lost a seed: %s", got)
	}
}

func TestPlacingBySeedIsRefusedOnceTheFieldIsFixed(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)

	started := createSeeded(t, client, "A", "B", "C", "D")
	bracket := mustBracket(t, client, started.ID)
	decide(t, client, bracket, 1, []string{"A", "B"})
	path := "/admin/t/" + started.ID.String() + "/seeds"
	client.Post(path+"/place", nil).AssertStatus(422).AssertSee("once a result is entered")
	client.Post(path, seedForm(bracket, map[string]string{"A": "9"})).AssertSee("Seeds saved.")

	pooled := createSeeded(t, client, "A", "B", "C", "D")
	if err := actions.OpenPool(client.Context(), pooled.ID, poolSettings(t, client, pooled.ID)); err != nil {
		t.Fatal(err)
	}
	path = "/admin/t/" + pooled.ID.String() + "/seeds"
	client.Post(path+"/place", nil).AssertStatus(422).AssertSee("fixed by the pick&#39;em pool")
	client.Post(path, seedForm(mustBracket(t, client, pooled.ID), map[string]string{"A": "9"})).AssertSee("Seeds saved.")
	assertField(t, client, pooled.ID, "A:9 D:4 B:2 C:3")
}

func TestSeedsShowWhereverEntrantsDo(t *testing.T) {
	client, admin := adminClient(t)
	tournament := createSeeded(t, client, "Ash", "Bay", "Cedar", "Dune")
	public := "/t/" + tournament.ID.String()
	manage := "/admin" + public
	if err := actions.OpenPool(client.Context(), tournament.ID, poolSettings(t, client, tournament.ID)); err != nil {
		t.Fatal(err)
	}
	token := join(t, client, tournament.ID, "Pat")
	fillBracket(t, client, token, []string{"Ash", "Bay"}, []string{"Bay"})
	entry, err := actions.PrivateEntry(client.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if s := entry.Rounds[1].Matches[0].Slots[1]; s.Name() != "Bay" || s.Seed != 2 {
		t.Fatalf("picked finalist = %s seed %d", s.Name(), s.Seed)
	}
	client.Get("/e/" + token).AssertOK().AssertSee(seedMarkup(2, "Bay"))
	if err := actions.LockPool(client.Context(), tournament.ID); err != nil {
		t.Fatal(err)
	}
	client.Get(public + "/entries/" + entry.Entry.ID.String()).AssertOK().AssertSee(seedMarkup(2, "Bay"))

	client = client.ActingAs(admin)
	bracket := mustBracket(t, client, tournament.ID)
	form := url.Values{}
	for i, m := range bracket.Rounds[0].Matches {
		form.Set(fmt.Sprintf("entries[%d][match_id]", i), m.Match.ID.String())
		form.Set(fmt.Sprintf("entries[%d][winner_id]", i), m.Slots[0].EntrantID())
	}
	client.Get(manage).AssertOK().AssertSee("Dune (seed 4)</option>").AssertSee("seed </span>4</span>\nDune")
	preview := client.Post(manage+"/rounds/"+bracket.Rounds[0].Round.ID.String()+"/entries", form).AssertOK()
	if n := strings.Count(preview.Body, seedMarkup(1, "Ash")); n != 2 {
		t.Fatalf("Ash's seed shows %d times in the preview, want 2", n)
	}

	bracket = decide(t, client, bracket, 1, []string{"Ash", "Bay"})
	if s := bracket.Rounds[1].Matches[0].Slots; s[0].Seed != 1 || s[1].Seed != 2 {
		t.Fatalf("finalists have seeds %d and %d", s[0].Seed, s[1].Seed)
	}
	page := client.Get(public).AssertOK()
	if n := strings.Count(page.Body, seedMarkup(1, "Ash")); n != 2 {
		t.Fatalf("Ash's seed shows %d times on the bracket, want 2", n)
	}
}

func TestOnlyTheAdminChangesSeeds(t *testing.T) {
	client := tests.New(t)
	tournament := createSeeded(t, client, "A", "B")
	player := client.Create(factories.User)
	path := "/admin/t/" + tournament.ID.String() + "/seeds"
	form := seedForm(mustBracket(t, client, tournament.ID), map[string]string{"A": "9"})
	for _, action := range []string{"", "/enable", "/disable", "/place"} {
		client.Post(path+action, form)
	}
	client = client.ActingAs(&player)
	for _, action := range []string{"", "/enable", "/disable", "/place"} {
		client.Post(path+action, form).AssertForbidden()
	}
	assertField(t, client, tournament.ID, "A:1 B:2")
}
