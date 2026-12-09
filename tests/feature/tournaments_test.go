package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestNavbarPanel(t *testing.T) {
	client := tests.New(t)
	client.Get("/").AssertOK().
		AssertSee("nav-toggle").
		AssertSee("offcanvas").
		AssertSee("Admin sign in").
		AssertDontSee("Sign out")

	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	client.Get("/").AssertOK().
		AssertSee("Admin dashboard").
		AssertSee("Sign out").
		AssertDontSee("Admin sign in</a>")
}

func TestGuestCannotReachAdmin(t *testing.T) {
	client := tests.New(t)

	client.Get("/admin").AssertRedirect("/login")
}

func TestNonAdminCannotReachAdmin(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/admin").AssertForbidden()
}

func TestAdminCreatesTournament(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)

	client.
		Post("/admin/tournaments", url.Values{
			"name":     {"Winter Cup"},
			"entrants": {"A\nB\nC\nD"},
		}).
		AssertRedirectContains("/admin/t/")

	client.AssertDatabaseHas("tournaments", db.Values{"name": "Winter Cup"})
	client.AssertDatabaseCount("entrants", 4)

	tournament, err := model.Query[models.Tournament]().WhereEq("name", "Winter Cup").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("matches", 3)

	client.Get("/admin/t/" + tournament.ID.String()).AssertOK().AssertSee("Winter Cup")
}

func TestAdminCreateRejectsBadEntrantCount(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)

	client.
		Post("/admin/tournaments", url.Values{
			"name":     {"Bad Cup"},
			"entrants": {"A\nB\nC"},
		}).
		AssertUnprocessable()

	client.AssertDatabaseMissing("tournaments", db.Values{"name": "Bad Cup"})
}

func TestPublicHomeAndBracketShow(t *testing.T) {
	client := tests.New(t)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	client.Get("/").AssertOK().AssertSee("Test Cup")
	client.Get("/t/" + tournament.ID.String()).AssertOK().AssertSee("A").AssertSee("Setup")
}

func TestDeleteRequiresNameConfirmation(t *testing.T) {
	client, admin := adminClient(t)
	client = client.ActingAs(admin)
	tournament := createTournament(t, client, "A", "B", "C", "D")

	client.
		Post("/admin/t/"+tournament.ID.String()+"/delete", url.Values{"confirm": {"Wrong Name"}}).
		AssertUnprocessable()

	client.
		Post("/admin/t/"+tournament.ID.String()+"/delete", url.Values{"confirm": {"Test Cup"}}).
		AssertRedirect("/admin")

	client.Get("/t/" + tournament.ID.String()).AssertNotFound()
	client.Get("/").AssertOK().AssertDontSee("Test Cup")
}
