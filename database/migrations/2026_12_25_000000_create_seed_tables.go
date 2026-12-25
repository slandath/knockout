package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSeedTables(ctx context.Context) error {
	err := schema.Create(ctx, "seedings", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("tournament_id").Constrained().CascadeOnDelete()
		table.Boolean("enabled")
		table.Timestamps()

		table.Unique("tournament_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "seeds", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("seeding_id").References("seedings").CascadeOnDelete()
		table.ForeignUUID("entrant_id").Constrained().CascadeOnDelete()
		table.Integer("number")
		table.Timestamps()

		table.Unique("seeding_id", "entrant_id")
	})
}
