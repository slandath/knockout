# Pick'em layer: brackets predicted by players, scored from results

**Status:** Accepted (owner, 2026-12-24).

## Goal

Let people predict a tournament's bracket and compete on a leaderboard. This is the first optional
layer on the Knockout engine: it is switched on per tournament, works for any sport, and leaves a
tournament without it unchanged.

## Owner decisions (2026-12-24)

1. Pick'em comes before any sport-specific template.
2. Players join with a private link and no account. Signing in is an optional upgrade.
3. Player sign-in is GitHub and Discord only.
4. This changes V1's admin-only sign-in rule. Player accounts may be created automatically.
5. One entry per person is an honor system.
6. Unfinished entries don't score. They get their own status instead.

The owner accepted the rest of this spec, including the defaults below, on the same date.

## Delivery

- **Step 1: private-link pool.** Pool settings, joining, picks, locking, scoring, leaderboard and
  admin entry management. Usable without step 2.
- **Step 2: optional sign-in.** GitHub and Discord player accounts, saving an entry to an account,
  and a page listing a player's entries.

Each step ships separately. Step 1's schema already allows an entry to have no account or one.

## Rules

### Pool settings

1. The admin can turn the pool on only while the tournament is in `setup` and every first-round slot
   has an entrant. They set a lock time, its time zone, and the points for each round.
2. Opening the pool fixes the field: entrants can no longer move between slots. Renames still work,
   because picks refer to entrant IDs.
3. Turning the pool off hides its pages and keeps its data. Entrants can move again only if the
   pool has no entries. Removed entries don't count.
   A pool with entries comes back with the same settings. If results were entered while it was off,
   it comes back locked. A pool with no entries is opened afresh, with a new lock time (agent
   decision, PR #14).
4. Results, manual or bulk, can't be entered while picks are open. The admin can lock early.
5. The lock time can change until it passes. Once locked, a pool never reopens, because everyone's
   picks have become visible.

### Joining and picking

6. A player joins from the tournament page with a display name (1–40 characters, unique within the
   pool ignoring case). They get a private link to their entry and are told to keep it.
7. Picks are made one round at a time with plain form posts, no JavaScript. Each round offers the
   winners the player picked in the round before.
8. Changing an earlier pick clears the later picks that depended on it, and the page then says which
   picks were cleared.
9. The server checks every pick: the entrant must be one the player's own bracket puts in that match.
   The lock is checked on the server in the same transaction as the save.
10. Unfinished entries can be saved until the lock. The entry page shows its status (`Incomplete` or
    `Complete`), how many picks are missing, and a warning that an incomplete entry is forfeited at
    the lock. An entry that isn't complete at the lock becomes `Forfeited`: it never scores and
    can't be finished later (owner decision, 2026-12-24).

### Scoring and visibility

11. A pick is correct when its entrant is the match's current winner. It earns that round's points.
12. Scores are calculated from picks and current results and never stored, so corrected or voided
    results update the standings automatically.
13. The leaderboard sorts by points, then by number of correct picks. Entries still level share a
    rank (1, 1, 3). Forfeited entries are listed below the ranked ones with a `Forfeited` tag and no
    rank or points.
14. Before the lock, the public sees only how many entries there are. The admin sees names and how
    complete each entry is, but not the picks. After the lock, the leaderboard and every entry's
    picks are public. The manage page then lists ranks and scores too, and names the winner (or
    joint winners) once the tournament is completed (owner request, 2026-12-24).

### Private links

15. A link holds a long random token. Only its hash is stored, so a link can't be shown again.
    Anyone holding the link can edit the entry until the lock.
16. If a player loses the link, the admin can issue a new one, which disables the old one. The admin
    can also rename an entry or remove it (soft delete).
17. Private-link pages send `Referrer-Policy: no-referrer` and are not indexed. Public entry pages
    use the entry's ID, never its token.
18. Joining and saving picks are rate-limited.

### Player sign-in (step 2)

19. Signing in is never required to join, pick or view.
20. From a private-link page, a player can sign in and then choose "Save to my account". Only that
    account can edit the entry from then on, and the old link becomes view-only. The admin can't issue
    a new link for a saved entry.
21. A signed-in player who joins gets an entry saved to their account straight away, with no link.
22. An account can hold one entry per tournament.
23. Player accounts are matched by provider and provider ID only, never by email. Someone who uses
    both GitHub and Discord has two separate accounts.
24. Player emails are not stored. Discord is asked only for the `identify` scope.
25. Player accounts never have admin rights. The admin signs in with GitHub only, and the existing
    first-time match by verified email applies only to a user already marked as admin. A Discord
    sign-in never matches the admin by email.
26. A provider's button appears only when its credentials are set.

## Defaults

- Points double each round: 1, 2, 4, 8, 16, 32, 64. The admin can change them until the lock.
- The time zone defaults to `America/New_York`.
- The status for unfinished entries is called `Forfeited` (rule 10).
- Ties share a rank, with no final-score tiebreaker (rule 13).
- Demo Cup gains a few sample entries, so a new admin sees a finished leaderboard.

## Implementation notes

- **Layering:** pool code depends on the engine, not the other way round. Pool data lives in its own
  tables (pool, points per round, entries, picks), with no pool columns on engine tables. The engine
  gets only two checks: placement changes (rule 3) and result entry (rule 4). Both entry paths keep
  using the one shared core. No general plugin system is built.
- **Migrations:** additive in step 1. Step 2 makes `users.email` nullable, because players have none
  stored. Nothing is dropped or deleted.
- **Discord:** `go.laravel.com` v0.1.2 has no built-in Discord provider, but accepts one as a
  `social.OAuth2` entry in `laravel.Options.SocialProviders`. Its profile endpoint does not return
  the standard claims `social.UserInfo` expects, so it needs a small profile function.
- **Owner setup for step 2:** create a Discord application, register
  `APP_URL/auth/discord/callback`, and set `DISCORD_CLIENT_ID` and `DISCORD_CLIENT_SECRET` in Railway.
  GitHub's existing credentials are reused.
- `README.md`, `RAILWAY.md` and `.env.example` change with the step that makes them true.

## Not included

- Groups or private pools, several entries per person, upset bonuses, and score-based tiebreakers.
- "Points still possible", pick percentages, notifications, and live updates.
- Prizes or payments.
- Google or Microsoft sign-in, and linking two providers to one account.
- Self-service account deletion. The admin handles requests by hand for now.
- Seeds, logos, play-in games, or anything else specific to one sport.

## Acceptance

### Step 1

- [x] A tournament without a pool behaves as before, and the V1 walkthrough test still passes.
- [x] A scripted pool test passes: open a pool on an 8-entrant tournament, join three players, make
  picks, lock, enter results round by round, and check the leaderboard after each round.
- [x] Correcting a result changes the standings to match.
- [x] Tests show that an entry left incomplete at the lock, including one with no picks and one made
  incomplete by a changed earlier pick, is forfeited and has no rank or points.
- [x] Tests cover late saves, picks the player's bracket doesn't allow, clearing of dependent picks,
  results blocked while picks are open (manual and bulk), and the fixed field.
- [x] Tests show that picks are not visible to the public or the admin before the lock, and that a
  replaced link stops working.
- [x] A 64-entrant bracket can be filled in on a phone-width screen without JavaScript.

### Step 2

- [ ] Tests cover new GitHub and Discord players, saving an entry to an account, the old link becoming
  view-only, and one entry per account per tournament.
- [ ] Tests show that players can't reach admin pages, and that a Discord sign-in with the admin's
  email doesn't sign in as the admin.
- [ ] Admin sign-in still works in production (confirmed by the owner).
- [ ] A player can sign in with Discord in production (confirmed by the owner).
