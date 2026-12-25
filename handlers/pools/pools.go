package pools

import (
	"errors"
	"strconv"
	"strings"

	"uuid"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/tournaments"
)

func routeID(r *web.Request, param string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(param))

	return id, err == nil
}

// private keeps an entry's secret link out of referrers, caches and search
// engines.
func private(res *web.Response) *web.Response {
	return res.
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Cache-Control", "no-store").
		WithHeader("X-Robots-Tag", "noindex")
}

type joinForm struct {
	Name string `json:"name"`
}

func Join(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[joinForm]()
	if err != nil {
		return web.Fail(err)
	}

	token, err := actions.JoinPool(r, tournament, form.Name)
	if message, ok := errors.AsType[actions.UserError](err); ok {
		return tournaments.ShowWithJoinError(r, message.Error(), form.Name)
	}
	if err != nil {
		return web.Fail(err)
	}

	return private(web.RedirectRoute("pools.entry", "token", token))
}

type EntryPage struct {
	Entry     *actions.EntryView
	Token     string
	Round     *actions.PickRound
	FormError string
}

func Entry(r *web.Request) *web.Response {
	position, _ := strconv.Atoi(r.URL.Query().Get("round"))

	return private(entryPage(r, position, ""))
}

func entryPage(r *web.Request, position int, formError string) *web.Response {
	token := r.PathValue("token")
	entry, err := actions.PrivateEntry(r, token)
	if err != nil {
		return web.Fail(err)
	}
	if entry.State == actions.PoolLocked {
		return web.RedirectRoute("pools.entries.show", "tournament", entry.Tournament.ID, "entry", entry.Entry.ID)
	}

	res := web.View("pools.entry", EntryPage{Entry: entry, Token: token, Round: selectRound(entry.Rounds, position), FormError: formError})
	if formError != "" {
		return res.WithStatus(422)
	}

	return res
}

func selectRound(rounds []actions.PickRound, position int) *actions.PickRound {
	for i := range rounds {
		if rounds[i].Round.Position == position {
			return &rounds[i]
		}
	}
	for i := range rounds {
		if rounds[i].Missing() > 0 {
			return &rounds[i]
		}
	}

	return &rounds[len(rounds)-1]
}

type picksForm struct {
	Picks map[string]string `json:"picks"`
}

func SavePicks(r *web.Request) *web.Response {
	position, err := strconv.Atoi(r.PathValue("round"))
	if err != nil {
		return web.Abort(404)
	}
	form, err := r.Bind[picksForm]()
	if err != nil {
		return private(web.Fail(err))
	}
	choices := make(map[uuid.UUID]uuid.UUID, len(form.Picks))
	for match, entrant := range form.Picks {
		matchID, matchErr := uuid.Parse(match)
		entrantID, entrantErr := uuid.Parse(entrant)
		if matchErr != nil || entrantErr != nil {
			return private(entryPage(r, position, "One of those picks isn't valid. Try again."))
		}
		choices[matchID] = entrantID
	}

	token := r.PathValue("token")
	cleared, err := actions.SavePicks(r, token, position, choices)
	if message, ok := errors.AsType[actions.UserError](err); ok {
		return private(entryPage(r, position, message.Error()))
	}
	if err != nil {
		return private(web.Fail(err))
	}

	res := web.RedirectRoute("pools.entry", "token", token).With("status", "Picks saved.")
	if len(cleared) > 0 {
		labels := make([]string, len(cleared))
		for i, pick := range cleared {
			labels[i] = pick.String()
		}
		res = res.With("cleared", strings.Join(labels, ", "))
	}

	return private(res)
}

type LeaderboardPage struct {
	Board *actions.Leaderboard
}

func Leaderboard(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	board, err := actions.LoadLeaderboard(r, tournament)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("pools.leaderboard", LeaderboardPage{Board: board})
}

type ShowPage struct {
	Entry *actions.EntryView
}

func Show(r *web.Request) *web.Response {
	tournament, err := actions.TournamentFromRouteID(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}
	entryID, ok := routeID(r, "entry")
	if !ok {
		return web.Abort(404)
	}
	entry, err := actions.PublicEntry(r, tournament, entryID)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("pools.show", ShowPage{Entry: entry})
}
