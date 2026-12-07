package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createKnockoutTables(ctx context.Context) error {
	err := schema.Create(ctx, "tournaments", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("name")
		table.Text("description").Nullable()
		table.Timestamp("deleted_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "entrants", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("tournament_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Timestamps()

		table.Index("tournament_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "rounds", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("tournament_id").Constrained().CascadeOnDelete()
		table.Integer("position")
		table.String("name")
		table.String("alias").Nullable()
		table.Timestamps()

		table.Unique("tournament_id", "position")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "matches", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("tournament_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("round_id").References("rounds").CascadeOnDelete()
		table.Integer("position")
		table.ForeignUUID("next_match_id").Nullable()
		table.SmallInteger("next_slot").Nullable()
		table.Timestamps()

		table.Unique("round_id", "position")
		table.Index("tournament_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "slots", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("match_id").Constrained().CascadeOnDelete()
		table.SmallInteger("position")
		table.ForeignUUID("entrant_id").Nullable().References("entrants").NullOnDelete()
		table.ForeignUUID("source_match_id").Nullable()
		table.Timestamps()

		table.Unique("match_id", "position")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "results", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("match_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("winner_entrant_id").References("entrants").RestrictOnDelete()
		table.String("score").Length(7).Nullable()
		table.ForeignUUID("entered_by_id").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("match_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "result_histories", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("match_id").References("matches").CascadeOnDelete()
		table.ForeignUUID("winner_entrant_id").Nullable().References("entrants").NullOnDelete()
		table.String("score").Length(7).Nullable()
		table.ForeignUUID("entered_by_id").Nullable().References("users").NullOnDelete()
		table.String("action").Length(16)
		table.Timestamp("created_at").UseCurrent()
	})
}
