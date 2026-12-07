# award-show questions

Base: 25c0392e9e3d01ddd4ec38f6114ba0e2d3f88044 (last commit of domain.arclint.yaml)
Worktree base: 3051799 (main)
Source: the owner's request (from prior thread 5d36de50-5ec6-439c-9bed-ea35aa205728, verbatim):

> Start to plan a monthly awards show so it's going to be a face-off and it'll be like a playoff basically. The playoffs can be monthly and then yearly or it can just be called upon by the creator of the Gentalent game.

Related group feedback (verbatim text, anonymized):

> add a feature for end of month review and or rankings so we can order that months additions and or change votes for winners

Facts found (not decisions):

- `domain.arclint.yaml` currently has 3 contexts (`nominations`, `messaging`, `ai`), 1 aggregate (`Group`), 7 entities (`Nomination`, `Member`, `Person`, `Shame`, `NameFix`, `WhoSearch`, `SameCheck`), 1 value object (`CertificationStatus`), 1 specification (`GenerationalTalent`), 1 service (`UpdatePolicy`), 11 invariants, and 42 assertions.
- `Nomination` already stores `NominatedAt`, `LockedAt`, `FinalizedAt`, `Status` (`nominated`, `certified`, `rejected`), `MergedInto`, `Photos`, and `Strip` (saved `strip.jpg` path when photos were found; older or failed searches may have empty `Strip`).
- SQLite triggers (`keep_outcomes_update`, `keep_outcomes_delete`) currently enforce that finalized nomination outcomes are permanent; the next `nominations` migration is migration 5.
- `config.json` already configures `owner_id` per group (top-level or in `groups[]`), passed to `messaging` today but not yet to `nominations/domain.Group`.
- `Group` allows 2 or more distinct Members (including 2-member direct chats), so even-sized groups and ties are normal cases.
- Google Messages allows one reaction per person per message (`doc/beeper-api.md`, item 14); `messaging` already polls reactions on tagged bot replies (`announces/<n>`, `namefix/<n>`, `same/<n>`, `who/<n>`).

## Round 1

## Q1 · answered
Contestant pools & certification standing:
- Monthly playoff: all Persons certified (`finalized_at`) during that calendar month, requiring at least 2 entrants (if fewer than 2, no playoff runs)?
- Yearly playoff: (a) that year's monthly champions only, or (b) all Persons certified during that year?
- On-demand (creator-called): should the creator be able to trigger a specific month, a specific year, or an all-time / custom pool of certified Persons?
- Effect on GenTalent status: does losing in a playoff leave the Person certified (playoffs only crown champions and rankings, keeping finalized outcomes permanent), or should a playoff / monthly review be able to revoke certification (as earlier group feedback suggested)?

Recommended: Monthly = all Persons certified that month (min 2; skip if fewer than 2); Yearly = that year's monthly champions (min 2); On-demand = month, year, or all-time certified pool; losing never revokes certification (outcomes stay permanent and playoffs crown champions/rankings).

Answer: Agree.

## Q2 · answered
Tournament format & matchup pacing:
- Bracket format: (a) single-elimination 1v1 bracket (with first-round byes when entrant count is not a power of 2), (b) double-elimination, or (c) round-robin / points table?
- Seeding: (a) random draw at playoff start, (b) certification order, or (c) configurable?
- Pacing: (a) one 1v1 matchup open at a time (next matchup posts once the current one decides), or (b) an entire round posted at once (multiple matchups open concurrently)?

Recommended: (a) Single-elimination 1v1 bracket with byes when needed, random seeding, running one matchup at a time so each face-off stays clean and dramatic in group chat.

Answer: Agree. But add one setting where the application randomizes the faceoffs throughout the month too so we're not in charge fully but we can also call for another faceoff all of this part of the same tournament.

## Q3 · answered
Deciding a face-off (votes, closing, and ties):
- Winner: simple majority of votes cast, with Members able to change or clear their vote until the matchup closes?
- Closing: close early 1 minute after every Member has voted (matching nominations) AND enforce a configurable matchup deadline (e.g. 24h default) so one quiet Member never stalls the bracket? (And if nobody votes before the deadline, extend, cancel, or tiebreak?)
- Ties (common in 2-member groups or with abstentions): (a) Group creator breaks ties (creator's vote wins on a tie; if creator abstained, prompt creator or fallback), (b) sudden-death rematch, (c) random coin flip, or (d) configurable per group defaulting to Group creator breaks ties?

Recommended: Simple majority of votes cast (changeable/clearable until close); close 1 minute after all Members vote or when the configurable window expires (default 24h); configurable tiebreak per group defaulting to Group creator breaks ties.

Answer: Agree.

## Q4 · answered
Triggers, scheduling & coexistence with regular nominations:
- Scheduling: configurable per group whether monthly and/or yearly playoffs start automatically (at the start of the next calendar month/year) in addition to creator on-demand triggers?
- Active playoff concurrency: at most one active playoff per Group at a time (if a scheduled playoff comes due while another is running, wait until the current one finishes)?
- Coexistence: do regular `!gt` nominations, voting, `!gtwho`, `!gtfix`, `!gtsame`, and `!gtshame` continue normally during a playoff without blocking each other?

Recommended: Yes to all three: configurable auto-trigger for monthly and yearly (plus creator on-demand), at most one active playoff per Group (scheduled ones wait until an active show ends), and regular nominations keep running independently alongside the show.

Answer: agree and the one from 2 mixed in there

## Q5 · answered
Creator identity & powers:
- Is `owner_id` (already in `config.json` per group) the "creator of the GenTalent game" for each Group?
- Besides starting an on-demand playoff, what powers should the creator have over an active playoff? (a) start on-demand + cancel/abort + force-close/advance a stalled matchup, (b) start on-demand + cancel/abort only (matchups decide strictly by votes or timer), or (c) start on-demand only?

Recommended: `owner_id` is the Group's creator, with (b) start on-demand and cancel/abort an active playoff (leaving matchup outcomes governed strictly by votes and the configured timer).

Answer: Agree

## Round 2

## Q6 · answered
Randomized face-off pacing throughout the month:
- How the pool & schedule work:
  - (a) Fixed pool, randomly paced across the month: when a tournament starts (e.g. on the 1st of the new month for the previous month's certified Persons, or on-demand), its entrant pool is locked into one single-elimination bracket; under `awards_pacing: "random"`, instead of posting the next matchup right away, the bot schedules the next matchup at a random time spread across the pacing span (e.g. the month / configurable `awards_pacing_days`, leaving headroom to finish), while `awards_pacing: "immediate"` posts matchups back-to-back.
  - (b) Live mid-month bracket: start face-offs mid-month among whoever has been certified so far that month, inserting newly certified Persons into later rounds.
- Calling the next face-off early: while the tournament is waiting for the next randomized drop, who can summon the next matchup immediately — (i) any Member or (ii) Group creator only?

Recommended: (a) Fixed entrant pool per tournament with configurable `awards_pacing` (`"random"` or `"immediate"`, plus configurable pacing span), and (i) any Member can summon the next waiting face-off early while no face-off is currently open.

Answer: Agree

## Q7 · answered
Commands, ubiquitous terms & voting ergonomics:
- Canonical terms & command prefix: use `AwardShow` and `FaceOff` with `!gtawards` commands (creator: `!gtawards month [YYYY-MM]`, `!gtawards year [YYYY]`, `!gtawards all`, `!gtawards cancel`; any Member: `!gtawards`, `!gtawards next`, `!gtawards champions`) — or prefer `Playoff` / `Matchup` / `!gtplayoff`?
- How a face-off is posted & voted on:
  - One message per face-off attaching a stitched side-by-side VS card from both contestants' saved `strip.jpg` photos (no AI calls), showing `#1 Name A vs #2 Name B`.
  - Reactions: configurable choice emojis (default `1️⃣` and `2️⃣`), so Google Messages' one-reaction-per-message limit automatically enforces one vote per Member and makes switching/clearing a single tap.
  - Text votes: `!1` / `!2` (and `!!1` / `!!2` following `single_bang_votes`), plus `!0` or `!gtawards clear` to clear a face-off vote without colliding with regular nomination `!c`. Should voting by contestant name also be supported, or keep it to `!1`/`!2` and choice reactions?

Recommended: Canonical terms `AwardShow` and `FaceOff`, `!gtawards` command family, single-message face-off with stitched VS card, voting via configurable `1️⃣`/`2️⃣` reactions or `!1`/`!2` (`!!1`/`!!2`) text votes, and `!0` / `!gtawards clear` (or removing reaction) to clear.

Answer: Agree

## Q8 · answered
Edge cases (ties without creator vote, re-runs, merges, missing photos, timezone):
- Expired tie where the creator abstained (including 0-0): when the matchup window expires tied and the creator voted, the creator's vote breaks the tie (Q3). If the creator did not vote: (a) fall back to a random coin flip (configurable secondary rule) so the bracket never stalls, or (b) hold the matchup open and ping the creator to cast the deciding vote until they vote or cancel?
- Same period twice: auto-schedule skips a completed period; should creator on-demand also refuse re-running a completed monthly/yearly period (while allowing re-run if cancelled), or allow creator to re-run a completed period?
- Mid-show `!gtsame` merge: keep the canonical surviving Person; if both sides of a face-off become the same Person, they auto-advance.
- Missing photos: if a contestant has no saved `strip.jpg`, show what's available (or text-only) and never call AI during an Award Show.
- Calendar timezone: configurable `timezone` per group (IANA name, defaulting to the host machine's local timezone) to decide which month/year a certification belongs to and when the 1st of the month triggers.

Recommended: (a) Coin-flip fallback on an expired tie without a creator vote (configurable); at most one completed Award Show per calendar month/year (cancelled shows can be re-run; all-time shows can be run anytime); canonical Person handling on `!gtsame` merge; no AI calls for missing photos; configurable `timezone` defaulting to local timezone.

Answer: Agree

## Q9 · answered
Results, rankings & visibility:
- Champion announcement: crown the Champion (attaching their saved photo strip if available) plus the bracket / final placement summary (Champion, Runner-up, Semifinalists, etc.).
- Status & history: `!gtawards` shows the active face-off, vote tally, and bracket progress (or recent champions when idle); `!gtawards champions` lists past Monthly, Yearly, and All-Time champions; `!gtstatus` adds a short active-show summary; `!gtlist` stays clean with a subtle trophy marker (`🏆`) for champions (or keep `!gtlist` untouched?).

Recommended: Champion announcement with photo strip + placements, `!gtawards` / `!gtawards champions`, short active-show summary in `!gtstatus`, and a subtle `🏆` marker on champions in `!gtlist`.

Answer: You can put a little crown on them or do a search for their most attractive picture of a good quality  from their hay day that is conventionally very attractive to the opposite gender. The worst thing that could happen is a bad champion picture lol. Code that in a way where we can easily swap in a a GIF Creation or something else too

## Round 3

## Q10 · answered
Champion media flow & status/list confirmation:
- Pluggable champion media: put Champion celebration media behind a swappable port (`awards_champion_media_mode`), defaulting to `"ai_portrait"` (AI finds one high-quality prime/heyday portrait of the Champion and overlays a small crown badge, falling back to crowning their best saved nomination photo if AI fails), with `"crowned_photo"` (no AI) also supported and a clean adapter seam to drop in a `"gif"` creator later without changing domain or chat logic.
- Verdict timing: post the Champion announcement and bracket/placement summary immediately when the final FaceOff closes, then send the crowned Champion portrait once the background AI job finishes (matching `!gt` photo behavior and keeping `gentalent busy` aware of in-flight jobs) — or wait to post text and portrait together?
- Status & list views (confirming second half of Q9): `!gtawards` shows the active FaceOff, tally, and bracket progress (or recent champions when idle); `!gtawards champions` lists past Monthly, Yearly, and All-Time champions; `!gtstatus` adds a short active-show summary; `!gtlist` marks champions with `🏆`.

Recommended: Pluggable `awards_champion_media_mode` defaulting to `"ai_portrait"` (heyday portrait + crown overlay, fallback to crowned saved photo), post Champion text + placements immediately and follow with the crowned portrait when ready, plus the `!gtawards` / `!gtawards champions` / `!gtstatus` / `!gtlist 🏆` views.

Answer: Agree. But, a crown because I think it already does that for the winners (re: "!gtlist marks champions with 🏆")

## Q11 · answered
Approve the exact domain entries below for recording in `.arclint/specs/draft/award-show/domain.arclint.yaml`, promoting to root `domain.arclint.yaml`, writing failing named tests (`--verified-by`), confirming red ArcLint + test checks, moving `draft/award-show` -> `inprogress/award-show`, and starting implementation (no `rules.arclint.yaml` changes needed):

Context & relation updates:
- bounded_context `nominations`: "The nomination process: Members nominate a Person, the Group votes on each Nomination, finalizing it certifies or rejects the Person as a Generational Talent, and AwardShows crown Champions among certified Persons."
- bounded_context `ai`: "AI agents that do work for the Group, finding a Person's photos, who a description fits, whether two Persons are the same, and a Champion's portrait."
- relation `ai -> nominations` (`customer_supplier`): "AI finds a Person's photos, who a description fits, whether two Persons are the same, and a Champion's portrait when the nomination process asks."

Entities (context `nominations`, owner `Group`):
- `AwardShow` (identity `AwardShowNumber`): "A single-elimination tournament of certified Persons in a Group that crowns a Champion for a month, a year, or all time."
- `FaceOff` (identity `FaceOffNumber`): "One head-to-head matchup between two Persons inside an AwardShow, decided by Group Member votes."

Invariants (context `nominations`, owner `Group`):
- `one-active-award-show-per-group`: "A Group has at most one active AwardShow at a time."
- `one-open-face-off-per-award-show`: "An AwardShow has at most one open FaceOff at a time."
- `one-completed-award-show-per-period`: "A Group completes at most one AwardShow for any calendar month or year."
- `face-off-window-at-least-one-hour`: "Every FaceOff window a Group sets is at least one hour."

Assertions (context `nominations`, owner `Group`):
- `award-show-needs-at-least-two-entrants` (`on: StartAwardShow`): "An AwardShow starts only with at least two distinct Persons."
- `award-show-enters-only-certified-persons` (`on: StartAwardShow`): "An AwardShow enters only certified Persons from its pool."
- `yearly-award-show-enters-monthly-champions` (`on: StartAwardShow`): "A yearly AwardShow enters only that year's completed monthly AwardShow champions."
- `on-demand-award-show-started-only-by-creator` (`on: StartAwardShow`): "Only the Group's creator starts an on-demand AwardShow."
- `award-show-cancelled-only-by-creator` (`on: CancelAwardShow`): "Only the Group's creator cancels an active AwardShow."
- `scheduled-face-off-opens-when-due` (`on: OpenDueFaceOff`): "A waiting FaceOff opens automatically only once its scheduled time arrives."
- `face-off-votes-change-until-close` (`on: CastFaceOffVote`): "A Member votes, changes their vote, or clears it only while the FaceOff is open."
- `removed-face-off-reaction-clears-only-its-vote` (`on: CountFaceOffReactions`): "Removing a FaceOff reaction clears only the vote that reaction cast."
- `face-off-closed-when-due` (`on: CloseDueFaceOff`): "An open FaceOff closes only a minute after every Member votes or once the Group's FaceOff window expires."
- `face-off-decided-by-majority` (`on: CloseDueFaceOff`): "A closed FaceOff is won by the Person with more votes."
- `creator-vote-breaks-face-off-tie` (`on: CloseDueFaceOff`): "Under creator tiebreak, the Group creator's vote decides a tied FaceOff when the creator voted."
- `champion-media-created-at-most-once-per-award-show` (`on: ClaimChampionMedia`): "An AwardShow's champion media is created at most once."

Recommended: Approve all entries as written and go to `inprogress`.

Answer: Agree. Just make sure that we can handle concurrency well and you look over that for performance wins using good practices.
