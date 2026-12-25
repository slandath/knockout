package admin

import (
	"strings"

	"uuid"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/database/seeders"
	"app/models"
)

type DashboardPage struct {
	Tournaments []actions.TournamentSummary
}

func dashboardPage(r *web.Request) (DashboardPage, error) {
	tournaments, err := model.Query[models.Tournament]().
		WhereNull("deleted_at").
		OrderBy("created_at").
		Get(r)
	if err != nil {
		return DashboardPage{}, err
	}

	page := DashboardPage{}
	for _, t := range tournaments {
		bracket, err := actions.LoadBracket(r, t.ID)
		if err != nil {
			return DashboardPage{}, err
		}
		page.Tournaments = append(page.Tournaments, actions.TournamentSummary{
			Tournament: t,
			Status:     bracket.Status,
			Champion:   bracket.Champion,
		})
	}

	return page, nil
}

func Dashboard(r *web.Request) *web.Response {
	page, err := dashboardPage(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("admin.dashboard", struct {
		DashboardPage
		Form      newTournamentForm
		FormError string
	}{DashboardPage: page})
}

type newTournamentForm struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Entrants    string `json:"entrants"`
	Seeded      bool   `json:"seeded"`
}

func StoreTournament(r *web.Request) *web.Response {
	form, err := r.Bind[newTournamentForm]()
	if err != nil {
		return web.Fail(err)
	}

	lines := strings.Split(form.Entrants, "\n")
	names := make([]string, 0, len(lines))
	for _, line := range lines {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}

	create := actions.CreateTournament
	if form.Seeded {
		create = actions.CreateSeededTournament
	}
	tournament, err := create(r, form.Name, form.Description, names)
	if err != nil {
		return dashboardWithForm(r, form, err.Error())
	}

	return web.Redirect("/admin/t/" + tournament.ID.String())
}

func DashboardWithError(r *web.Request, message string) *web.Response {
	return dashboardWithForm(r, newTournamentForm{}, message)
}

func dashboardWithForm(r *web.Request, form newTournamentForm, message string) *web.Response {
	page, err := dashboardPage(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("admin.dashboard", struct {
		DashboardPage
		Form      newTournamentForm
		FormError string
	}{page, form, message}).WithStatus(422)
}

func managePage(r *web.Request, formError string) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	page, err := actions.LoadManagePage(r, tournament)
	if err != nil {
		return web.Fail(err)
	}
	page.FormError = formError

	res := web.View("admin.manage", page)
	if formError != "" {
		return res.WithStatus(422)
	}

	return res
}

func Manage(r *web.Request) *web.Response {
	return managePage(r, "")
}

type entrantsForm struct {
	Names map[string]string `json:"names"`
	Slots map[string]string `json:"slots"`
}

func UpdateEntrants(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[entrantsForm]()
	if err != nil {
		return web.Fail(err)
	}

	if len(form.Names) > 0 {
		if err := actions.UpdateEntrantNames(r, tournament, form.Names); err != nil {
			return managePage(r, err.Error())
		}
	}
	if len(form.Slots) > 0 {
		if err := actions.ReassignSlots(r, tournament, form.Slots); err != nil {
			return managePage(r, err.Error())
		}
	}

	return web.Redirect("/admin/t/" + tournament.String())
}

type roundForm struct {
	Alias string `json:"alias"`
}

func UpdateRound(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	roundID, err := uuid.Parse(r.PathValue("round"))
	if err != nil {
		return managePage(r, "Unknown round.")
	}

	form, err := r.Bind[roundForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SetRoundAlias(r, tournament, roundID, form.Alias); err != nil {
		return managePage(r, err.Error())
	}

	return web.Redirect("/admin/t/" + tournament.String())
}

type deleteForm struct {
	Confirm string `json:"confirm"`
}

func DestroyTournament(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[deleteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SoftDeleteTournament(r, tournament, form.Confirm); err != nil {
		return managePage(r, err.Error())
	}

	return web.Redirect("/admin").With("status", "Tournament deleted.")
}

func ResetDemo(r *web.Request) *web.Response {
	if err := seeders.ResetDemoTournament(r); err != nil {
		return DashboardWithError(r, err.Error())
	}

	return web.Redirect("/admin").With("status", "Demo tournament reset.")
}
