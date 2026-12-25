package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	throttle "go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/handlers/entries"
	"app/handlers/pages"
	"app/handlers/pools"
	"app/handlers/seeds"
	"app/handlers/sessions"
	"app/handlers/sociallogin"
	"app/handlers/tournaments"
	"app/middleware"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", pages.Home).Name("home")
	route.Get("/t/{tournament}", tournaments.Show).Name("tournaments.show")
	route.Get("/t/{tournament}/leaderboard", pools.Leaderboard).Name("pools.leaderboard")
	route.Get("/t/{tournament}/entries/{entry}", pools.Show).Name("pools.entries.show")
	route.Get("/e/{token}", pools.Entry).Name("pools.entry")

	// Generous, because an office pool can share one address.
	route.Post("/t/{tournament}/entries", pools.Join).Name("pools.join").
		Middleware(throttle.ThrottlePerMinute(30).WithBucket("pool-join"))
	route.Post("/e/{token}/rounds/{round}", pools.SavePicks).Name("pools.picks").
		Middleware(throttle.ThrottlePerMinute(120).WithBucket("pool-picks"))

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
	adminRoutes.Post("/admin/t/{tournament}/pool", pools.Open).Name("admin.pool.open")
	adminRoutes.Post("/admin/t/{tournament}/pool/settings", pools.Update).Name("admin.pool.update")
	adminRoutes.Post("/admin/t/{tournament}/pool/lock", pools.Lock).Name("admin.pool.lock")
	adminRoutes.Post("/admin/t/{tournament}/pool/close", pools.Close).Name("admin.pool.close")
	adminRoutes.Post("/admin/t/{tournament}/pool/entries/{entry}/rename", pools.RenameEntry).Name("admin.pool.entries.rename")
	adminRoutes.Post("/admin/t/{tournament}/pool/entries/{entry}/link", pools.ReplaceLink).Name("admin.pool.entries.link")
	adminRoutes.Post("/admin/t/{tournament}/pool/entries/{entry}/remove", pools.RemoveEntry).Name("admin.pool.entries.remove")
	adminRoutes.Post("/admin/t/{tournament}/seeds", seeds.Update).Name("admin.seeds.update")
	adminRoutes.Post("/admin/t/{tournament}/seeds/enable", seeds.Enable).Name("admin.seeds.enable")
	adminRoutes.Post("/admin/t/{tournament}/seeds/disable", seeds.Disable).Name("admin.seeds.disable")
	adminRoutes.Post("/admin/t/{tournament}/seeds/place", seeds.Place).Name("admin.seeds.place")
	adminRoutes.Post("/admin/demo/reset", admin.ResetDemo).Name("admin.demo.reset")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
