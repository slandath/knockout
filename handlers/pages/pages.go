package pages

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type HomePage struct {
	Tournaments []actions.TournamentSummary
}

func Home(r *web.Request) *web.Response {
	tournaments, err := model.Query[models.Tournament]().
		WhereNull("deleted_at").
		OrderBy("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	page := HomePage{}
	for _, t := range tournaments {
		bracket, err := actions.LoadBracket(r, t.ID)
		if err != nil {
			return web.Fail(err)
		}
		page.Tournaments = append(page.Tournaments, actions.TournamentSummary{
			Tournament: t,
			Status:     bracket.Status,
			Champion:   bracket.Champion,
		})
	}

	return web.View("pages.home", page)
}
