package pools

import (
	"context"
	"errors"

	"uuid"

	"go.laravel.com/web"

	"app/actions"
)

type settingsForm struct {
	LocksAt  string            `json:"locks_at"`
	TimeZone string            `json:"time_zone"`
	Points   map[string]string `json:"points"`
}

func (f settingsForm) settings() actions.PoolSettings {
	return actions.PoolSettings{LocksAt: f.LocksAt, TimeZone: f.TimeZone, Points: f.Points}
}

// manage reports the outcome of a pool change on the tournament's manage page.
func manage(r *web.Request, tournament uuid.UUID, status string, err error) *web.Response {
	if message, ok := errors.AsType[actions.UserError](err); ok {
		page, err := actions.LoadManagePage(r, tournament)
		if err != nil {
			return web.Fail(err)
		}
		page.FormError = message.Error()

		return web.View("admin.manage", page).WithStatus(422)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("admin.tournaments.show", "tournament", tournament).With("status", status)
}

func changeSettings(r *web.Request, status string, change func(context.Context, uuid.UUID, actions.PoolSettings) error) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	return manage(r, tournament, status, change(r, tournament, form.settings()))
}

func Open(r *web.Request) *web.Response {
	return changeSettings(r, "Pick'em is on.", actions.OpenPool)
}

func Update(r *web.Request) *web.Response {
	return changeSettings(r, "Pick'em settings saved.", actions.UpdatePool)
}

func changeState(r *web.Request, status string, change func(context.Context, uuid.UUID) error) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	return manage(r, tournament, status, change(r, tournament))
}

func Lock(r *web.Request) *web.Response {
	return changeState(r, "Picks are locked.", actions.LockPool)
}

func Close(r *web.Request) *web.Response {
	return changeState(r, "Pick'em is off.", actions.ClosePool)
}

func RenameEntry(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	entry, ok := routeID(r, "entry")
	if !ok {
		return web.Abort(404)
	}
	form, err := r.Bind[joinForm]()
	if err != nil {
		return web.Fail(err)
	}

	return manage(r, tournament, "Entry renamed.", actions.RenameEntry(r, tournament, entry, form.Name))
}

func RemoveEntry(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	entry, ok := routeID(r, "entry")
	if !ok {
		return web.Abort(404)
	}

	return manage(r, tournament, "Entry removed.", actions.RemoveEntry(r, tournament, entry))
}

// ReplaceLink answers with the page itself instead of redirecting, so the new
// link is never written to the session.
func ReplaceLink(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	entry, ok := routeID(r, "entry")
	if !ok {
		return web.Abort(404)
	}
	token, name, err := actions.ReplaceEntryLink(r, tournament, entry)
	if err != nil {
		return manage(r, tournament, "", err)
	}
	page, err := actions.LoadManagePage(r, tournament)
	if err != nil {
		return web.Fail(err)
	}
	page.Notice = "New private link for " + name + ". Copy it now, because it can't be shown again. The old link no longer works."
	page.EntryLink = token

	return private(web.View("admin.manage", page))
}
