# temporary-member-mute questions

Base: a539ab0ff784ca7385dcbee7a48066386a03f374
Worktree base: 21d153f (main)
Source (member name redacted per AGENTS.md):

> Run a grill-domain skill workflow for a feature that allows a member to be muted for a period of time. A member said, "Hey I'm gonna be muting myself for a while." He's not gone from the chat, but we should be able to move forward without him being there to vote.

Facts found (not decisions):

- `domain.arclint.yaml` models `Group` (aggregate, minimum 2 distinct `Member`s via `group-has-at-least-two-members`), `Nomination`, `NameFix`, `SameCheck`, `AwardShow`, and `FaceOff`.
- Nominations currently lock only when every Member in `g.members` has voted (`internal/nominations/domain/vote.go`, `nominate.go`), and `certified-by-unanimous-yes` requires every Member to have voted yes.
- `finalized-only-when-all-votes-are-in` (`Finalize`) and `finalized-a-minute-after-the-last-vote` (`FinalizeDue`) wait for that lock.
- `NameFix` (`!gtfix`) and vote-mode `SameCheck` (`!gtsame`) calculate agreement thresholds from `len(g.members)` (or eligible members).
- `AwardShow` `FaceOff`s close 1 minute after every Member votes or when `awards_face_off_hours` (24h) expires; under `creator` tiebreak, the creator's vote breaks ties only when the creator voted.
- GenTalent has no member leaderboards or score tracking; member participation only governs voting/agreement counts and commands.
- `internal/nominations/infra/sqlite/migrations.go` currently has 7 migrations; any persisted mute state will be Migration 8.

## Round 1

## Q1 · answered
Who can mute and unmute a Member?
- (a) Self-mute, plus the Group creator (`owner_id`) can mute or unmute anyone.
- (b) Self-mute only (a Member can only mute or unmute themselves).
- (c) Any Member can mute or unmute any other Member.

Recommended: (a) Self-mute plus Group creator override — handles a Member muting themselves and still lets the creator step in if someone goes quiet without running the command.

Answer:
I think that there's room for the ones that you gave, for the answer that you recommended, but also for an action as well. As soon as that person that's muted comes back and either votes or does something like that, then the unmute would happen for that person. Does that make sense?

## Q2 · answered
How does a mute end?
- (a) Optional duration (e.g. `!gtmute 3d`, `!gtmute 12h`, or `!gtmute` indefinitely) plus `!gtunmute` anytime.
- (b) Duration always required (e.g. `!gtmute 3d`), plus early `!gtunmute`.
- (c) Manual only (`!gtmute` until `!gtunmute`, no timers).

Recommended: (a) Optional duration plus `!gtunmute` anytime — covers both timed breaks ("out for a week") and open-ended ones ("muting myself for a while").

Answer:
I'm just thinking about it now and honestly that thing that I mentioned in round one is probably the easiest thing for us to do: to just have a person mute or self-mute until they get back, until they do an action that allows you to claim that you're not muted. The other stuff is going to be for later, like the amount of days you can mute somebody for. Muting indefinitely, I think it's just fine to mute until they react to something, at least for this, right? What does that mean? That means that muting has a time period or time period status or something like that. I'm sure there's an industry word for it.

## Q3 · answered
Should muting a Member take effect on already-open votes right away?
- (a) Immediate effect — already-open nominations (and other open votes in scope) stop waiting for the muted Member immediately; if everyone else has voted, voting locks right away.
- (b) New votes only — already-open nominations still wait for the muted Member.

Recommended: (a) Immediate effect — matches moving forward right away without waiting for them.

Answer:
I feel like it depends on what level we're talking about. Would it be okay to just not finalize a vote and just move it forward? For instance I should be able to get to the next award ceremony or the awards choosing. Maybe we can do something with awards where that's interesting as well, where we can have an interim chosen person leaderboard.

But I think that the thing that I want right now is really the ability to move to the next thing so that we're not held back by the restrictions of "Oh you have three things that were not voted on fully and that's why you can't make another one." What it would do is remove that requirement if the person that holds up your nomination is muted. It doesn't make it a nomination that's official but it doesn't hinder you from going forward.

## Q4 · answered
Which Group votes should skip muted Members?
- (a) All Group votes — nominations/renominations, Award Show face-offs (early close), name fixes (`!gtfix`), and vote-mode same checks (`!gtsame`).
- (b) Nominations and renominations only — Award Shows, name fixes, and same checks keep counting the full roster.

Recommended: (a) All Group votes — keeps one consistent meaning of "muted" so no feature stalls waiting for an away Member.

Answer:
Agree? I just don't want to x them out of the game. It's like they're not there currently and we move forward. I guess that could be also an admin decision, like a settings decision or a live settings decision, because what if, in the next 2 days, they don't come back? We still want to move on but we also now have to certify some of these talents.

## Q5 · answered
What is the minimum number of active (unmuted) Members a Group must keep?
- (a) At least 2 active Members — refuse a mute that would leave fewer than 2 active voters (in a 3-person chat, at most 1 muted at a time; in a 2-person chat, nobody can mute).
- (b) Allow dropping to 1 active Member, but block/pause locking nominations until at least 2 active Members are back.
- (c) No floor — even 1 active Member can nominate and certify alone.

Recommended: (a) At least 2 active Members — matches the existing `Group` rule of at least 2 Members and prevents single-person self-certification.

Answer:
Yeah I would say at least two members. Agreed

## Q6 · answered
What happens if a muted Member tries to nominate, vote, or react to a vote while muted?
- (a) Refuse and ignore — ignore their vote reactions while muted, and reply telling them to run `!gtunmute` first if they send a vote or nomination command.
- (b) Auto-unmute on activity — any vote or nomination from them unmutes them immediately and counts.
- (c) Optional voter — they stay muted (never waited on), but any vote they cast before a nomination locks still counts.

Recommended: (a) Refuse and ignore while muted — keeps mute status clear and prevents accidental unmutes or surprise vetoes from stray reactions.

Answer:
I think this is more of a state of muted. What type of muted are they, right? Yeah but the type of muted that I want for the main branch is kind of the B option right now

## Round 2

## Q7 · answered
What should muting do to nominations in this release?
- (a) Unblock limits only — any open nomination waiting only on muted Members stops counting against open-nomination limits so everyone else can keep nominating, while staying open for the muted Member to finish when they return (never certifies without them).
- (b) Unblock limits by default, plus a creator option to finalize without muted Members — muting unblocks open limits right away without X-ing them out, and the Group creator (`owner_id`) can also opt in (setting or command) to let votes finalize with active Members only if someone stays away too long.
- (c) Finalize without muted Members immediately — muted Members are skipped from voting and nominations certify/reject once active Members finish voting.

Recommended: (a) Unblock limits only for now — solves the exact bottleneck without X-ing anyone out and keeps unanimous certification untouched until you actually need to certify without them. (Pick (b) if you already want the creator override to certify without a muted Member in this release.)

Answer:
Agree

## Q8 · answered
Which actions from a muted Member should automatically unmute them?
- (a) Any voting or nominating action — `!Y`/`!N`/`!C`, `!1`/`!2`, `!gtfixyes`/`!gtsameyes`, vote reactions (`👍`/`👎`/`1️⃣`/`2️⃣`), `!gt`/`!gtrenominate`, or `!gtunmute`. Casual chat and read-only commands (`!gtstatus`, `!gtlist`, `!gthelp`) leave them muted.
- (b) Any `!gt*` command or vote reaction — even `!gtstatus` or `!gtwho` unmutes them; only casual non-command chat leaves them muted.
- (c) Any message at all in the group chat — even casual banter unmutes them automatically.

Recommended: (a) Any voting or nominating action (including vote reactions) — matches returning to participate while letting them peek at `!gtstatus` or send a casual message without accidentally unmuting.

Answer:
Agree

## Q9 · answered
How should Award Show face-offs, `!gtfix`, and vote-mode `!gtsame` treat muted Members?
- (a) Skip muted Members for early Face-Off close and `!gtfix`/`!gtsame` counts — open Award Show face-offs close 1 minute after all active Members vote instead of waiting the full 24h window, and `!gtfix`/`!gtsame` count active Members. (Award Show pools stay certified-only for now; an interim leaderboard is a separate feature.)
- (b) Keep Award Shows, `!gtfix`, and `!gtsame` on the full roster — since they already expire after 24h on their own, only nominations change when a Member is muted.

Recommended: (a) Skip muted Members for early Face-Off close and `!gtfix`/`!gtsame` counts — keeps Award Shows moving fast while someone is away without pulling interim leaderboards into this slice.

Answer:
I don't know if we're trying to close an award show face-off. Actually yeah.

For an award show face-off if the two people certify somebody, they agree on somebody and the person who isn't there or is muted is still muted during that time. Since it's a majority we can kind of say that person won the face-off but we can't do the same for the nomination.

The thing is that I still want the person, when they come back from being muted, to be able to vote on the face-offs. I'm not sure how to reconcile that but I do want to move on and do other face-offs. Does that make sense?

## Q10 · answered
What should the chat commands be called?
- (a) `!gtmute` and `!gtunmute` (self by default; creator can also pass `@Name`, e.g. `!gtmute @Name` / `!gtunmute @Name`).
- (b) `!gtaway` and `!gtback` (same self + creator `@Name` syntax).

Recommended: (a) `!gtmute` and `!gtunmute` — matches the word your group already uses and fits the `!gt*` command family.

Answer:
Can we do something else besides mute? Maybe it's like AFK. I don't know but yeah I agree with whatever you say.

## Round 3

## Q11 · answered
How should an open Award Show Face-Off close while a Member is AFK?
- (a) Close early (1 minute) only on a clinched majority of the whole Group — e.g. in a 3-person chat, if both active Members vote for the same Person (2-0), the AFK Member couldn't change the winner, so it closes 1 minute later and moves on. If active Members split (1-1), keep it open up to the normal 24h window so the AFK Member still decides it if they return in time.
- (b) Close early (1 minute) whenever all active Members vote — even on a 1-1 split (immediately using the Group's tiebreak).
- (c) Leave Face-Off closing unchanged — always wait for every Member or the 24h timer.

Recommended: (a) Close early only on a clinched majority of the whole Group (2-0), and wait up to 24h on a split (1-1) — advances the bracket immediately when the winner is mathematically decided while letting the AFK Member still vote on close matchups if they come back in time.

Answer:
Agree

## Q12 · answered
Exact command pair using AFK:
- (a) `!gtafk` and `!gtback` (self by default; creator can also pass `@Name`, e.g. `!gtafk @Name` / `!gtback @Name`).
- (b) `!gtafk` and `!gtback`, also accepting `!gtmute` / `!gtunmute` as aliases.

Recommended: (a) `!gtafk` and `!gtback` — AFK fits "stepped away until I participate again" much better than "mute" and keeps one clear command pair in `!gthelp`.

Answer:
Agree

## Q13 · answered
When an older nomination is waiting only on an AFK Member (all active Members already voted on it) and a new nomination is open, what should an unnamed vote (`!Y` / `!N`) from an active Member do?
- (a) Count on the one open nomination still needing active votes — only ask for a number if more than one open nomination still needs active votes (or when a returning AFK Member has multiple nominations waiting on them).
- (b) Keep requiring a number (`!Y 11`) whenever more than one nomination is open — unchanged from today (reactions still work without a number).

Recommended: (a) Count unnamed `!Y`/`!N` on the one open nomination still needing active votes — avoids nagging active Members to type numbers on every fresh nomination just because an older one is parked waiting on an AFK friend.

Answer:
Agree

## Q14 · answered
How should `!gtfix` (name fixes) and vote-mode `!gtsame` treat AFK Members?
- (a) Leave unchanged (full roster + existing 24h window) — neither blocks nominations, and `!gtsame` defaults to AI mode.
- (b) Exclude AFK Members from their agreement counts too.

Recommended: (a) Leave unchanged — keeps this slice focused on nominations and Award Show face-offs without extra rule churn.

Answer:
Agree

## Round 4

## Q15 · answered
Approve these 4 new and 4 updated domain rules (context `nominations`, owner `Group`) so I can record them in the spec copy and root `domain.arclint.yaml`, write fail-first tests and ArcLint checks (`inprogress`), and build the feature (`done`)? (No `rules.arclint.yaml` or extension changes needed.)

New rules:
1. `at-least-two-active-members` (invariant): A Group always has at least two active Members who are not AFK.
2. `afk-marked-only-by-self-or-creator` (assertion on `MarkAFK`): Only a Member themselves or the Group creator marks that Member AFK.
3. `back-marked-only-by-self-or-creator` (assertion on `MarkBack`): Only a Member themselves or the Group creator marks that Member back from AFK.
4. `vote-returns-afk-member` (assertion on `CastVote`): A voting or nominating action by an AFK Member marks them back from AFK.

Updated existing rules (replacing prior wording where AFK changes the rule):
5. `open-nominations-within-group-limit` (assertion on `Nominate`): A Member nominates a person only while the Group has fewer open Nominations waiting on active Members than its open nomination limit.
6. `open-nominations-within-member-limit` (assertion on `Nominate`): A Member nominates a person only while that Member has fewer open Nominations waiting on active Members than the member open nomination limit.
7. `vote-names-its-nomination` (assertion on `CastVote`): A Member's vote names its Nomination whenever more than one Nomination is open unless only one still needs active votes.
8. `face-off-closed-when-due` (assertion on `CloseDueFaceOff`): An open FaceOff closes only a minute after every Member votes, a minute after active Members clinch a Group majority while someone is AFK, or once the FaceOff window expires.

Recommended: Approve all 8 rules as written and give the go-ahead to record them, verify fail-first (ArcLint + named tests), and implement to green.

Answer:
Approve

## Handoff

| Slice | Owner & canonical home | Failure mode / nearest look-alike | Control & unverified gap |
|---|---|---|---|
| Domain `Group.clone()` & `NewGroupWithAFK` | `nominations/domain` (`internal/nominations/domain/group.go`, `afk.go`) | Forgetting `slices.Clone(g.members)` leaks failed mutations across rollback, or `NewGroupWithAFK` skips `EnsureAtLeastTwoActiveMembers`. | Behavioral test `TestAtLeastTwoActiveMembers` + ArcLint `invariant/enforced-at-every-mutation`; no unverified gap. |
| AFK auto-return across voting/nominating entry points | `nominations/domain` (`vote.go`, `nominate.go`, `award_show.go`, `name_fix.go`, `same_check.go`) | Clearing AFK only in `CastVote` and missing reactions, `Nominate`, `Renominate`, `CastFaceOffVote`, `CountFaceOffSourceReactions`, or name-fix/same-check votes, or clearing AFK on read-only queries (`!gtstatus`, `!gtlist`, `!gthelp`). | Canonical `Group.clearAFK` + `AssertVoteReturnsAfkMember` verified by `TestVoteReturnsAfkMember` and `TestAfkAutoReturnAndReadOnlyStaysAfk`; ArcLint checks `CastVote` directly while other callers are guarded by behavioral tests. |
| SQLite Migration 8 & Read Model | `nominations/infra/sqlite` (`afk_schema.go`, `afk_rows.go`, `migrations.go`, `read_standing.go`, `port/standing_reader.go`) | Mutating migrations 1-7, crashing `read_standing.go` on pre-Migration-8 read-only DBs, or storing `domain.Member` outside `Group`. | `r.hasTable(ctx, "member_afk")` + `TestAfkPersistsAcrossMigrationAndReload` + ArcLint `cqrs/read-models-read-only` & `aggregate/root-only-references`; deploy backup/rollback covered by deploy script tests. |
| Chat delivery (`!gtafk`, `!gtback`, `!gtstatus`, `!gthelp`, FaceOff wording) | `nominations/delivery/chat` (`afk.go`, `bot.go`, `status.go`, `award_show.go`, `help.go`, `refusal.go`, `nominate.go`) | Duplicating `@Name` parsing instead of reusing `Bot.tagged`, ordering routes after `!gt`, or printing `3/3 votes in` on a 2/3 AFK-clinched FaceOff. | Reuse `Bot.tagged` + `TestAfkAndBackCommands` + `TestAfkAwardShowFaceOffClinchAndSplit`; phone rendering verified live per `doc/beeper-api.md`. |
