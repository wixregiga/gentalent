# award-show-make-case questions

Base: db5e3aa3bedb97e71f8a21e337d985c79d3ee32d (last commit of domain.arclint.yaml)
Worktree base: 1cd4728 (main)
Source: the owner's request (verbatim):

> Launch a domain grill session for Gemini neon 4. And ask it to do it for a new command that is a part of awards show where I ask it to make the case. So let's see if it could use agy in order to do it on the back end. I wanted to give a prompt similar to: "who is more talented? And then give each name."It part of the actual prompt needs to be about being concise because it's you know a text message that they're trying to send out so we don't want a long drawn out thing. And then I could do the thing it grabs the youngest hottest photo of them that is conventionally attractive to the opposite sex and displays the contested in the best light.

Facts found (not decisions):

- `domain.arclint.yaml` currently has 3 contexts (`nominations`, `messaging`, `ai`), 1 aggregate (`Group`), 9 entities (`Nomination`, `Member`, `Person`, `Shame`, `NameFix`, `WhoSearch`, `SameCheck`, `AwardShow`, `FaceOff`), 1 value object (`CertificationStatus`), 1 specification (`GenerationalTalent`), 1 service (`UpdatePolicy`), 15 invariants, 54 assertions, and 2 relations (`messaging -> nominations`, `ai -> nominations`).
- `agy` CLI is already installed on this machine and already wired in `internal/ai/infra/programs/agy.go` (using `agy -p --model ... --effort low --dangerously-skip-permissions --disable-slash-commands --add-dir ... --output-format json --json-schema ...`) alongside `codex` and `claude` through `ai_providers` in `config.json`.
- Award Show commands live under `!gtawards` (`!gtawards`, `!gtawards status`, `!gtawards next`, `!gtawards clear`, `!gtawards champions`, `!gtawards month`, `!gtawards year`, `!gtawards all`, `!gtawards cancel`), and at most one `FaceOff` (`#1 First` vs `#2 Second`) is open at a time in an active `AwardShow`.
- `internal/ai/app/command/create_champion_media.go` already implements a single-portrait search flow (with ImageMagick check & optimize) for a prime/heyday conventionally attractive portrait of a public figure, and `internal/nominations/delivery/chat/award_show.go` already stitches two photos into a side-by-side VS card via `port.AwardCardMaker`.
- Per `doc/beeper-api.md` items 6–8, each image attachment is sent as its own message (so a stitched VS card is 1 image message, whereas two separate photos take 2 image messages), and text replies use Markdown hard breaks (`  \n`) and blank-line sections.
- `internal/nominations/infra/sqlite/migrations.go` currently has 5 migrations; migration 6 would be next if new persistence is needed.

## Round 1

## Q1 · answered
Command trigger, target & who can call it:
- Target scope: (a) strictly tied to the currently open FaceOff (automatically compares its two contestants `#1` and `#2`, refusing if no FaceOff is open), or (b) works on the open FaceOff by default AND also allows naming two specific Persons (even when no FaceOff is open)?
- Who can invoke it: (a) any Group Member, or (b) only the Group creator?
- Command syntax: `!gtawards case` (accepting `!` or `!!` like the other `!gtawards` commands, or gated by `single_bang_ai` like `!gtwho`/`!!gtwho`), or a different subcommand/alias such as `!gtawards makecase`?

Recommended: (a) Strictly tied to the currently open FaceOff, callable by any Group Member with `!gtawards case` (accepting `!` and `!!`, or respecting `single_bang_ai` if you want to guard AI spend).

Answer: 1. Agree

## Q2 · answered
Repeatability & rate limits:
- How many times can the case be requested for a given FaceOff?
  - (a) At most once per FaceOff (once generated for that FaceOff, repeat calls either refuse or re-show the saved case; concurrent requests while running don't kick off a second AI run).
  - (b) Once per Member per FaceOff, or a per-Member daily limit (like `who_search_daily_limit`).
  - (c) Unlimited fresh AI runs whenever asked (only preventing duplicate concurrent runs for the same FaceOff).

Recommended: (a) At most once per FaceOff, so it acts as a single shared pre-vote scouting report for the matchup and prevents spamming AI calls or re-rolling until someone gets the verdict they want.

Answer: 2. Agree

## Q3 · answered
What "making the case" actually says (verdict, conciseness & inputs):
- Verdict vs balanced pitches:
  - (a) Brief case for each contestant plus a clear pick on who is more talented (matching `"who is more talented? <Name 1> vs <Name 2>"`).
  - (b) Even-handed brief case for each contestant with no AI verdict (so AI informs the Group without nudging votes).
  - (c) Pick one contestant and make the case only for that pick.
- Conciseness: keep it tight for SMS/group chat (e.g., ~2–4 crisp sentences / under ~500 characters total, with a clear line break per contestant + verdict), or do you want a different length cap?
- Inputs to the prompt: pass just the two canonical names (and Award Show context), or also include the Group's original nomination pitches for each Person when present?

Recommended: (a) Brief case for each contestant + a clear pick on who is more talented, capped to tight SMS length (~3–4 short lines / <= 500 characters), given the two canonical names (plus original nomination pitches if you want the Group's own framing included — default to just names + Award Show title unless you want pitches too).

Answer: 3. Agree. Make the cat more reasonable because you have to make it for both people. You know just a little bit more reasonable but not too much. The next thing that you decide is fine.

## Q4 · answered
Photos ("youngest hottest photo" in the best light) & chat layout:
- Whose photos to fetch: (a) fresh prime/young-adult (strictly adult 18+) conventionally attractive photo for **both** contestants so both are shown in their best light, or (b) only for the single contestant the AI backs?
- Fallback when AI cannot find a good photo for a contestant: fall back to that contestant's best saved nomination photo (if available), or omit the photo for that contestant?
- How to deliver the photo(s) in chat alongside the text reply:
  - (a) One stitched side-by-side VS card (1 image message + 1 text message, matching the FaceOff announcement),
  - (b) One individual photo message per contestant (2 image messages + 1 text message), or
  - (c) Follow the Group's `photo_layout` setting (`individual` vs `stitched`).

Recommended: (a) Fetch a fresh prime/young-adult (strictly adult 18+, high-resolution, conventionally attractive) portrait for **both** contestants with fallback to each contestant's best saved photo, and deliver them as (b) individual full-size photos (one per contestant) + the concise text reply so neither portrait gets squeezed into a split card.

Answer: 4. Agree

## Q5 · answered
AI backend (`agy` preference & per-group toggle):
- `agy` is already wired alongside `codex` and `claude` in `ai_providers`. For this command, should it:
  - (a) Prefer `agy` (using a dedicated configurable provider/model setting or selecting `agy` from `ai_providers`), falling back to the rest of `ai_providers` if `agy` fails?
  - (b) Use `agy` exclusively (fail the request if `agy` is unavailable or errors, with no fallback to `codex`/`claude`)?
  - (c) Use the existing `ai_providers` list in its configured order (no special `agy` routing)?
- Should this command also have a per-group enable/disable toggle in `config.json` (defaulting to enabled), or always be enabled whenever AI providers are configured?

Recommended: (a) Prefer `agy` (with optional config override for model/provider list, falling back to `ai_providers` if `agy` fails), and include a simple per-group enable/disable toggle (default enabled).

Answer: 5. Agree

## Round 2

## Q6 · answered
Lifecycle & edge-case rules for `!gtawards case`:
- **Repeat call after a case already succeeded**: Refuse with a short message (e.g., `"A case was already made for this face-off."`), or re-post the saved case text?
- **Failed or interrupted AI run**: If AI fails or the bot restarts mid-run before delivering a case:
  - (a) Allow a Member to retry `!gtawards case` on that same open FaceOff (so only an in-flight or already-delivered case blocks another request), OR
  - (b) Permanently spend the FaceOff's one attempt (no retry after failure or restart).
- **FaceOff closes or AwardShow cancels while AI is still running**:
  - (a) Drop the late reply silently (so the group doesn't receive a stale scouting report after the FaceOff is already decided or cancelled), OR
  - (b) Still post the case when AI finishes.
- **`single_bang_ai` gating**: Should `!gtawards case` respect `single_bang_ai` (requiring `!!gtawards case` when `single_bang_ai` is `false`, matching `!gtwho`/`!!gtwho`), or always accept both `!gtawards case` and `!!gtawards case` like the rest of `!gtawards`?
- **Text cap & partial photos**: Set the concise text cap to **800 characters** total (room for ~1–2 crisp sentences per contestant + a 1-line pick, still one readable SMS), and if one or both fresh portraits fail to download (and no saved fallback photo exists), still post the text case plus whichever photo(s) succeeded.

Recommended: Refuse repeat calls after a delivered case; (a) allow retry if an attempt fails or is interrupted on restart; (a) drop late replies silently if the FaceOff closed or cancelled while AI was running; respect `single_bang_ai` (since it triggers an AI run, matching `!gtwho`); 800-character cap with graceful partial-photo delivery.

Answer: 6. Agree

## Q7 · answered
Chat UX & `agy` provider configuration:
- **Immediate acknowledgment**: Reply right away with a short status note (e.g., `"Making the case for #1 Name A vs #2 Name B. The answer follows here."`) while AI runs in the background (matching `!gtwho`, and keeping `gentalent busy` aware of in-flight jobs), or stay silent until the full answer posts?
- **Message order when the case arrives**: Send the two individual portraits first (labeled `#1` then `#2`, or photo-only messages) followed by the text case, OR send the text case first followed by `#1`'s photo and `#2`'s photo? (Note: per `doc/beeper-api.md` item 8, a reply with both text and an attachment arrives as two messages in Google Messages anyway; sending photo-only messages + a separate text message avoids unexpected splitting.)
- **`agy` preference in `config.json`**: Add a per-group `awards_make_case` boolean (default `true`) and an optional top-level `awards_case_providers` list (same `{cli, model}` shape as `ai_providers`). When `awards_case_providers` is unset, automatically reorder `ai_providers` to try `agy` entries first and fall back to the other configured providers; when set, try `awards_case_providers` in order (then fall back to any remaining `ai_providers` not already tried).

Recommended: Send the immediate acknowledgment while running in the background; post the text case first followed by `#1`'s portrait and `#2`'s portrait (each as a clean photo-only attachment, matching `!gtwho` where text arrives first and photo follows); use `awards_make_case` (default `true`) + automatic `agy`-first ordering with optional `awards_case_providers` override.

Answer: 7. Agree

## Round 3

## Q8 · answered
Approve the exact domain entries below for recording in `.arclint/specs/draft/award-show-make-case/domain.arclint.yaml`, promoting to root `domain.arclint.yaml`, writing failing named tests (`--verified-by`), confirming red ArcLint + test checks, moving `draft/award-show-make-case` -> `inprogress/award-show-make-case`, and implementing the feature (no `rules.arclint.yaml` changes needed):

Context & relation updates:
- bounded_context `ai`: "AI agents that do work for the Group, finding a Person's photos, who a description fits, whether two Persons are the same, a Champion's portrait, and a FaceOff case."
- relation `ai -> nominations` (`customer_supplier`): "AI finds a Person's photos, who a description fits, whether two Persons are the same, a Champion's portrait, and a FaceOff case when the nomination process asks."

Assertions (context `nominations`, owner `Group`):
- `face-off-case-only-when-group-allows` (`on: RequestFaceOffCase`): "A FaceOff case is requested only when the Group allows FaceOff cases."
- `face-off-case-only-while-open` (`on: RequestFaceOffCase`): "A FaceOff case is requested only while a FaceOff is open."
- `face-off-case-made-at-most-once` (`on: RequestFaceOffCase`): "A FaceOff gets at most one case, allowing a retry only after a failed or interrupted attempt."
- `face-off-case-kept-only-while-open` (`on: FinishFaceOffCase`): "A finished FaceOff case is kept only while its FaceOff is still open."

Recommended: Approve all entries as written and proceed from `draft` to `inprogress` (red ArcLint + failing named tests first, then implement to green).

Answer: [First asked about entry #6: "What do you mean by \"is kept\"?", then decided:]
So I just think about it like this. I asked for a Face-Off and I asked while it was open. The fact that it closed doesn't mean I don't want the case to be made to me. Now if you keep the case as a separate "thing", for lack of a better term, from a Face-Off, then a case can be made without a Face-Off being necessary and it can take in different inputs right? Because if you think about the function, it's saying hey make a case for these two people at the end of the day to the agy. Client doesn't care about the idea of a case. It cares about the two people and conforming to whatever prompt standards we have and return format right? 

I just want you to design it in a way that leaves it open for the possibility in the future that I may want to use this in another place and it shouldn't have to be wholesale redesigned.

That doesn't negate any of the rules that I agree to about this thing in particular though. 

So in flight is a status for a Face-Off case.

## Round 4

## Q9 · answered
Approve the revised domain entries below (modeling `Case` as its own entity under `Group`, keeping `internal/ai` completely decoupled from `FaceOff`/`AwardShow`, and dropping the late-arrival discard rule so an in-flight `Case` still completes and posts even if its `FaceOff` closes first) and move `draft/award-show-make-case` -> `inprogress/award-show-make-case`:

Context & relation updates:
- bounded_context `ai`: "AI agents that do work for the Group, finding a Person's photos, who a description fits, whether two Persons are the same, a Champion's portrait, and making the case between two Persons."
- relation `ai -> nominations` (`customer_supplier`): "AI finds a Person's photos, who a description fits, whether two Persons are the same, a Champion's portrait, and makes the case between two Persons when the nomination process asks."

Entity (context `nominations`, owner `Group`):
- `Case` (identity `CaseNumber`): "A Member's request for AI to make the case between two Persons, with concise reasoning and photos, optionally for a FaceOff."

Assertions (context `nominations`, owner `Group`):
- `face-off-case-only-when-group-allows` (`on: RequestFaceOffCase`): "A FaceOff Case is requested only when the Group allows FaceOff cases."
- `face-off-case-only-while-open` (`on: RequestFaceOffCase`): "A FaceOff Case is requested only while a FaceOff is open."
- `face-off-case-made-at-most-once` (`on: RequestFaceOffCase`): "A FaceOff gets at most one Case, allowing a retry only after a failed or interrupted attempt."

Recommended: Approve all 6 entries as written and proceed from `draft` to `inprogress` (red ArcLint + failing named tests first, then implement to green).

Answer: You could use the standard statuses I don't want to just have random statuses. I just said in flight because you said it before, but if there's a standard status that word hearing to across the code base then let's just use that

I wouldn't say that a case takes an optional face off. I think that a face off has a case made for it. So an awards show face off has a case, right?

Accept

Recorded final `Case` definition (applying owner's correction): "A Member's request for AI to make the case between two Persons, with concise reasoning and photos." (FaceOff references its Case by CaseNumber, using standard statuses `requested`, `creating`, `ready`, `failed`.)




