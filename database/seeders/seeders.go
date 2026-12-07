package seeders

import (
	"context"

	laravel "go.laravel.com"
)

var All = []laravel.Seeder{
	{Name: "demo", Run: demo},
}

func demo(ctx context.Context) error {
	return SeedDemoTournament(ctx)
}
