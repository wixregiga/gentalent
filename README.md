# GenTalent

A bot for Google Messages (or Beeper) group chats. Members nominate a "generational talent"
with a keyword, everyone votes, and a unanimous yes certifies the nominee. Any no denies them
permanently. It reads and replies through the Beeper Desktop local API, and `!gt` / `!!gt` use your
own AI subscriptions (`codex`, then `claude`, then `agy`) to attach three photos (or only `!!gt` when `single_bang_ai` is `false`).

Replies come from the account paired with Beeper, prefixed `@gentalent-bot says:`.

## Chat commands

| Command | Effect |
|---|---|
| `!gt Name. Pitch` / `!!gt Name. Pitch` | Nominate with three AI-found photos (see Photos below) by default (`single_bang_ai: true`; set `false` so only `!!gt` requests photos). Runs AI at most once per nominee. |
| `!Y` / `!N` / `!C` (and `!!Y` / `!!N` / `!!C`, or `yes` / `no` / `clear`) | Vote, change your vote, or clear it, until voting locks (single-bang enabled by default via `single_bang_votes: true`). Name multiple open nominations with space-delimited numbers and tight-hyphen ranges (e.g. `!Y 28 34-36 39`), or chain commands (`!Y 28 34 !N 39`). Punctuation, newlines, spaced dashes, and non-numeric tokens end the list so trailing banter is ignored. |
| Like / dislike reactions (`👍` / `❤️`, `👎` / `😢` / `😠` / `😡`) | Configurable via `like_emojis` and `dislike_emojis`, any skin tone. Counts on nominations, pending `!gtfix` proposals, pending vote-mode `!gtsame` proposals, and `!gtwho` answers. Switching changes the vote; removing clears it. Silent unless `announce_reaction_votes` is `true`. |
| `!gtsame 12 34` / `!gtsame First -> Second` | Check whether two nominees are the same person (`same_person_mode`: `ai` default, `vote`, or `off`). Merging keeps the earlier Person's standing and transfers all spellings as permanent aliases. In `vote` mode, answer with `!gtsameyes` / `!gtsameno` or reactions. |
| `!final` | Nominator only, once voting locks (also accepts space-delimited numbers and ranges like `!final 28 34-36`). Otherwise the result posts after one minute. |
| `!gthelp` or `!!gthelp` | Rules and commands. Never runs AI. |
| `!gtstatus` | Current nominee, who voted what, and the record. |
| `!gtlist` / `!gtlist losers` | Certified winners (default) or denied nominees. |
| `!gtshame [nominee] [reason]` as a reply | Shame the author of that message, quoting it, with a GIF. One shame given per nominee each. |
| `!gtshame @Name [nominee] [reason]` | The same, by tag. The nominee defaults to the latest one. |
| `!gtwho description` / `!!gtwho description` | Ask who someone is (`!gtwho` enabled when `single_bang_ai: true`). AI answers with one public figure, a short blurb and one photo, and says whether they are already in GenTalent. If the searcher likes the text or photo answer and keeps that same like unchanged for `who_nominate_delay_seconds` (default `5`s) within `who_nominate_hours` (default `24`h), the bot automatically nominates them with AI photos. Limited per Member by `who_search_daily_limit`. |
| `!gtawards` / `!gtawards status` | Award show status: the open face-off, its votes and when it closes. `!gtawards champions` lists past Champions. |
| `!gtawards month [YYYY-MM]` / `!gtawards year [YYYY]` / `!gtawards all` | Start an award show over that period's certified nominees (last month or last year by default). Monthly and yearly shows also start themselves once the period ends (`awards_auto_monthly`, `awards_auto_yearly`). `!gtawards next` opens the next face-off early; `!gtawards cancel` stops the show. |
| `!1` / `!2` / `!0` (and `!!1` / `!!2` / `!!0`, or `!gtawards clear`) | Vote for face-off contestant #1 or #2, or clear your vote. Choice reactions (`1️⃣` / `2️⃣`, set by `awards_choice_emojis`) on the face-off count the same way. The Champion gets a crowned portrait. |
| `!gtafk [@Name]` / `!gtback [@Name]` | Step away (or return) without holding up open-nomination limits or clinched award-show face-offs; at least 2 active members must remain. Group creator can mark others. Voting or nominating automatically marks you back. |
| `!gtfeedback idea` / `!gtsuggest idea` | Log an idea for the bot. Read them with `go run ./cmd/gentalent feedback --live`. |

Messages from outside the configured groups and rosters, and edited, deleted or hidden
messages, are ignored, as are the bot's own replies.

Nominees can be named the way the bot shows them, squashed (`jordanabrewster`), in any
case, with or without emoji. A near-miss spelling gets "Did you mean ...?" and does nothing.
Shames are permanent records of that moment (the target's vote, the quoted message), like
denials. Shame GIFs live in `.state/media/shame-gifs/`, used least-used first.

## Photos

`photo_layout` in `config.json` picks how `!!gt` photos appear:

- `individual` (default): the nomination text, then each photo as its own message. When the
  vote finishes, the verdict (certified or denied) carries all three stitched into one image.
- `stitched`: one stitched image attached to the nomination, nothing on the verdict.

The AI search is the same either way; it always saves three photos and the stitched strip.
Changing the setting needs a restart, not a deploy:
`mise daemons stop gentalent && mise daemons start gentalent`. (`mise daemons restart`
also restarts the Beeper app.) Restart when no `!!gt` photo search is running
(`go run ./cmd/gentalent busy --live` says), or that search is abandoned: the Group is told
it has no photos, and it never runs again.

## How it runs

Two `mise` daemons start at boot (`mise.toml`): `beeper` (the Linux Beeper Desktop app) and
`gentalent` (the bot).

The bot runs the commit pinned in `.live/`, a git worktree, as `.live/bin/gentalent`.
**Editing files does not change the live bot.** Only a deploy does:

    git justmerged && mise run deploy # pull main after merging a PR and deploy HEAD
    mise run deploy                   # idempotent deploy of main (no-op if .live is already at HEAD)
    mise run deploy <commit>          # deploy or roll back to an earlier commit on main
    mise run deploy -- --check <ref>  # run every check on any commit, change nothing
    mise run ship <branch>            # alternative all-in-one push + PR + deploy + fast-forward ship

All of these run from the main checkout only. Merge PRs normally on GitHub; T3 Code's settle
action automatically runs `cd ~/ai/gentalent && git justmerged && mise run deploy` afterward
(`mise run deploy` skips work in seconds if `.live` is already on the current `main`).

A deploy runs the Go tests in a scratch checkout and `doctor --contract` against the real
Beeper API. It refuses a commit whose startup script does not run `.live/bin/gentalent`. It
refuses while a photo search, a who search, an AI same-person check, or a Champion's media is running (`gentalent busy` says),
because a restart would abandon it. It refuses while `.live` has local changes (anything `git -C .live status`
shows), because a checkout keeps them and the bot would run code no test saw. It backs up
both databases into `.state/backups/` with `gentalent backup`, pins `.live`, installs the
binary the tests ran against as `.live/bin/gentalent` and restarts. If the bot doesn't stay up, it puts `.live` and its binary back on the previous commit. Failed migrating deploys automatically restore their paired pre-deploy checkpoint (`gentalent restore --live --if-newer-schema`); manually rolling back past a schema migration after a successful release requires stopping the bot and explicitly restoring a pre-migration backup (`gentalent restore --live --label <label>`) before running `mise run deploy <commit>`. `scripts/deploy-test.sh` runs the real deploy script in a throwaway repository to prove each refusal.

It refuses commits from before `.live` existed, because their startup script runs the
working tree.

Day to day:

    mise run status    # daemons, deployed commit, Beeper check, replies needing attention
    go run ./cmd/gentalent doctor --contract   # does Beeper still behave as doc/beeper-api.md says?
    mise run logs      # recent bot output
    mise run beeper-show  # show the Beeper Desktop window
    mise run test

`gentalent status` opens the databases read-only and is safe while the bot runs. Use it,
not a database viewer on Windows: recent changes sit in `.state/nominations.sqlite3-wal` and
`.state/messaging.sqlite3-wal`, which a viewer opened over `\\wsl.localhost` may not see.

### Reconnect a deployed bot

If the bot logs HTTP 401 while Beeper Desktop is running, run `mise run beeper-login`
from the main checkout. On WSL, `mise run beeper-show` runs `gtk-launch Beeper` to bring
back the hidden desktop window. Login also tries this automatically. You need access
to the graphical session once to approve the connection.

If the dialog opens off-screen in Windows, select it with Alt+Tab and use
Win+Shift+Left or Win+Shift+Right to move it to the other monitor.
In **Approve connection**, check that the app is **GenTalent**, turn on
**Allow sensitive actions** so the bot can reply, set **Expires in** to **Never**,
then click **Approve**. Beeper Desktop does not issue refresh tokens.
This grants ongoing access to all chats until revoked in **Settings → Integrations →
Approved connections**. Keep Remote Access off.

The task checks the account and roster for every configured group before replacing the
private token, checks the deployed bot with `doctor --chat`, then stops and starts only
GenTalent. The bot resumes from its saved position and may reply to missed commands.
If you choose temporary or read-only access, the task keeps the old token and asks
Beeper to revoke the unused grant. If the bot becomes busy after saving, wait until
`.live/bin/gentalent busy --live` succeeds, then run
`mise daemons stop gentalent && mise daemons start gentalent`.

## Working on it

The bot is the Go program in `cmd/gentalent` (`doc/architecture.md` is the map).
`go run ./cmd/gentalent` lists its subcommands; `busy` exits non-zero while a photo search, who search, AI same-person check,
or champion media job is running, `who "description"` runs one who search with your AI subscriptions and prints the
answer without touching the ballot or the chat, and `backup --live --label NAME` copies both databases into `backups/` beside them.
The bot keeps two databases per group (`nominations_database` and `messaging_database` in
`config.json`, defaulting to `.state/nominations.sqlite3` and `.state/messaging.sqlite3` for
a single group, or `.state/groups/<name>/nominations.sqlite3` and
`.state/groups/<name>/messaging.sqlite3` when configured in a `"groups"` array). To run
multiple groups in one process, move `chat_id` and `members` into `"groups"` entries (each
with a unique slug `name`, `chat_id`, and `members` of 2 or more people, optionally
overriding `account_id`, `owner_id`, database paths, `media_dir`, or any group setting);
omitted `media_dir` defaults to `<media_dir>/groups/<name>/` while shame GIFs stay shared
in `<media_dir>/shame-gifs/`. Pass `--group <name>` to `run`, `arm`, `doctor`, `status`,
`feedback`, `busy`, `backup`, or `resolve-send` to target one group (`resolve-send` requires
`--group` when multiple groups are configured; `status` and `feedback` return JSON keyed by
group name when no `--group` is given). It also reads `group_open_nomination_limit` and `member_open_nomination_limit` (default 1),
`single_message_nomination_limit` (3), `allow_renomination` (false), `renomination_limit` (1, from 1 to 3),
`allow_name_fixes` (false), `name_fix_agreement_percent` (100, the share of Members whose
agreement fixes a name), `name_fix_hours` (24, how long a proposed fix waits before it
lapses), `same_person_mode` (`"ai"`, `"vote"`, or `"off"`; default `"ai"`),
`same_person_agreement_percent` (100), `same_person_hours` (24),
`single_bang_ai` (true), `single_bang_votes` (true),
`like_emojis` (`["👍", "❤️"]`), `dislike_emojis` (`["👎", "😢", "😠", "😡"]`),
`who_search_daily_limit` (5, the who searches each Member may start in any
24 hours; 0 turns them off), `who_nominate_delay_seconds` (5, dwell time on a like before
a who answer is nominated), `who_nominate_hours` (24; 0 turns off like-to-nominate),
`timezone` (an IANA zone for award periods and schedules; empty uses the machine's zone),
`awards_auto_monthly` and `awards_auto_yearly` (true), `awards_pacing` (`"random"` spreads
face-offs over `awards_pacing_days`, 28; `"immediate"` opens each as the last closes),
`awards_face_off_hours` (24), `awards_tiebreak` (`"creator"`, the `owner_id`'s vote, or `"coin_flip"`),
`awards_choice_emojis` (`["1️⃣", "2️⃣"]`), `awards_champion_media_mode` (`"ai_portrait"` searches
for a portrait with the AI providers; `"crowned_photo"` crowns the Champion's best nomination photo),
and `photo_search_workers` (3, the concurrent searches it runs per worker pool); a nomination limit below one, a `renomination_limit` outside 1 to 3, a negative who search limit or delay/window, a
percentage outside 1 to 100, invalid `same_person_mode`, blank/overlapping reaction emojis, a window under an hour, an unknown
`timezone`, award pacing, tiebreak or media mode, or anything but two distinct `awards_choice_emojis` refuses to start. `mise run test` runs the Go suite and the deploy and ship script checks.

Changes happen in T3 Code worktree threads, each with a pull request, and ship from the main
checkout with `mise run ship <branch>`, which marks the PR merged. Commits and pushes are scanned for personal data and secrets
(`lefthook install` once per clone). See [AGENTS.md](AGENTS.md).

## When a reply is uncertain

The bot never sends the same reply twice. If it can't tell whether a reply went out
(a network error mid-send, or Beeper forgetting the pending ID), it marks the reply
`uncertain` and moves on. `mise run status` lists these. Check the group, then record what
happened:

    go run ./cmd/gentalent resolve-send --live OUTBOX_ID --message-id BEEPER_MESSAGE_ID
    go run ./cmd/gentalent resolve-send --live OUTBOX_ID --not-delivered

`--message-id` is checked against Beeper first: the message must be yours and carry that
reply's text (or, for a photo reply, its `strip.jpg`). `--not-delivered` never resends.
Members can simply repeat their command. Both commands are safe while the bot runs.

See [doc/beeper-api.md](doc/beeper-api.md) for what Beeper documents and what was only
observed. The send-tracking rules depend on it.

## Setup from scratch

1. Install Beeper Desktop for Linux, sign in, and connect Google Messages. Turn on the
   Desktop API (Settings, Integrations, Approved connections). Keep Remote Access off.
2. `go run ./cmd/gentalent init`, then `go run ./cmd/gentalent set-secret` to store the API
   token in `~/.config/gentalent/` (mode 600, hidden prompt).
3. Find the group: `accounts`, `list-groups`, `find-chat "title words"`,
   `inspect-chat CHAT_ID`. Fill `config.json` with the exact chat ID, account ID, your
   sender ID as `owner_id`, and the group members (at least two; or configure a `groups` list for multiple groups).
4. `go run ./cmd/gentalent doctor --chat` must report an exact group and roster match.
5. Try it without sending anything: `go run ./cmd/gentalent arm`, then
   `go run ./cmd/gentalent run`. Replies print as `PREVIEW:` and use a separate dry-run
   database.
6. `mise run deploy`. The live database arms itself on first start and ignores messages
   sent before that.

## Data and privacy

- `config.json` (real IDs) and `.state/` (ballots, media, backups) are git-ignored.
  `config.example.json` is the template.
- Outcomes and shames are permanent at the database level (triggers block deletes and
  updates). Keep `.state/nominations.sqlite3` and `.state/messaging.sqlite3` (and any per-group databases under `.state/groups/`); a fresh database
  loses the record.
- The Beeper token can read and send as your account in every chat. GenTalent limits
  itself to the configured groups and rosters, but the token itself has no such limit.
- `!!gt` strips API-key variables before running the AI CLIs, so they use subscription
  logins only. They start in the nominee's media folder. Codex is sandboxed to it; `claude`
  and `agy` run with their permission checks turned off, so they are not confined.
