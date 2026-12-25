# Seeds: an optional ranking number for each entrant

**Status:** Proposed (2026-12-24). Awaiting owner acceptance. Nothing here is built until it is
accepted and `active.md` points to it.

## Goal

Let an organizer give entrants seed numbers and, if they want, place them so the strongest meet
late. Seeds are an optional add-on for any sport or competition. A tournament that doesn't use them
looks and works exactly as it does today.

## Owner decisions (2026-12-24)

1. The app stays universal. Features are optional add-ons, and ones useful beyond the NCAA
   tournament come first.
2. Seeds are the next add-on.

The rest of this spec is proposed detail. The choices most worth the owner's attention are under
"Defaults to confirm".

## Where seeds are turned on

Only the admin can turn seeds on or off. There are two places, for two situations.

### While creating a tournament

*As an organizer with a ranked list, I want the bracket seeded and placed for me.*

1. On the admin dashboard, the **New tournament** form gains a checkbox under the entrants box:
   **Seed this tournament**. It is off by default.
2. Its help text reads: "List entrants from strongest to weakest. They're seeded 1, 2, 3 and so on,
   and placed so the top seeds meet as late as possible."
3. **Create tournament** opens the manage page with seeds on, numbers filled in, and everyone placed.
   Seeds and placements can still be changed there.

With the box unticked, creation works as it does now: entrants are placed in the order listed.

### On an existing tournament

*As an organizer whose bracket is already set, I want to show the seeds I was given.*

1. The manage page groups its optional features under a new **Add-ons** heading, below the bracket.
   **Pick'em** moves there unchanged, and **Seeds** joins it as a second collapsed section, tagged
   `on` or `off`.
2. Opening **Seeds** shows one sentence on what they do and a **Turn on seeds** button. Turning them
   on changes no placements.
3. The section then lists every entrant with a small number box and a **Save seeds** button.
4. Below that is **Place entrants by seed**, a separate, optional action (rules 6 to 8).
5. **Turn seeds off** is at the bottom.

```text
Add-ons
  > Pick'em   [off]
  v Seeds     [on]
      [ 1 ] Alder
      [ 2 ] Birch
      [   ] Cedar          (blank = unseeded)
      ( Save seeds )
      ( Place entrants by seed )   Moves entrants between first-round slots.
      ( Turn seeds off )           Hides the numbers and keeps them.
```

## What people see

- **Everyone:** a small number before the entrant's name in every bracket slot, in every round. The
  number stays visible when a long name is cut short.
- **Pick'em players:** the same number beside each choice, on their own bracket, and on the public
  brackets after the lock.
- **The admin:** the number also appears in result entry, result previews, first-round placements and
  the match reference.
- **Screen readers** hear "seed 1", not a bare number.
- Unseeded entrants show their name alone, with no placeholder.

## Rules

### Numbers

1. A seed is a whole number from 1 to 128. It can be left blank, because some events seed only part
   of the field.
2. Two entrants may share a seed. Some events seed each section separately. The Seeds section points
   out repeated numbers but still saves them.
3. A seed belongs to the entrant, so it follows them through every round and through renames.
4. Seeds are display only. They never affect results, progression or pick'em scoring.
5. Seeds can be turned on, off or edited at any time, including while picks are open and after the
   tournament is completed. Turning them off hides the numbers and keeps them.

### Placing by seed

6. **Place entrants by seed** needs a full ranking: every entrant seeded, with each number from 1 to
   the number of entrants used once. Otherwise the page says what is missing and nothing moves.
7. It follows the same limits as moving entrants by hand. It is unavailable once a result is entered
   or while a pick'em pool fixes the field, and the page says why.
8. It uses the standard order. First-round seeds add up to one more than the number of entrants (in a
   field of 8: 1 v 8, 4 v 5, 2 v 7, 3 v 6). Seeds 1 and 2 can meet only in the final, and the top four
   can't meet before the semifinals.
9. It runs only when pressed. Editing a seed never moves anyone.

## Defaults to confirm

- Ticking the box at creation both numbers and places the entrants, in one step.
- Seeds can be blank or repeated (rules 1 and 2).
- Seeds can be edited at any time (rule 5). If an upset bonus is added later, that layer will need to
  fix them when picks lock.
- Pick'em moves under the new **Add-ons** heading.
- Demo Cup stays unseeded for now, because changes to the demo are on hold.

## Implementation notes

- **Layering:** as with pick'em, seed data lives in its own tables: one row per tournament for on or
  off, and one per seeded entrant. Engine tables gain no columns. The bracket loader attaches numbers
  when seeds are on, so every page gets them from one place, and views only print them.
- **Placement** goes through the existing slot reassignment, so its checks aren't duplicated.
- **Creation** with the box ticked is one transaction: the tournament, seeds and placements all save,
  or none do.
- **Migration:** additive only.
- **Bulk upload** is unchanged. It uses IDs, never seeds.
- `README.md` changes with the build.

## Not included

- Regions or sections with their own seeds, and any NCAA layout.
- Placing a partly seeded field, random draws, or keeping certain entrants apart.
- Byes, play-in matches, and field sizes other than today's.
- Upset bonuses, or any scoring based on seeds.
- Pasting seed numbers in a list, or importing rankings or ratings.

## Acceptance

- [ ] A tournament without seeds looks and behaves as before, and the V1 and pick'em walkthrough tests
  still pass.
- [ ] Tests cover creating a seeded tournament from a ranked list, for every supported size: the
  first-round pairs, seeds 1 and 2 in opposite halves, and the top four in separate quarters.
- [ ] Tests cover turning seeds on for an existing tournament, blank and repeated numbers, rejected
  numbers, and turning seeds off and on again without losing them.
- [ ] Tests show that saving seeds never moves an entrant, and that placing by seed is refused for an
  incomplete ranking, after a result, and while a pool fixes the field.
- [ ] Tests show the numbers on the public bracket, picks page, public entry page, and result entry and
  previews, and that they follow a winner into the next round.
- [ ] Tests show that only the admin can change seeds.
- [ ] Seeds and long names are readable at phone width.
