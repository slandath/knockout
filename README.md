# Knockout

Knockout is a generic single-elimination bracket results engine: a custom
server-rendered bracket display, admin result entry, and public viewing.
Basketball is the first use case, but the schema stays sport-neutral
(a name slot, never a team-with-a-logo or a rated player).

Seeds (ranking numbers and placement) and pick'em (entries, picks, scoring,
leaderboards) are optional layers on this engine, not part of V1.

## Scope (V1)

- Tournaments with generated single-elimination trees (2–128 entrants,
  sizes 2, 4, 8, 16, 32, 64, 128; no byes, no other formats).
- Admin result entry round by round, with preview plus dry-run re-render
  and certify before anything that clears downstream results is applied.
- Bulk results upload (JSON file or paste) through the same
  preview-and-certify gate; all results land or none do.
- Public homepage listing every tournament plus one shareable bracket
  view per tournament.
- Seeded demo tournament ("Demo Cup") showing the full shape.
- Admin-only GitHub login (single admin, set via a manual database
  update). Everything else is public and logged-out.

## Seeds

Tick **Seed this tournament** when creating one to list entrants from strongest
to weakest. They are numbered in that order and placed so the top seeds meet as
late as possible. For an existing tournament, turn seeds on under **Add-ons** on
its manage page, where you can also edit the numbers. Seeds are display only and
never affect results or scoring.

## Pick'em layer

An optional layer, switched on per tournament from its manage page before the
first result:

- Players join with a display name and get a private link. No account needed.
- They predict the whole bracket, one round at a time, until picks lock.
- Results stay closed while picks are open. After the lock, every entry and
  the leaderboard are public, and scores follow the current results.
- Entries left unfinished at the lock are forfeited.

## Run it

Requirements: Go 1.27+, Node 22+, Postgres.

```sh
cp .env.example .env
go run . key:generate
go run . migrate
go run . db:seed   # demo tournament
npm run build
go run . serve
```

Open http://localhost:8000. Health check: `/up`.

Run the tests (needs a local Postgres the user can create databases on):

```sh
go test ./...
```

## Deploy

See [RAILWAY.md](RAILWAY.md). One
image, one web service, one Postgres plugin. The entrypoint runs
`./app migrate --force` before serving.

## Spec

The build contract lives in
[specs/knockout.md](specs/knockout.md),
including the clarification decisions accepted before the build. The pick'em
layer is specified in [specs/pickem.md](specs/pickem.md) and seeds in
[specs/seeds.md](specs/seeds.md).
