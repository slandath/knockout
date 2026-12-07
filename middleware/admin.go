package middleware

import (
	"net/http"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"app/models"
)

func ShareAdmin(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	r = view.Share(r, "isAdmin", user.IsAdmin())
	if user != nil {
		r = view.Share(r, "currentUserName", user.Name)
	}

	return next(r)
}

func RequireAdmin(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Redirect("/login")
	}
	if !user.IsAdmin() {
		return web.Abort(http.StatusForbidden)
	}

	return next(r)
}
