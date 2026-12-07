package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func createTournament(t *testing.T, client *laraveltest.Client, names ...string) *models.Tournament {
	t.Helper()
	tournament, err := actions.CreateTournament(client.Context(), "Test Cup", "", names)
	if err != nil {
		t.Fatal(err)
	}

	return tournament
}

func adminClient(t *testing.T) (*laraveltest.Client, *models.User) {
	t.Helper()
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))

	return client, &admin
}
