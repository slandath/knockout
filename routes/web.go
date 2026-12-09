package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/handlers/entries"
	"app/handlers/pages"
	"app/handlers/sessions"
	"app/handlers/sociallogin"
	"app/handlers/tournaments"
	"app/middleware"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", pages.Home).Name("home")
	route.Get("/t/{tournament}", tournaments.Show).Name("tournaments.show")

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Get("/auth/{provider}/redirect", sociallogin.Redirect)
		route.Get("/auth/{provider}/callback", sociallogin.Callback)
	})

	signedIn := route.Middleware(auth.Authenticate{})
	signedIn.Post("/logout", sessions.Destroy).Name("logout")

	adminRoutes := route.Middleware(auth.Authenticate{}, web.MiddlewareFunc(middleware.RequireAdmin))
	adminRoutes.Get("/admin", admin.Dashboard).Name("admin.dashboard")
	adminRoutes.Post("/admin/tournaments", admin.StoreTournament).Name("admin.tournaments.store")
	adminRoutes.Get("/admin/t/{tournament}", admin.Manage).Name("admin.tournaments.show")
	adminRoutes.Post("/admin/t/{tournament}/rounds/{round}/entries", entries.Preview).Name("admin.entries.preview")
	adminRoutes.Post("/admin/t/{tournament}/rounds/{round}/entries/confirm", entries.Confirm).Name("admin.entries.confirm")
	adminRoutes.Post("/admin/t/{tournament}/bulk", entries.BulkPreview).Name("admin.bulk.preview")
	adminRoutes.Post("/admin/t/{tournament}/bulk/confirm", entries.BulkConfirm).Name("admin.bulk.confirm")
	adminRoutes.Get("/admin/t/{tournament}/bulk/template", entries.BulkTemplate).Name("admin.bulk.template")
	adminRoutes.Get("/admin/t/{tournament}/bulk/guide", entries.BulkGuide).Name("admin.bulk.guide")
	adminRoutes.Post("/admin/t/{tournament}/entrants", admin.UpdateEntrants).Name("admin.entrants.update")
	adminRoutes.Post("/admin/t/{tournament}/rounds/{round}/alias", admin.UpdateRound).Name("admin.rounds.update")
	adminRoutes.Post("/admin/t/{tournament}/delete", admin.DestroyTournament).Name("admin.tournaments.destroy")
	adminRoutes.Post("/admin/demo/reset", admin.ResetDemo).Name("admin.demo.reset")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
