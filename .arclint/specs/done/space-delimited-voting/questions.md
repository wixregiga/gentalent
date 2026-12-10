# space-delimited-voting questions

Base: a539ab0ff784ca7385dcbee7a48066386a03f374

Settled from prior design discussion (owner's words):

- "Maybe space delimited is the best addition?"
- On `!Y 28 34 39`: "I like it space delimited"
- On mixing spaces and ranges (`!Y 28 34-36 39`): "mixing space delimited and ranges should  be allowed?"
- On chaining with next command and trailing banter: "I like space delimited with next command like: `!Y 28    34  !N 39. They're all generational to me`"
- Punctuation (`.` `,` `!` `?` `;` `:`) and non-numeric tokens (`10/10`, `100%`, `2nd`, `1990s`, words) end the numeric list so trailing banter is ignored.
- On the two edge cases (`!Y 28 10 out of 10` seeing `10` as `#10`, and `!Y 28, 34` stopping at `,` and voting only on `#28`): "we'll live with it  and monitor it. can we monitor it?"

## Q1 · answered
`!final` already accepts `[]domain.Ref` and supports ranges (`!final 1-2`), whereas `!gtshame` and `!gtsame` take a single ref per slot (`!gtsame 12 34` compares two space-separated nominees). Should `!final` also accept space-delimited numbers and mixed ranges (e.g. `!final 28 34-36 39`), while `!gtshame` and `!gtsame` stay single-ref?

Recommended: Yes — give `!final` the same space-delimited number/range parser as votes, and keep `!gtshame` and `!gtsame` single-ref.

Answer: Agree

## Q2 · answered
Today `internal/nominations/delivery/chat/references.go` allows optional spaces around `-` in a range (`\s*-\s*`), which means `!Y 2 - 10 out of 10` would parse as range `2..10` and `!Y 28 - 10 out of 10` would be refused as a reversed range. Should ranges require a tight hyphen (`34-36`, no spaces around `-`) so a spaced dash (` - `) ends the numeric list as banter, or keep spaces around `-` as a range?

Recommended: Require a tight hyphen (`34-36` / `#34-#36`) with no spaces around `-`, so spaced dashes like `!Y 28 - 10 out of 10` stop at `-` and treat the rest as banter.

Answer: Sure. I don't find this to be a big deal. Do it if necessary t o decrease complexity for agent implementing this feature and future features.

## Q3 · answered
For boundaries and failures inside a space-delimited numeric list:
- (a) A malformed numeric/range token after a valid number (`!Y 28 36-34`, `!Y 28 0`, `!Y 28 1-100`, or >50 total refs expanded in one clause): refuse the whole message (matching `!C 2 !Y 3-1` today) rather than stopping before the bad token.
- (b) A valid number that fails domain rules (`!Y 28 99` unknown, or `!Y 28 10 out of 10` when `#10` is closed/locked): keep `CastVote` and `Finalize` atomic all-or-none so the whole message is refused and names what failed.
- (c) Whitespace between list items: horizontal spaces/tabs only (a newline ends the list so commentary on a second line isn't parsed as a vote), or any whitespace including newlines?

Recommended: Refuse the whole message on any malformed numeric/range token (with a 50-ref cap per clause), keep all-or-none execution across the message, and allow only horizontal spaces/tabs between list items (newlines end the list).

Answer: Sure

## Q4 · answered
How should we monitor the two edge cases (`!Y 28, 34` stopping at a comma before another number, and banter-number collisions like `!Y 28 10 out of 10`)?
- Option A: Structured `slog` entries in the bot daemon stderr log only (silent in chat, no DB migration; logs message ID, command, signal kind, parsed numbers, and trigger token/delimiter without logging names or full message text): `Warn` when a numeric list stops at punctuation before another number or when a multi-number message is refused on a 2nd+ number, plus `Info` when a space-delimited multi-number list succeeds.
- Option B: Persist parse-warning events in SQLite and add a CLI command to inspect them.
- Option C: Structured `slog` logs plus a brief chat hint when a list stops at a comma before another number.

Recommended: Option A — structured `slog` logs only (`Warn` on comma/punctuation-before-number stops and 2nd+-number refusals; `Info` on space-delimited multi-number parses), silent in chat and no schema migration.

Answer: Agreed
   1. we should be using a shared log not one off logging mechanism
   2. we need to make sure it fits DDD and I believe it does fit DDD and hexagonal of a shared kernel that contains things like  logging, metrics and benchmarking. 
   3. Rome wasn't built in a day

## Q5 · answered
For `!gthelp` clutter (`internal/nominations/delivery/chat/help.go` currently shows `Name a Nomination by number or name: !Y 12 · !N 12-14 · !Y Ada Lovelace`, and `bot.go` currently ignores `!gthelp <anything>`):
- (a) Keep space-delimited voting unadvertised in `!gthelp` (documented in `README.md` only), or mention it in `!gthelp`?
- (b) Defer `!gthelp <concept>` to a separate spec/PR, or include it here?

Recommended: Keep space-delimited voting unadvertised in `!gthelp` (document in `README.md` only) and defer `!gthelp <concept>` to a separate follow-up spec/PR.

Answer: Agree

## Q6 · answered
You are currently testing `"who_nominate_delay_seconds": 5` in live `config.json`. Should we change the code default from `30` to `5` seconds (`cmd/gentalent/config.go`, `config.example.json`, `README.md`, `cmd/gentalent/config_test.go`) in this spec/PR, or keep it in a separate PR?

Recommended: Include changing the default from `30` to `5` seconds in this spec/PR.

Answer: Agree

## Q7 · answered
Under the domain-librarian protocol (`invariant-ownership`, `not-a-domain-rule`), chat parsing syntax (`!Y 28 34-36`), `slog` observability, `!gthelp` wording, and the `5s` config default (already covered by `who-nominate-delay-not-negative`) are delivery/observability/config concerns rather than domain rules. Should we:
- Option A: Keep `domain.arclint.yaml` unchanged for this spec (no new domain rule; drive implementation test-first with failing delivery/config tests in `internal/nominations/delivery/chat/` and `cmd/gentalent/`).
- Option B: Record an explicit assertion on `Group.CastVote` for the all-or-none multi-ballot rule — `nominations / Group / assertion / vote-message-counts-all-or-none` (`on: CastVote`): `"A vote message with any refused Nomination counts no votes."` (note: `Group.CastVote` already enforces this via cloning, so it would document existing domain behavior rather than fail-first on new domain code).

Recommended: Option A — keep `domain.arclint.yaml` unchanged, since no domain consistency rule is changing (and if you want all-or-none documented on `CastVote` anyway, pick Option B and approve that exact wording).

Answer: Agree. BUT You must first do an update to the rules file and make arclint extensions to govern the change.
   1. make an arclint extension (`arclint sdk init` if you haven't already) 
      1. You can track and govern the implementation architecturally in a way that will:
         1.  prevent agents making bad decisions
         2. prevent agents filling the repo with slop
         3. prevent agents from duplicating code and effort
         4. ensure agents implement things uniformly
         5. ensure changes made to the codebase are cohesive and co-located (doesn't require touching places all over the codebase)
         6. prevents agent circumvention
         7. promotes codebase modularity and extensibility
         8. ensures the codebase is easily understandable for both agents and humans
         9. ensures the codebase adheres to good design principles and practices
         10. ensures bad practices will be stopped 
          1. write a rule -> baseline -> get that into main if you need to
      2. fully utilizes the power of arclint, arclint rules, and the extremely powerful extension system
      3. uses coding paradigms to increase the readability, modularity and uniformity of the codebase and its structure 
          1. like factories, services, SRP, value objects, adapters for third party external things, CQRS, commands, ports and adapters, etc
          2. use cases/feature naming or standard folder structure and file naming)
          3. ,adapters, shared logging, composition, factories, etc.
   2. Make sure you implement all these things in the same way for consistency
      1. I would think about mimicking the domain assertion / invariant kind of llanguage
      2. You could do a lot  with the sdk, you could even accept id's for it like how the domain file does for assertions and invariants

## Q8 · answered
Shared logging boundary with DDD `domain_isolation` and Hexagonal architecture. ArcLint's built-in `domain_isolation/model-imports-nothing-outside-itself` forbids files in bounded-context zones (`nominations`, `messaging`, `ai`) from importing `internal/shared/**` (which no context holds; `rules.arclint.yaml` line 75 notes: "What it needs from outside is a port that cmd satisfies.").
- Option A: Create `internal/shared/logging` (zone `shared`, product-free, seed of shared observability for logging/metrics/benchmarking) as the single logger factory/implementation; `cmd/gentalent` constructs the shared logger there and adapts it to a narrow logging port in each hexagon's `port/` package (`internal/nominations/port/`, `internal/messaging/port/`). Keeps `domain_isolation` and `contexts/*-alone` untouched.
- Option B: Allow `delivery/` and `infra/` adapters to import `internal/shared/logging` directly by changing zone boundaries or adding a `shared` context + `shared_kernel` relations in `domain.arclint.yaml` and allowing `shared` in `contexts/*-alone`.

Recommended: Option A — `internal/shared/logging` as the single shared logging package + narrow hexagon ports wired in `cmd`. Keeps DDD `domain_isolation` and Hexagonal ports & adapters intact.

Answer: Agree

## Q9 · answered
`.arclint/extensions/` already has `arclint sdk init` (`arclint.d.ts`, `tsconfig.json`, and 3 existing extensions) plus 24 passing fixtures in `.arclint/tests/`. Approve adding these 3 AST-verified extensions (with `rules.arclint.yaml` entries and `.arclint/tests/*.yaml` fixtures verified by `arclint rules test`) before implementing the feature?
1. `observability/shared-logging-only` (`.arclint/extensions/shared_logging.ts`, `exact`): forbids importing `log/slog` or `log` anywhere in `internal/**` outside `internal/shared/logging`, and forbids direct `slog.New` / `slog.Default` / package-level `slog.*` / `log.*` calls in `cmd/**` so every logger is constructed through `internal/shared/logging`.
2. `architecture/contracts` (`.arclint/extensions/architecture_contracts.ts`, `exact`): ID-addressed architectural contracts in `rules.arclint.yaml` mimicking `domain.arclint.yaml` assertions (`id`, `statement`, `verifiedBy` test existence checks, plus exact AST checks for `delegates-to`, `single-factory`, and `forbids-bypass`) — initially enforcing:
   - `chat-multi-ref-uses-canonical-parser`: `(*Bot).vote` and `(*Bot).final` parse number/range lists through the single parser in `references.go` (no duplicate number/range regex or `strconv.Atoi` parsing in command files).
   - `logging-constructed-through-shared-factory`: `cmd/gentalent` constructs loggers only through `internal/shared/logging`.
   - `delivery-through-use-cases`: `internal/*/delivery/**` never calls `port.GroupStore` directly; mutations/reads go through `app/command` and `app/query`.
3. `delivery/cohesive-commands` (`.arclint/extensions/cohesive_commands.ts`, `exact`): every route handler on `(*Bot)` registered in `internal/nominations/delivery/chat/bot.go` is declared in its own co-located command file (never dumped into `bot.go`).

Recommended: Approve all 3 extensions + their `rules.arclint.yaml` entries and `.arclint/tests/*.yaml` fixtures.

Answer: Overall making it very specific to your application often leads to enforcing bad architecture
   1. When writing rules think from the level of "what is best" not "what is best right now". `shared/logging` rule isn't just about observability or maybe obervability is how you categorize it! up to you. The more lax and "gameable" you make the rule the more code you spend fixing things, the more context you spend reading files to understand what to do. the more tests you touch the less features you put out.
   2. I want you to go with what is best so I will give you the most important advice which I have given you before:  The more universally true you make it, the more it catches errors and agentic slop and agent errors that you didn't foresee. Saying that assertions should be a function starts with `Ensure<ASSERTION_NAME_TRANSFORMED_TO_CAMEL_CASE>` is better than `ensure-this-specific-thing-that-is-only-relevant-to-my-app-does-this`

## Q10 · answered
Existing `log/slog` call sites: `cmd/gentalent/bot_commands.go` creates `slog.New(...)`, `cmd/gentalent/*.go` holds `*slog.Logger`, and `internal/messaging/app/command/flush.go` is the only file under `internal/` that imports `log/slog` (3 log lines). When enabling `observability/shared-logging-only`:
- Option A: Migrate `cmd/gentalent` to `internal/shared/logging` AND migrate `internal/messaging/app/command/flush.go` (3 lines) to a narrow `messaging/port` logger now, keeping `arclint check . --no-baseline` at 0 violations with no baseline file needed.
- Option B: Migrate `cmd/gentalent` + `nominations` now, and capture `flush.go` into `.arclint/baseline` for a later PR.

Recommended: Option A — migrate the 3 lines in `flush.go` too so both `nominations` and `messaging` use the exact same shared-logging pattern with zero baseline debt.

Answer: You should run a pass for architectural safety with model:antigravity/gemini-4-neon or yourself and/or model:claudeAgent/claude-opus-5-5 
    1. Don't trust what you get back. Verify! They could be gaming. They could be cementing bad practice!

## Q11 · answered
PR/commit sequencing for the governance rules/extensions vs the feature:
- Option A: Same branch/PR with clean staged commits — Commit 1: ArcLint extensions, `rules.arclint.yaml`, `.arclint/tests/` fixtures, and `internal/shared/logging` + ports; Commit 2+: test-first (`draft` → `inprogress` → `done`) space-delimited voting/`!final`, parse monitoring, `who_nominate_delay_seconds=5`, and `README.md`.
- Option B: Two separate PRs — PR #1 lands only the ArcLint extensions, `rules.arclint.yaml`, and `internal/shared/logging` on `main` first; PR #2 implements space-delimited voting on top.

Recommended: Option A — staged commits in this branch/PR (extensions and rules first, verified with `arclint rules test`, then test-first feature implementation).

Answer: Sure

## Q12 · answered
From the independent architectural safety pass (Claude Opus 5.5, verified against the codebase): instead of adding generic `port.Logger` interfaces in `nominations/port` and `messaging/port` (which duplicate slog's untyped `args ...any`, re-introduce nil-pointer guard hazards like `flush.go:43,85`, and would be flagged if inbound delivery calls a driven port), have `Bot.Handle` return typed `ParseNotice` values (compile-time safe: kind enum, command, message ID, nomination numbers, delimiter class — impossible to leak names or raw message text) and have `Flusher.Flush` return typed delivery transitions, with `cmd/gentalent` logging all of them through `internal/shared/logging` (`New`, `Discard`, shared keys).
- Option A: Returned typed notices/outcomes from `Bot.Handle` and `Flusher.Flush`, logged in `cmd/gentalent` via `internal/shared/logging` (zero `log`/`log/slog` imports and zero logging ports needed in any hexagon; only use a narrow semantic port in `infra` if a future mid-call event cannot be returned).
- Option B: Keep Q8's narrow semantic logging ports in `nominations/port` and `messaging/port` instead of changing `Bot.Handle` and `Flusher.Flush` signatures.

Recommended: Option A — cleaner compile-time privacy, zero nil-logger risk, zero `log/slog` in hexagons, and trivial test assertions on returned values (`Bot.Handle` has 1 production caller in `engine.go:365`; `Flusher.Flush` has 1 production caller file in `engine.go:221,296`).

Answer: Sure

## Q13 · answered
Approve this refined, universal ArcLint ruleset (replacing Q9's app-specific contracts; each extension backed by `.arclint/tests/*.yaml` fixtures passing `arclint rules test`) AND choose how to handle the existing codebase hits we verified?
Ruleset:
1. `logging/no-stdlib-log-in-hexagons` (reuses `hexagonal/forbidden-modules` on `[domain, application, inbound, outbound]` for `log`, `log/slog`) — 1 existing hit: `flush.go` (fixed by Q12).
2. `calls/forbidden-targets` (`.arclint/extensions/forbidden_targets.ts`) powering:
   - `logging/no-global-logger` (whole repo: `slog.Default/SetDefault`, package-level `slog.*`, `log.Print*`, `print`/`println`),
   - `logging/constructed-in-shared-only` (outside `shared`: `slog.New*`, `log.New`) — 1 existing hit: `bot_commands.go:132` (fixed by `internal/shared/logging`),
   - `core/deterministic` (`on: [domain, application]`: ambient `time.Now/Since/Until/Sleep/After/Tick/NewTimer/NewTicker`, `crypto/rand.*`, package-level `math/rand/v2` while allowing seeded `rand.New/NewPCG/NewChaCha8`) — 2 existing hits: `messaging/app/command/platform_updates.go:138` (hidden `time.Now()` nil fallback) and `nominations/domain/person.go:37` (`crypto/rand.Read` for UUIDv7),
   - exact AST upgrades for `go/no-panic-in-library` and `go/no-process-exit-in-library`.
3. `application/holds-ports-and-values` (`.arclint/extensions/application_holds.ts`) — 1 existing hit: `flush.go:17` (`*slog.Logger`, fixed by Q12).
4. `inbound/drives-the-application` (`.arclint/extensions/inbound_drives_application.ts`) — 1 existing hit: `nominations/delivery/chat/award_show.go:420` (`ComposeFaceOffCard` called directly from reply wording).
5. `cqrs/one-use-case-per-file` (`.arclint/extensions/one_use_case_per_file.ts`) — 1 existing hit: `ai/app/command/create_champion_media.go` (2 exported use-case structs in one file).
6. Optional: `ports/every-method-called` (`.arclint/extensions/ports_every_method_called.ts`) — 4 existing hits verified: unused interface declarations `InboxReader`, `InboxWriter`, `ReplyStatusReader` in `messaging/port/` (note: `cmd` calls the concrete `*msqlite.Store` methods directly), plus dead method `AwardCardMaker.CrownPhoto` in `nominations/port/award_media.go:5`.

Handling of existing hits outside this feature (`platform_updates.go:138`, `person.go:37`, `award_show.go:420`, `create_champion_media.go`, and optional Rule 6 hits):
- Option A: Adopt Rules 1–5 (skip or defer Rule 6 to avoid unrelated port churn); fix the trivial `platform_updates.go:138` hidden `time.Now()` fallback + `flush.go` + `bot_commands.go`; capture `person.go:37`, `award_show.go:420`, and `create_champion_media.go` in `.arclint/baseline` (so this PR stays tightly scoped while blocking any new violations).
- Option B: Adopt Rules 1–6 and fix all existing hits in this PR (except `person.go:37` baselined if we don't want to refactor `PersonID` generation right now).

Recommended: Option A — adopts the 5 highest-leverage universal rules with zero unrelated churn outside logging/determinism, uses `.arclint/baseline` for the 3 pre-existing out-of-scope hits (`person.go:37`, `award_show.go:420`, `create_champion_media.go`), and say "go" if you're ready to proceed from `draft` → `inprogress` → implementation after this!

Answer: If these are what you need to protect  this codebase from scope creep and dangerous code and CODE BLOAT and AI SLOP. Then do it. You were told about what I want. I want tight, focused, easy to read, easy to understand code that I can trust. I want features to be implemented predictably. I want it to be backed by good best practices that can be applied across the codebase. I want to be able to ready features and their code as a human. I want to trust that the code that was added is in scope by looking at the file names and the folder tree (the structure). 
    1. so far we do a lot of this but it's not set in stone
    2. we still have bad practices. We must remain diligent 

You can go ahead. I accept any changes you make so you can start
