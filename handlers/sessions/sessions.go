package sessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"
)

func Create(r *web.Request) *web.Response {
	return web.View("sessions.create", nil)
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/").With("status", "Signed out.")
}
