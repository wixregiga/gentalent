# renomination-limit questions

Base: cdd330f8eed002b34241cedf20a991f7e73e9b28 (last commit of domain.arclint.yaml)
Worktree base: 9daa96f (main)
Source: the owner's request (verbatim):

> I'm sorry. After all this I just want to make a fix to renominations. Whenever you renominate somebody, make sure that they can only have a fixed number of renomination attempts before they are banned from being renominated ever again. That default number should be 1 if Allow Renomination is on but that number can go anywhere from 1 to 3.

Facts found (not decisions):

- `domain.arclint.yaml` currently records `Nomination` ("One Member's proposal that a Person be certified a Generational Talent. A Renomination is a Nomination of a Person who was rejected as a Generational Talent before.") and three assertions on `Group` for renomination: `renominated-only-through-renomination` (on `Nominate`), `renominated-only-when-rejected` (on `Renominate`), and `renominated-only-when-group-allows` (on `Renominate`).
- `Group.Renominate` (`internal/nominations/domain/nominate.go`) currently checks `AllowRenomination`, `latest.Status == Rejected`, and open-nomination limits, with no cap on how many times a rejected Person can be renominated.
- `Group.AssertRenominatedOnlyThroughRenomination` returns `Refusal{Rule: RenominatedOnlyThroughRenomination, Numbers: []NominationNumber{latest.Number}, Renominable: g.settings.AllowRenomination && latest.Status == Rejected}`, which `internal/nominations/delivery/chat/refusal.go` uses to decide whether `!gt <Name>` suggests `!gtrenominate <Name>. Pitch` or says `"They can't be nominated again."`.
- When `!gtsame` merges a duplicate Person into an earlier Person (`internal/nominations/domain/same_check.go`), the duplicate's nominations are marked `MergedInto = original` while the earlier Person's own nominations keep `MergedInto == ""`; `latestOf` and `read_standing.go` ignore nominations with `MergedInto != ""`.
- Other feature-gated settings in `cmd/gentalent/config.go` (`name_fix_agreement_percent`, `name_fix_hours`, `same_person_agreement_percent`, `same_person_hours`) default to valid values in `loadConfig` and are always validated by `Group` invariants even when the feature switch (`allow_name_fixes`, `same_person_mode: "off"`) is disabled.
- Lowering `group_open_nomination_limit` refuses only new nominations without rejecting existing history (`TestLoweringTheGroupLimitRefusesOnlyNewNominations`).

## Round 1

## Q1 · answered
Permanent ban vs. dynamic check against the Group's current limit:
When a Person uses up the Group's configured renomination attempts (e.g. limit is `1`, their 1 renomination is rejected) and the Group later raises the configured limit from `1` to `2` or `3`:
- (a) Count against the current limit: a Person can be renominated while their prior renomination attempts are fewer than the Group's current limit. Under limit `1`, once their 1 renomination is rejected they are permanently blocked unless you deliberately raise the limit; if you lower a limit (e.g. `3` -> `1`), existing history stays valid and only new renominations are refused. Needs no schema migration.
- (b) Stored permanent ban: the moment a Person's final allowed renomination is rejected, they are permanently flagged as banned in the database, so even raising the limit from `1` to `3` later never allows renominating them again (requires a new SQLite migration).

Recommended: (a) Count against the current limit — matches how `group_open_nomination_limit` and `member_open_nomination_limit` work in GenTalent, requires no DB migration, and still blocks further renominations forever unless you explicitly raise the limit. Pick (b) if you want a permanent per-Person ban flag that survives raising the limit later.

Answer: 1. B.

## Q2 · answered
Scope of the renomination attempt count (Group-wide per Person, and merged duplicates):
- Who shares the cap: (a) per `Person` across the whole Group (e.g. with limit `1`, once any Member renominates Person X and they are rejected, no Member can renominate Person X again), or (b) per Member per Person?
- Merged duplicate nominations (`!gtsame`): if a rejected Person X was nominated again under an alternate spelling as Person Y and `!gtsame` merged Y into X, should Y's merged nomination:
  - (a) Not count as a renomination attempt against X (only non-merged renominations of X count, matching how `!gtsame` keeps X's earlier standing untouched), or
  - (b) Count as a spent renomination attempt against X's cap?

Recommended: (a) Shared per `Person` across the whole Group, and (a) only non-merged renominations count (ignoring nominations with `MergedInto != ""`).

Answer: 2. Agree.

## Q3 · answered
Config key name and validation when `allow_renomination` is off:
- Config key: `renomination_limit` (default `1`, valid range `1` to `3`, overridable per group in `"groups"`, matching `allow_renomination` and `*_limit` keys).
- When `allow_renomination` is `false`, omitting `renomination_limit` uses the default `1`. If someone explicitly sets an out-of-range value like `0` or `4` in `config.json` while `allow_renomination` is `false`:
  - (a) Always enforce `1` to `3` at startup (matching `name_fix_agreement_percent` and `name_fix_hours`, which are always validated even when `allow_name_fixes` is `false`), or
  - (b) Only validate `1` to `3` when `allow_renomination` is `true`?

Recommended: (a) Always enforce `1` to `3` at startup with key `renomination_limit` (default `1`), matching GenTalent's other settings so invalid config is caught immediately rather than later when turning `allow_renomination` on.

Answer: 3. Agree.

## Q4 · answered
Chat replies for refusals, `!gt` hints, `!gthelp`, and announcements/verdicts:
- When a rejected Person has used all allowed renominations:
  - `!gt <Name>` stops suggesting `!gtrenominate` and says they can't be nominated again (e.g., `Rejected before: <Name> (#<N>). No renominations left.`).
  - `!gtrenominate <Name>` refuses concisely (e.g., `No renominations left for <Name> (#<N>) (<used>/<limit> used). They can't be renominated again.`).
- For `!gthelp` (when `allow_renomination` is `true`) and renomination announcements/verdicts:
  - (a) Show the cap in `!gthelp` (e.g. `Renominate the rejected (up to 1 time): !gtrenominate Name. Pitch`) and in refusals, while keeping renomination announcements and rejection verdicts unchanged and short (matching GenTalent's short-reply style).
  - (b) Also show the attempt count inside renomination announcements (e.g., `Renomination 1/1`) and/or on the final rejection verdict (`No renominations left.`).

Recommended: (a) Keep announcements and verdicts short and unchanged, show the cap in `!gthelp`, update `!gt` so exhausted Persons no longer get a `!gtrenominate` hint, and give a clear refusal on `!gtrenominate`.

Answer: 4. Actually if we know and it's easy to figure out that the person can't be renominated, then we should add that. We shouldn't even suggest renomination for somebody who can't be renominated but we should suggest renomination for someone who can. I agree with the help command.

## Round 2

## Q5 · answered
Ban-latching edge cases, merge behavior, and exact chat wording (from Q1=B and Q4):
1. **When the permanent ban latches & limit changes**:
   - The permanent ban latches in SQLite (Migration 7: `renomination_banned` on `persons` with an update trigger preventing `1` from ever reverting to `0`) when a Person's renomination is finalized as `rejected` (either via `!final` or the 1-minute auto-finalize) and their non-merged renominations have reached or exceeded the active `renomination_limit`.
   - Once banned, raising `renomination_limit` later (e.g. `1` -> `3`) never unlocks them.
   - If a Person had 1 failed renomination while `renomination_limit` was `3` (not banned yet) and you later lower the limit to `1`, new renominations are refused while the limit is `1` (without breaking startup or retroactively mutating the DB); raising it back to `3` restores their remaining attempts since no ban had latched yet.
   - On a `!gtsame` merge, the earlier Person keeps their own `renomination_banned` status untouched (consistent with Q2 and `merged-person-keeps-earlier-standing`).
2. **Exact chat replies (when `allow_renomination` is `true`; unchanged when `false`)**:
   - **Rejection verdict**:
     - Can still be renominated: add a line `Renominate (<left> left): !gtrenominate <Name>. Pitch`
     - Cannot be renominated (banned or at limit): add a line `<Name> can't be renominated again.` (no `!gtrenominate` suggestion)
   - **`!gt <Name>` on a previously rejected Person**:
     - Can be renominated: `Rejected before: <Name> (#<N>).` / `Renominate: !gtrenominate <Name>. Pitch`
     - Cannot be renominated: `Rejected before: <Name> (#<N>). They can't be renominated again.` (no `!gtrenominate` suggestion)
   - **`!gtrenominate <Name>` when refused by ban or limit**:
     - Permanently banned: `<Name> (#<N>) is banned from renomination and can't be renominated again.`
     - Blocked only by a lowered limit (not yet banned): `No renominations left for <Name> (#<N>) (<used>/<limit> used). They can't be renominated again.`
   - **`!gtwho` answer for a previously rejected Person**:
     - Can be renominated: `Already in: rejected, #<N>. Renominate: !gtrenominate <Name>. Pitch`
     - Cannot be renominated: `Already in: rejected, #<N> (can't be renominated again).`
   - **`!gthelp`**: `Renominate the rejected (up to 1 time): !gtrenominate Name. Pitch` (or `up to 2 times` / `up to 3 times`).

Recommended: Agree to all items above (no `rules.arclint.yaml` changes needed; Migration 7 adds the irreversible `renomination_banned` column on `persons`).

Answer:
Hey yo, cut the shit out. Why are you giving me 5.1.2.3.5? What the fuck is this? I'm answering it this time but cut that fucking shit out. It's confusing. Why do I have to do the fucking work?

5.1 The earlier person always keeps its merge standing. That goes for anything in their column of a person. They are that person.

5.2 If you have a later person that is being told that they are separate, when you say that they're the same, they are basically saying, "Hey we already seen that person." It doesn't matter if they're nominated, if they're renominated. They are that person so they take on the characteristics of that person.
I don't know when you're talking about the chat being like, "What is a rejection verdict?" When? On renomination? I don't know what you're talking about for the first rejection verdict.

No I'm drawing a line. I'm refusing to do this bullshit. I didn't read the rest of your shit. I'm not doing it. I shouldn't have to be doing trigonometry to fucking answer you.

## Q6 · declined
Approve these 4 exact domain entries (context `nominations`, aggregate `Group`) to record in `.arclint/specs/draft/renomination-limit/domain.arclint.yaml`, write matching `.ears.md` and `.feature` entries, promote to root `domain.arclint.yaml`, move `draft` -> `inprogress` (failing ArcLint + named tests first), and implement to green:

1. **Invariant** · `nominations` / `Group` / `renomination-limit-within-range`
   - Statement: `Every renomination limit a Group sets is at least 1 and at most 3.`
   - Evidence: "That default number should be 1 if Allow Renomination is on but that number can go anywhere from 1 to 3." + Q3: "Agree." (`invariant-ownership`)
2. **Assertion** · `nominations` / `Group` / `renominated-within-renomination-limit` (`on: Renominate`)
   - Statement: `A Person may only be renominated while they have fewer renominations than the Group's renomination limit.`
   - Evidence: "make sure that they can only have a fixed number of renomination attempts" + Q2: "Agree." (`precondition-as-assertion`, `invariant-ownership`)
3. **Assertion** · `nominations` / `Group` / `banned-person-never-renominated` (`on: Renominate`)
   - Statement: `A Person banned from renomination may never be renominated again.`
   - Evidence: "before they are banned from being renominated ever again" + Q1: "B." (`precondition-as-assertion`, `invariant-ownership`)
4. **Assertion** · `nominations` / `Group` / `final-rejection-bans-renomination` (`on: Finalize`)
   - Statement: `Rejecting a Person's final allowed renomination permanently bans them from renomination.`
   - Evidence: "fixed number of renomination attempts before they are banned from being renominated ever again" + Q1: "B." (`invariant-ownership`; enforced on both `Finalize` and `FinalizeDue`)

Recommended: Approve all 4 entries as written and give the go-ahead to proceed (`draft` -> `inprogress` fail-first -> `done`).

Answer: (not read; re-asked cleanly in Round 3 as Q7)

## Round 3

## Q7 · answered
Approve these 4 domain rules (context `nominations`, owner `Group`) so I can record them and build the feature?

1. `renomination-limit-within-range` (invariant): Every renomination limit a Group sets is at least 1 and at most 3.
2. `renominated-within-renomination-limit` (assertion on `Renominate`): A Person may only be renominated while they have fewer renominations than the Group's renomination limit.
3. `banned-person-never-renominated` (assertion on `Renominate`): A Person banned from renomination may never be renominated again.
4. `final-rejection-bans-renomination` (assertion on `Finalize`): Rejecting a Person's final allowed renomination permanently bans them from renomination.

Recommended: Approve all 4 as written and go ahead with fail-first tests and implementation.

Answer:
For database purposes you don't really need to store whether allowed renomination is on or not. You just have to store the renomination minimum and then set that as a default to zero. Is that better for you inside the code? Does that make it clearer or does that actually muddy things? Because if it muddies things then I agree to whatever we have and we can move on

Forget I said anything. Let's just go and test everything. Let's just move
