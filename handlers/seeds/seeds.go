package seeds

import (
	"errors"

	"uuid"

	"go.laravel.com/web"

	"app/actions"
)

func respond(r *web.Request, tournament uuid.UUID, status string, input map[string]string, err error) *web.Response {
	if message, ok := errors.AsType[actions.UserError](err); ok {
		page, err := actions.LoadManagePage(r, tournament)
		if err != nil {
			return web.Fail(err)
		}
		page.FormError = message.Error()
		page.Seeds.Open = true
		page.Seeds.Keep(input)

		return web.View("admin.manage", page).WithStatus(422)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("admin.tournaments.show", "tournament", tournament).
		With("status", status).
		With("addon", "seeds")
}

func Enable(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	return respond(r, tournament, "Seeds are on.", nil, actions.SetSeedsEnabled(r, tournament, true))
}

func Disable(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	return respond(r, tournament, "Seeds are off.", nil, actions.SetSeedsEnabled(r, tournament, false))
}

type seedsForm struct {
	Seeds map[string]*string `json:"seeds"`
}

func Update(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[seedsForm]()
	if err != nil {
		return web.Fail(err)
	}

	seeds := make(map[string]string, len(form.Seeds))
	for entrant, number := range form.Seeds {
		seeds[entrant] = ""
		if number != nil {
			seeds[entrant] = *number
		}
	}

	return respond(r, tournament, "Seeds saved.", seeds, actions.SaveSeeds(r, tournament, seeds))
}

func Place(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	return respond(r, tournament, "Entrants placed by seed.", nil, actions.PlaceBySeed(r, tournament))
}
