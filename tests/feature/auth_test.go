package feature_test

import (
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestUnknownGitHubLoginIsRefused(t *testing.T) {
	client := tests.New(t)
	github := client.FakeSocial(social.GitHub, &social.Profile{
		ID:            "github-1",
		Name:          "Stranger",
		Email:         "stranger@example.com",
		EmailVerified: true,
	})

	github.Get("/auth/github/callback").AssertRedirect("/login")

	client.AssertDatabaseMissing("users", db.Values{"provider_id": "github-1"})
}

func TestPreCreatedAdminCanLogInWithGitHub(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	github := client.FakeSocial(social.GitHub, &social.Profile{
		ID:            "github-2",
		Name:          admin.Name,
		Email:         admin.Email,
		EmailVerified: true,
	})

	github.Get("/auth/github/callback").AssertRedirect("/admin")

	client.Get("/admin").AssertOK()
}

func TestNonAdminRowCannotLogIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	github := client.FakeSocial(social.GitHub, &social.Profile{
		ID:            "github-3",
		Name:          user.Name,
		Email:         user.Email,
		EmailVerified: true,
	})

	github.Get("/auth/github/callback").AssertRedirect("/login")

	client.Get("/admin").AssertRedirect("/login")
}

func TestOtherProvidersAreRefused(t *testing.T) {
	client := tests.New(t)

	client.Get("/auth/google/redirect").AssertNotFound()
}
