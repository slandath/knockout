package tournaments

import (
	"go.laravel.com/web"

	"app/actions"
)

type ShowPage struct {
	Bracket   *actions.Bracket
	Pool      actions.PoolSummary
	JoinName  string
	JoinError string
}

func Show(r *web.Request) *web.Response {
	return showPage(r, "", "")
}

func ShowWithJoinError(r *web.Request, message, name string) *web.Response {
	return showPage(r, message, name).WithStatus(422)
}

func showPage(r *web.Request, joinError, joinName string) *web.Response {
	bracket, err := actions.BracketFromRoute(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	pool, err := actions.LoadPoolSummary(r, bracket.Tournament.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("tournaments.show", ShowPage{Bracket: bracket, Pool: pool, JoinName: joinName, JoinError: joinError})
}
