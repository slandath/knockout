package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPoolTables(ctx context.Context) error {
	err := schema.Create(ctx, "pools", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("tournament_id").Constrained().CascadeOnDelete()
		table.Boolean("enabled")
		table.Timestamp("locks_at")
		table.String("time_zone")
		table.Timestamps()

		table.Unique("tournament_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "pool_rounds", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("pool_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("round_id").Constrained().CascadeOnDelete()
		table.Integer("points")
		table.Timestamps()

		table.Unique("pool_id", "round_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "pool_entries", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("pool_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("name").Length(40)
		table.String("token_hash").Length(64).Nullable().Unique()
		table.Timestamp("deleted_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	// Partial, so a removed entry frees its name for someone else.
	_, err = db.Exec(ctx, "create unique index pool_entries_pool_id_name_unique on pool_entries (pool_id, lower(name)) where deleted_at is null")
	if err != nil {
		return err
	}

	return schema.Create(ctx, "picks", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("pool_entry_id").References("pool_entries").CascadeOnDelete()
		table.ForeignUUID("match_id").References("matches").CascadeOnDelete()
		table.ForeignUUID("entrant_id").References("entrants").CascadeOnDelete()
		table.Timestamps()

		table.Unique("pool_entry_id", "match_id")
	})
}
