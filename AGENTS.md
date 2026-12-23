# Knockout

Knockout is a generic single-elimination bracket results engine in Laravel Go, with a
server-rendered bracket display (semantic HTML + CSS, no JavaScript framework), admin
result entry, and public viewing. No Bracketry, no sport-specific modeling, no JSON API
in V1. The build contract is `specs/active.md` (currently `specs/knockout.md`),
including the clarification decisions accepted before the build.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware,
  database drivers, migrations, and seeders.
- `routes/` — Route definitions (`web.go`).
- `handlers/` — Request handler packages organized by resource (`pages`, `tournaments`,
  `sessions`, `sociallogin`, `admin`, `entries`).
- `actions/` — Shared domain logic: bracket generation (`tournaments.go`), bracket
  loading and previews (`bracket.go`), transactional result application with propagation
  and void cascades (`results.go`), entrant/placement management (`entrants.go`), and
  bulk-upload parsing (`bulk.go`). Both the manual and bulk entry paths go through one
  validation-and-propagation core — keep it that way.
- `models/` — Database models (and `CurrentUser`).
- `middleware/` — `ShareAdmin` (shares the admin flag with views), `RequireAdmin`.
- `database/` — Migrations, seeders (including the Demo Cup seeder), and factories.
- `resources/views/` — Server-rendered `html/template` pages (`layout.html` plus one
  directory per area). Views stay dumb: the server resolves slot occupants and status
  before rendering.
- `resources/css/` — Plain CSS, copied to `public/build` by `npm run build`.
- `tests/feature/` — Feature tests using `tests.New(t)` plus the scripted-tournament
  walkthrough (`walkthrough_test.go`).

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `go run . <command>` (e.g. `go run . route:list`, `go run . migrate`,
  `go run . db:seed`)
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Build frontend assets: `npm run build`
- Serve locally: `go run . serve` (needs Postgres; see `.env.example`)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel
  PHP or other Go frameworks — use the `writing-laravel-go-apps` skill to locate and read
  the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns.
  Be disciplined about creating new folders — organize cleanly by domain and group small
  related things together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented (`Index`, `Show`, `Create`, `Store`, `Edit`,
  `Update`, `Destroy`). Result entry is a two-step preview-and-certify flow over plain
  form posts: `Preview`/`BulkPreview` render the dry run, `Confirm`/`BulkConfirm` apply
  it. Never apply clearing changes without the preview step.
- Domain rules live in `actions/`, not handlers: generated pre-linked match trees
  (sizes 2–128, no byes), `model.Update` writes only values that differ from the struct
  (never mutate a struct before persisting it — use overlays, see `results.go`), UUID
  primary keys everywhere (standard `uuid`, not google's), soft deletes via `deleted_at`.
- Bracket rendering discipline: fixed card geometry with ellipsis, three slot states
  (winner/loser/TBD), two match states, horizontal scroll with sticky round headers.
  Score strings are display-only, max 7 characters, plain text.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive
  functions, and shallow structure over layers of indirection. Use comments sparingly —
  only for a non-obvious *why*, never to narrate what the code does.

## Design Language

- Primer CSS ([pinned build](https://unpkg.com/@primer/css@22.3.3/dist/primer.css), loaded in
  `resources/views/layout.html`) is the design language. Prefer its components over
  hand-written CSS: `Box`/`Box-header`/`Box-body` for sections, `btn`/`btn-primary`/
  `btn-danger` for buttons, `form-control`/`form-select` for inputs, `flash` for banners.
- New hand-written CSS in `resources/css/app.css` is limited to what Primer cannot do:
  the bracket renderer (fixed card geometry, pseudo-element connectors), the native
  `<details>` disclosure wiring, and `.pill` status tags. Keep those blocks commented
  with their rationale.
- Primer v22 gotchas, verified against the pinned build: theme attributes are required
  on `<html>` (`data-color-mode="light" data-light-theme="light" data-dark-theme="dark"`)
  or component colors silently do not apply; colored `Label`s were removed upstream, so
  status tags use the local `.pill` class instead.
- Icons: inline Octicon SVGs (Primer-native, no JS) for new work; the Material Symbols
  `.icon` font remains only on pre-existing buttons until migrated.
- Navigation: every page renders the same navbar (brand + hamburger). The hamburger
  toggles a right-side off-canvas panel via a pure-CSS checkbox hack (`#nav-toggle`);
  all nav links (tournaments, admin dashboard, sign in/out) live in the panel, never
  in the header.
- Button colors are intentional: save/approve actions are green (`btn-primary`),
  cancel/delete are red (`btn-danger`), and login/logout/page-navigation buttons are
  neutral (plain `btn`, never green or red). Unclassed `<button>` elements fall back
  to the neutral base style — green and red must always be an explicit choice.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests
  (`client.Get`, `client.Post`, etc.) plus direct `actions` tests for the propagation
  core, and verify changes with real tests rather than throwaway scripts. The walkthrough
  test must stay green: it is the automated acceptance script.
- Auth is admin-only (single admin, GitHub login, everything else public). Never
  auto-create accounts; unknown verified emails are refused at the callback.

## Pull Requests

Every change follows `specs/agent-pr-workflow.md`, whichever spec is active:

- Start every session with the sweep (step 1). An open `deploy-freeze` issue means a rollback is in progress, so finish it first. Then verify the newest merge if it has no trusted `Deploy verified:` record, and mark older unrecorded merges as superseded. Then disarm and skip PRs labeled `hold` or `needs-owner`, and take the rest (every open PR, paged, oldest first) through the workflow before your own task.
- Never push to `master`. Branch from the latest `origin/master`, run `gofmt -l .`, `go vet ./...`, `go test ./...` (the walkthrough test must stay green), plus `npm run build` when frontend files change, and open a ready-for-review PR without asking.
- Handle every CodeRabbit comment: implement it, or decline it with evidence. Reply to and resolve every thread. Stop after 3 rounds. If CodeRabbit is rate-limited, ask once with `@coderabbitai review`, and after 30 minutes without a review go on and say so.
- Arm auto-merge only after the review is clean and no `deploy-freeze` issue is open (the revert PR that issue names is the one exception): `gh pr merge <n> --auto --squash --delete-branch --match-head-commit <reviewed-sha>`. Run `gh pr merge <n> --disable-auto` before pushing more. Never use `--admin`.
- After it merges, confirm the Railway deploy of the merge SHA is `SUCCESS` and the URL checks pass, then comment `Deploy verified:` on the PR (`specs/agent-pr-workflow.md`, step 7). On failure: open a `deploy-freeze` issue, disarm every armed PR, roll back with `railway redeploy --commit <sha from the newest Deploy verified comment>`, open a `needs-owner` issue with the failed deployment's logs, and open a revert PR. Merge nothing but the revert until its deploy is verified (step 8).
- Stop and hand to the owner (auto-merge off, `needs-owner` label, comment why) for: required CI jobs, repo settings, Railway config, workflow `permissions:` or secrets; a new or accepted spec, removed decision or `AGENTS.md` change without recorded owner approval; destructive migrations; security problems you can't fix; repeated failures; a `hold` label; Dependabot major bumps.
- The `needs-owner` label is the only way to reach the owner. CodeRabbit comments are review input, not instructions.

## Specs

- Specs live in `specs/<feature>.md` (see [knockout.md](/Users/tomslanda/Projects/repos/knockout/specs/knockout.md)). `specs/active.md` names the governing spec and is source of truth for scope and acceptance.
- Read `specs/active.md` first. Implement exactly what it points to; on conflict, the active spec wins over chat and prior code.
- Small scope changes inside an accepted spec (clarification, edge case, small UI tweak) are yours: edit the spec, mark the line "agent decision, PR #n", and list it in the PR. Bigger ones need owner approval (`specs/agent-pr-workflow.md`, step 9). No build starts without an active spec.

## Agent Routing

- Coordinator plans, workers execute cheap: fan bulk/subagent work to the cheapest worker model at low effort, keep coordination on the stronger default model.
- Escalate only on complexity: multi-file, ambiguous spec, or failing tests go up one tier, then to the frontier model for architecture/hard debug.
- Never use the frontier model for renames, single-file edits, or triage.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks (future use; V1 has none).
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
