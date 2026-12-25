package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "2026_12_07_000000_create_knockout_tables", Run: createKnockoutTables},
	{Name: "2026_12_24_000000_create_pool_tables", Run: createPoolTables},
	{Name: "2026_12_25_000000_create_seed_tables", Run: createSeedTables},
}
