package tournaments

import (
	"go.laravel.com/web"

	"app/actions"
)

type ShowPage struct {
	Bracket *actions.Bracket
}

func Show(r *web.Request) *web.Response {
	bracket, err := actions.BracketFromRoute(r, "tournament")
	if err != nil {
		return web.Fail(err)
	}

	return web.View("tournaments.show", ShowPage{Bracket: bracket})
}
