# Knockout — ground-up single-elimination bracket app

**Status:** Final (accepted 2026-12-03)
**Date started:** 2026-12-03

## Goal

Build Knockout, a brand new single-elimination bracket application in Laravel Go, from the ground
up — no Bracketry, no port of bballBracket. V1 is a generic tournament-results engine: custom
server-rendered bracket display, admin result entry, public viewing, seeded demo tournament, live
on Railway. Gamification (entries, picks, scoring, prediction UI) is a later layer, not V1.

## Non-goals (V1)

- No Bracketry library or any third-party bracket renderer.
- No basketball-specific (or any sport-specific) modeling: no logos/mascots, no seeds-vs-ratings
  distinction, no play-ins, no byes, no sets/series, no draws, no group stages.
- No picks, entries, scoring, leaderboards, or prediction UI.
- No live/real-time scores or feeds; batch admin entry only.
- No user accounts beyond admin; no Discord; no roles/bans.
- No trademarked names or assets (NCAA, March Madness, Sweet Sixteen, Elite Eight, Final Four,
  NCAA.com logos). Generic round names from day one.

## Settled decisions

1. **Name/location:** `knockout`, a sister directory to `bballbracket`. README states the app is for
   single-elimination-style competitions.
2. **Sports scope:** generic bracket engine, not basketball-specific. Basketball is the first use
   case; abstractions must accommodate other sports/competitions.
3. **Trademark posture:** as in non-goals; verified against current template data which bakes in
   NCAA-owned round names and hotlinked NCAA.com SVGs — neither carries over.
4. **Stack:** Laravel Go from day one (greenfield, no port, no Bracketry).
5. **bballBracket fate:** its Laravel refactor spec is abandoned; the repo stays as-is (running
   artifact + reference, never converted). Knockout succeeds it; mtgPrice spec unaffected.
6. **V1 shape:** backend underpinnings only, no sport quirks. Specificity layers on later.
7. **V1 deliverable:** tournament results display — custom server-rendered bracket renderer, admin
   result entry, public viewing. Backend + API + bracket UI.
8. **Update model:** batch updates, no live feed. Server-rendered snapshots. Real-time interactive
   bracket deferred (revisits component architecture when it arrives).
9. **No picks in V1** (see non-goals); gamification is a later layer on this engine.
10. **V1 data core:** tournaments → rounds → matches → 2 slots → results, plus admin entry.
11. **V1 auth:** admin-only — GitHub via `auth/social`, admin flag, everything else public.
    Changed after V1 by `specs/pickem.md`: optional player sign-in (owner decision, 2026-12-24).
12. **V1 scope:** through live Railway deploy (web service + Postgres, `/up` health check,
    `migrate --force`). V1 must be usable for a real tournament.
13. **V1 verification:** Go test suite (CRUD, progression logic, admin gating, public views) + an
    end-to-end walkthrough of a small scripted tournament (e.g. 8 entrants, results entered round
    by round, bracket shows the right winners). No walkthrough-only sign-off.
14. **Seeded demo tournament:** V1 ships template/placeholder data modeling a complete tournament
    (rounds, matches, results) so a new admin sees the full shape immediately — a guide, not an
    empty app.
15. **Results-entry mechanism:** round-at-a-time admin forms (one save per round, winners picked from
    current slot occupants); unfilled slots block entry; automatic winner propagation; changing a
    result re-propagates and voids dependent downstream results with an explicit confirmation listing
    what will be cleared. Winner required; score is an optional uninterpreted display string. Plain
    form posts, idempotent, covered by the test suite.
16. **Bulk results upload:** one-shot JSON upload (file or paste) using the same per-match schema as
    the single-entry path, validated identically and applied atomically — all results land or none
    do, with a per-item error report. Same propagation/invalidation rules as manual entry. Covers
    post-hoc digital recording of a completed tournament. Both paths wrap one shared
    validation-and-propagation core.
17. **Bracket rendering:** semantic HTML (tournament > round > match > slot) styled with CSS only —
    no SVG, canvas, or drawing libraries. Server resolves slot occupants before rendering; views stay
    dumb. Connectors via pseudo-elements on fixed card geometry (fixed heights + ellipsis; geometry
    discipline is a rule, not a suggestion). Three slot states (winner/loser/TBD), two match states
    (result entered/pending). Responsive = horizontal scroll with sticky round headers, page chrome
    fixed. Score strings display-only.

## Candidate sports/competitions (brainstorm — pull shared traits into V1, defer quirks)

- **Basketball (NCAA-style):** 64 slots (68 teams with play-in), seeded teams with names + logos,
  flat per-pick scoring. Quirks: play-in games, trademarked round names, logo assets.
- **Tennis:** 128/64/32-player draws, seeds, individuals (no logos), sets-based results.
  Quirks: byes, qualifiers/lucky losers, best-of-3 vs best-of-5, third-place playoffs (Olympics).
- **Chess:** individuals, ratings (Elo) instead of seeds, 2-player matches. Quirks: draws,
  tiebreak formats (rapid/blitz/armageddon), color allocation.
- **Soccer (World Cup-style):** group stage feeding knockout — out of scope for single-elim V1,
  but the engine shouldn't make group-fed brackets impossible later.
- **Esports:** teams or individuals, online, bo3/bo5/bo7 series. Quirks: map vetoes, patches.
- **Office pools:** same bracket, many entries per user? (bballBracket allowed one bracket per user
  per template — revisit at gamification time.)

Shared traits in V1: tournaments → rounds → matches → 2 slots; results with winners; admin enters
results; public viewing. Deferred to gamification layer: entries with per-match picks, scoring,
leaderboards, entry privacy, user accounts beyond admin.

## Constraints

- Go 1.27+, Node 22.18+, Postgres (framework floor). No queues/scheduler in V1 (nothing periodic).
- Framework is pre-release: `go.mod` still carries `replace => ../go-framework`. Until a tagged release,
  the Railway Dockerfile must vendor/copy the framework (same handling as the mtgPrice port spec).
- `SERVER_HOST=0.0.0.0` with `SERVER_PORT` mapped from Railway's `PORT`; `/up` health check;
  `./app migrate --force` in the deploy sequence.
- Entrant representation must stay neutral in V1 (a name slot, not a team-with-logo or a rated
  player) so no sport's quirks leak into the schema.

## Risks

- **Framework churn:** pre-release APIs may shift under a greenfield build. Mitigation: pin revisions,
  keep the framework surface small (views, routing, auth/social, models — no Inertia).
- **Renderer quality:** a custom bracket renderer is the most visible V1 surface and has no reference
  implementation. Mitigation: seeded demo tournament makes regressions visible; tests pin progression.
- **Over-abstraction:** designing for five sports with one use case. Mitigation: generic shapes, one
  concrete sport; quirks list above is a checklist, not a build list.
- **Gamification retrofit:** picks/scoring must fit the V1 schema later. Mitigation: V1 match/result
  model keeps stable IDs and winner semantics the gamification layer will key off — call this out
  in review before V1 schema freezes.

## Done means (V1)

- [x] New repo builds to one binary (`npm run build` + `go build`) with `public/` + `storage/` alongside.
- [x] Admin can create a tournament, define rounds/matches/entrants, enter results round by round;
  public bracket views show correct progression — all covered by Go tests.
- [x] Scripted-tournament walkthrough passes (small bracket, results per round, right winners shown).
- [x] Seeded demo tournament present on fresh deploy; a new admin sees the full shape immediately.
  Seeding is the one-time `./app db:seed` step in `RAILWAY.md`, not part of the entrypoint
  (agent decision, PR #11).
- [x] Railway deployment live: web service, Postgres, `/up` health check, secrets set (`APP_KEY`,
  `DATABASE_URL`, GitHub OAuth creds).
- [x] README states single-elimination scope; no trademarked names or hotlinked assets anywhere.
  This covers third-party logos and images; the pinned Primer CSS and the icon font load from
  CDNs by design, see `DESIGN.md` (agent decision, PR #11).

## Deferred (explicitly not V1)

- Gamification layer: entries, picks, scoring, leaderboards, entry privacy, prediction selector UI.
- User accounts beyond admin; Discord login; roles/bans.
- Live/real-time scores and interactive bracket updates.
- Sport-specific modeling (logos, seeds/ratings, play-ins, byes, sets/series, draws, groups).
- Second-sport proof of the abstraction.

## Framework findings (verified against go-framework docs, shared with other specs)

- `auth/social` supports GitHub (+ Google, Microsoft); anything else 404s unless the app adds it as
  an `OAuth2` provider (verified in v0.1.2).
- Sessions, encrypted cookies, CSRF, validation, `/up` health route are primitives.
- Authorization = abilities/policies (needed at gamification time, not V1 beyond the admin flag).

## Clarification decisions (accepted 2026-12-07)

Recorded from Q&A before build. These refine the settled decisions above.

1. **Entrants:** separate table with UUID primary key, name-only (no seeds; changed after V1 by `specs/seeds.md`, which adds optional seeds outside the entrants table). Display alias is changeable at any time; renames propagate to all rounds.
2. **IDs:** UUID primary keys on every table (unguessable public URLs, stable IDs for the later gamification layer).
3. **Bracket creation:** tournament creation generates the full pre-linked match tree from the entrant count. Admin only names entrants into round-one slots. No manual match wiring.
4. **Sizes:** standard single-elimination sizes only (2, 4, 8, 16, 32, 64, 128). Max 128 entrants. Anything else rejected at creation.
5. **Byes:** none in V1. Every first-round slot must hold a named entrant; any empty slot blocks result entry rather than auto-advancing.
6. **Progression links:** deterministic positional inference baked in at generation time (winners of matches 1+2 feed next-round match 1, etc.). Links are between matches/slots, never entrants, so pre-play entrant swaps cannot break wiring.
7. **Pre-play placement:** admin may move entrants between first-round slots until the first result is entered. Placement locks on first result with an explicit warning plus a visible tournament status.
8. **Tournament status:** `setup` (placements editable) → `in_progress` (locked) → `completed` (champion decided). Derived automatically from results in both directions (voiding the final drops back to `in_progress`).
9. **Result changes:** preview listing of everything that will be cleared/voided plus a dry-run re-render the admin must certify before final submit. Applies to both manual entry and bulk upload.
10. **Bulk upload:** stays in V1, gated by the same preview-and-certify flow. Nothing is applied until confirmed.
11. **Score:** optional plain-text display string, max 7 characters, escaped on display, stored via parameterized queries.
12. **Round names:** default `Round 1, Round 2, … Final`, each round with an optional custom alias.
13. **Audit:** each result records who entered it and when, visible to the admin. Full per-match change history is kept (negligible size at V1 scale; cap later if ever needed).
14. **Deletes:** soft-deletes only, hidden from public but recoverable. Applies to tournaments including ones with results and to the demo seed.
15. **Seeded demo:** small completed example (e.g. 8 entrants, all results filled) showing the full shape. Deletable/resettable by the admin.
16. **Auth:** exactly one admin in V1, set via manual database update. GitHub login is admin-only; everyone else browses logged-out and public. Changed after V1 by `specs/pickem.md`: players may optionally sign in with GitHub or Discord (owner decision, 2026-12-24).
17. **API:** no JSON API in V1. Server-rendered pages with form posts only (bulk upload sends JSON inside a form post).
18. **Public surface:** public homepage listing all tournaments plus one shareable bracket view per tournament.
19. **Verification:** Go test suite plus an automated scripted-tournament walkthrough script (not a manual checklist).
20. **Framework:** build against `laravel/go` (docs at laravel.com/go/docs); pin the revision at build start.
21. **Railway:** operator supplies secrets (`APP_KEY`, `DATABASE_URL`, GitHub OAuth creds); builder does the Railway project, services, and deploy wiring.
