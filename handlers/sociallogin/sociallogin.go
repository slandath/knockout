package sociallogin

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Redirect(r *web.Request) *web.Response {
	if social.Provider(r.PathValue("provider")) != social.GitHub {
		return web.Abort(404)
	}

	return social.Redirect(r, social.GitHub)
}

func Callback(r *web.Request) *web.Response {
	profile, err := social.User(r, social.Provider(r.PathValue("provider")))
	if errors.Is(err, social.ErrDenied) {
		return web.Redirect("/login")
	}
	if err != nil {
		return web.Fail(err)
	}

	user, err := findAdmin(r, profile)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Redirect("/login").With("status", "This sign-in is not authorized for Knockout administration.")
	}

	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntended("/admin")
}

func findAdmin(ctx context.Context, profile *social.Profile) (*models.User, error) {
	linked, err := model.Query[models.User]().
		WhereEq("provider", profile.Provider).
		WhereEq("provider_id", profile.ID).
		First(ctx)
	if err == nil {
		if !linked.IsAdmin() {
			return nil, nil
		}
		return &linked, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	email := profile.VerifiedEmail()
	if email == "" {
		return nil, nil
	}

	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !user.IsAdmin() {
		return nil, nil
	}

	if user.Provider == nil {
		values := db.Values{"provider": profile.Provider, "provider_id": profile.ID}
		if user.EmailVerifiedAt == nil {
			values["email_verified_at"] = date.Now(ctx)
		}
		if err := model.Update(ctx, &user, values); err != nil {
			return nil, err
		}
	}

	return &user, nil
}
