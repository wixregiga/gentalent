#!/usr/bin/env bash
# Runs the real scripts/deploy.sh against a throwaway main checkout in a temp folder and checks
# what it refuses, which commit it pins, which binary it installs, what it backs up and what a
# rollback restores. mise is stubbed: a start gives the bot a new PID unless .state/crash exists,
# so the steady check passes or fails on demand, and a stop marks the bot stopped until the next
# start. The stub bot prints the commit it was built from, is busy while .state/busy exists, logs
# each backup label to .state/backups.log, and logs each restore to .state/restores.log with the
# binary that ran it, its arguments, whether the bot was stopped and the binary .live held.
set -euo pipefail

source_root="$(cd "$(dirname "$(realpath "$0")")/.." && pwd)"
go_bin="$(dirname "$(go env GOROOT)/bin/go")"
jq_bin="$(dirname "$(mise which jq)")"
work="$(mktemp -d)"
trap 'git -C "$work/repo" worktree remove --force "$work/repo/.live" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

mkdir -p "$work/stubs"
cat >"$work/stubs/mise" <<'STUB'
#!/bin/sh
if (: >&9) 2>/dev/null; then
  echo "mise inherited deploy lock fd 9" >&2
  exit 1
fi
pid_file=.state/daemon-pid
case "$1 $2" in
  "daemons stop")
    if [ -e .state/assert-lock-held ]; then
      if (exec 8>.state/.deploy.lock && flock -n 8); then
        echo "deploy lock lost after parent closed fd 9" >&2
        exit 1
      fi
    fi
    if [ -e .state/stop-leaves-null-pid ]; then
      touch .state/running-null-pid
      exit 1
    fi
    if [ -e .state/stop-and-status-fail ]; then
      touch .state/status-fails
      exit 1
    fi
    if [ -e .state/stop-fails ]; then
      exit 1
    fi
    touch .state/stopped ;;
  "daemons start")
    rm -f .state/stopped
    if [ -e .state/malform-status-on-start ]; then
      touch .state/malformed-status
    fi
    echo $(($(cat "$pid_file" 2>/dev/null || echo 100) + 1)) >"$pid_file" ;;
  "daemons status")
    if [ -e .state/status-fails ]; then
      exit 1
    fi
    if [ -e .state/running-null-pid ]; then
      printf '{"name":"gentalent","status":"running","pid":null}\n'
      exit 0
    fi
    if [ -e .state/malformed-status ] && [ ! -e .state/stopped ] && [ -e "$pid_file" ]; then
      printf '{"name":"gentalent","status":"running","pid":%s}\n{bad json\n' "$(cat "$pid_file")"
      exit 0
    fi
    if [ ! -e .state/crash ] && [ ! -e .state/stopped ] && [ -e "$pid_file" ]; then
      printf '{"name":"beeper","status":"running","pid":7}\n{"name":"gentalent","status":"running","pid":%s}\n' "$(cat "$pid_file")"
    fi ;;
esac
exit 0
STUB
real_cp="$(command -v cp)"
real_git="$(command -v git)"
cat >"$work/stubs/cp" <<STUB
#!/bin/sh
if [ -e .state/fail-pin-target ] && [ "\$#" -ge 2 ]; then
  case "\$2" in
    .live/bin/gentalent.new|*/.live/bin/gentalent.new)
      case "\$1" in
        */bin/gentalent) exit 1 ;;
      esac
      ;;
  esac
fi
exec "$real_cp" "\$@"
STUB
cat >"$work/stubs/git" <<STUB
#!/bin/sh
if (: >&9) 2>/dev/null; then
  echo "git \$* inherited deploy lock fd 9" >&2
  exit 1
fi
if [ "\$1" = "-C" ] && [ "\$2" = ".live" ] && [ "\$3" = "checkout" ]; then
  if [ -e .state/fail-pin-checkout ]; then
    target_sha="\$(cat .state/fail-pin-checkout)"
    case " \$* " in
      *" \$target_sha "*) exit 1 ;;
    esac
  fi
  if [ -e .state/fail-repin-previous ]; then
    prev_sha="\$(cat .state/fail-repin-previous)"
    case " \$* " in
      *" \$prev_sha "*) exit 1 ;;
    esac
  fi
fi
exec "$real_git" "\$@"
STUB
cat >"$work/stubs/sleep" <<'STUB'
#!/bin/sh
if (: >&9) 2>/dev/null; then
  echo "sleep inherited deploy lock fd 9" >&2
  exit 1
fi
exit 0
STUB
chmod +x "$work/stubs/mise" "$work/stubs/cp" "$work/stubs/git" "$work/stubs/sleep"
tools_path="$work/stubs:$go_bin:/usr/bin:/bin"
export PATH="$tools_path:$jq_bin"
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid

repo="$work/repo"
git init --quiet -b main "$repo"
cd "$repo"
mkdir -p scripts cmd/gentalent
cp "$source_root/scripts/deploy.sh" scripts/deploy.sh
cp "$source_root/scripts/run-gentalent-live.sh" scripts/run-gentalent-live.sh
printf '[daemons.gentalent]\nrun = "exec ./.live/scripts/run-gentalent-live.sh ./config.json"\n' >mise.toml
printf 'module stub\n\ngo 1.27\n' >go.mod
printf '.live/\n.state/\nconfig.json\n/bin/\n*_local.go\n' >.gitignore
bot() {
	local schema="" restore_cmd="" extra_imports=""
	if [[ "${2:-}" == ahead-of-live ]]; then
		schema='if slices.Contains(os.Args, "busy") {
		fmt.Fprintln(os.Stderr, "no such table: newer_table")
		os.Exit(1)
	}'
	fi
	if [[ "${2:-}" == no-restore ]]; then
		restore_cmd='if slices.Contains(os.Args, "restore") {
		fmt.Fprintln(os.Stderr, "unknown command: restore")
		os.Exit(2)
	}'
	else
		extra_imports='	"os/exec"
	"strings"'
		restore_cmd='if slices.Contains(os.Args, "restore") {
		bot := "running"
		if _, err := os.Stat(".state/stopped"); err == nil {
			bot = "stopped"
		}
		live, _ := exec.Command(".live/bin/gentalent", "version").Output()
		log, err := os.OpenFile(".state/restores.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			os.Exit(1)
		}
		fmt.Fprintf(log, "'"$1"' %s %s live=%s\n", strings.Join(os.Args[3:], " "), bot, live)
		log.Close()
		if _, err := os.Stat(".state/restore-fails"); err == nil {
			os.Exit(1)
		}
	}'
	fi
	cat >cmd/gentalent/main.go <<EOF
package main

import (
	"fmt"
	"os"
$extra_imports
	"slices"
)

func main() {
	$schema
	if _, err := os.Stat(".state/busy"); err == nil && slices.Contains(os.Args, "busy") {
		os.Exit(1)
	}
	if slices.Contains(os.Args, "backup") {
		if _, err := os.Stat(".state/backup-fails"); err == nil {
			os.Exit(1)
		}
		bot := "running"
		if _, err := os.Stat(".state/stopped"); err == nil {
			bot = "stopped"
		}
		log, err := os.OpenFile(".state/backups.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			os.Exit(1)
		}
		fmt.Fprintf(log, "%s %s\n", os.Args[len(os.Args)-1], bot)
		log.Close()
	}
	$restore_cmd
	if slices.Contains(os.Args, "version") {
		fmt.Print("$1")
	}
}
EOF
}
bot pre-restore no-restore
git add -A
git commit --quiet -m "Pre-restore bot"
pre_restore="$(git rev-parse HEAD)"
bot first
git commit --quiet -am "First bot"
first="$(git rev-parse HEAD)"
bot second
git commit --quiet -am "Second bot"
second="$(git rev-parse HEAD)"
bot third ahead-of-live
git commit --quiet -am "Third bot, whose busy reads a table only its own migration adds"
third="$(git rev-parse HEAD)"
git checkout --quiet -b elsewhere
printf '#!/usr/bin/env bash\nexec ./some-other-program "$@"\n' >scripts/run-gentalent-live.sh
git commit --quiet -am "Start some other program"
elsewhere="$(git rev-parse HEAD)"
git checkout --quiet main
git checkout --quiet -b ahead
bot fourth
git commit --quiet -am "Fourth bot, on a branch that fast-forwards main"
ahead="$(git rev-parse HEAD)"
git checkout --quiet -b forked "$first"
bot forked
git commit --quiet -am "A bot built on an older main"
forked="$(git rev-parse HEAD)"
git checkout --quiet main

mkdir -p .git/hooks
cat >.git/hooks/post-checkout <<'HOOK'
#!/bin/sh
if (: >&9) 2>/dev/null; then
  echo "git post-checkout hook inherited deploy lock fd 9" >&2
  exit 1
fi
exit 0
HOOK
chmod +x .git/hooks/post-checkout

printf '{}\n' >config.json
mkdir -p .state
git worktree add --quiet --detach .live "$first"
"$go_bin/go" -C .live build -o bin/gentalent ./cmd/gentalent

failures=0
code=0
output=""
run_deploy() {
  code=0
  output="$(scripts/deploy.sh "$@" 2>&1)" || code=$?
}
fail() {
  echo "FAIL $1" >&2
  echo "$output" >&2
  failures=$((failures + 1))
}
expect() {
  local name="$1" want_code="$2" want_live="$3" want_text="$4"
  local live
  live="$(git -C .live rev-parse HEAD)"
  if [[ "$code" != "$want_code" || "$live" != "$want_live" || "$output" != *"$want_text"* ]]; then
    fail "$name: exit $code (want $want_code), .live at ${live:0:7} (want ${want_live:0:7})"
  else
    echo "ok   $name"
  fi
}
expect_binary() {
  local name="$1" want="$2" got
  got="$(.live/bin/gentalent version 2>/dev/null || true)"
  if [[ "$got" != "$want" ]]; then
    fail "$name: .live/bin/gentalent is \"$got\", want \"$want\""
  else
    echo "ok   $name"
  fi
}
expect_restores() {
  local name="$1" want="$2" got
  got="$(cat .state/restores.log 2>/dev/null || true)"
  if [[ "$got" != "$want" ]]; then
    fail "$name: restores \"$got\", want \"$want\""
  else
    echo "ok   $name"
  fi
}
expect_backups() {
  local name="$1" want="$2" got
  got="$(cat .state/backups.log 2>/dev/null || true)"
  if [[ "$got" != "$want" ]]; then
    fail "$name: backups \"$got\", want \"$want\""
  else
    echo "ok   $name"
  fi
}
expect_backup_matches() {
  local name="$1" pattern="$2" got
  got="$(cat .state/backups.log 2>/dev/null || true)"
  if [[ ! "$got" =~ $pattern ]]; then
    fail "$name: backups \"$got\", want regex \"$pattern\""
  else
    echo "ok   $name"
  fi
}
read_backup_label() {
  local name="$1" sha7="$2" line label
  line="$(tail -n 1 .state/backups.log 2>/dev/null || true)"
  label="${line%% *}"
  if [[ ! "$label" =~ ^before-${sha7}-[0-9]{14}-[0-9]+$ ]]; then
    fail "$name: backup label \"$label\" from \"$line\" does not match ^before-${sha7}-[0-9]{14}-[0-9]+$"
  fi
  printf '%s' "$label"
}
live_at() {
  git -C .live checkout --quiet --detach "$1"
  "$go_bin/go" -C .live build -o bin/gentalent ./cmd/gentalent
}

printf 'untested\n' >.live/stray.txt
run_deploy --check "$second"
expect "an untracked file in .live is refused" 1 "$first" ".live has local changes"
rm .live/stray.txt

printf '# edited in place\n' >>.live/mise.toml
run_deploy "$second"
expect "an edited tracked file in .live is refused" 1 "$first" " M mise.toml"
grep -q 'edited in place' .live/mise.toml || fail "the refusal discarded the local edit"
git -C .live checkout --quiet -- mise.toml

code=0
output="$(PATH="$tools_path" scripts/deploy.sh "$second" 2>&1)" || code=$?
expect "a deploy without jq, which could not tell whether the bot stays up, is refused" 1 "$first" "jq is missing"

run_deploy --check "$elsewhere"
expect "a commit whose startup does not run the installed binary is refused" 1 "$first" "does not start .live/bin/gentalent"

touch .state/busy
run_deploy "$second"
expect "a deploy waits while the running bot has an AI search" 1 "$first" "an AI search is running"
rm .state/busy

run_deploy --check "$second"
expect "a check changes nothing" 0 "$first" "Check only: would pin .live from ${first:0:7} to ${second:0:7}"
expect_backups "a check backs up nothing" ""

printf 'package main\n\nimport "fmt"\n\nfunc init() { fmt.Print("LOCAL ") }\n' >.live/cmd/gentalent/extra_local.go
run_deploy "$second"
expect "a deploy pins the target and restarts" 0 "$second" "Live bot running"
expect_binary "the installed binary is the one tested, not one rebuilt in .live" second
expect_backup_matches "a deploy backs up the databases while stopped, with a unique per-deploy label" "^before-${second:0:7}-[0-9]{14}-[0-9]+ stopped$"
expect_restores "a deploy that stays up restores nothing" ""
rm .live/cmd/gentalent/extra_local.go .state/backups.log

exec 8>.state/.deploy.lock
flock -n 8 || fail "test setup failed to acquire .deploy.lock"
touch .state/busy
run_deploy "$first"
rm -f .state/busy
exec 8>&-
expect "concurrent deploy is refused by deploy lock before busy/live inspection" 1 "$second" "Another deploy is already in progress"
expect_binary "concurrent locked deploy keeps running binary untouched" second
expect_backups "concurrent locked deploy takes no backup" ""

code=0
output="$(GENTALENT_SHIP_LOCK=1 scripts/deploy.sh --ship "$ahead" 2>&1)" || code=$?
expect "ship mode rejects missing parent deploy lock" 1 "$second" "Ship did not hold deploy lock"
expect_binary "unlocked ship mode keeps running binary untouched" second
expect_backups "unlocked ship mode takes no backup" ""

code=0
output="$( (exec 9>/dev/null; GENTALENT_SHIP_LOCK=1 scripts/deploy.sh --ship "$ahead") 2>&1)" || code=$?
expect "ship mode rejects unlocked fd 9" 1 "$second" "Ship did not hold deploy lock"

touch .state/assert-lock-held
code=0
output="$( (
  exec 9>.state/.deploy.lock
  flock -n 9 || exit 1
  GENTALENT_SHIP_LOCK=1 scripts/deploy.sh --ship "$ahead" >"$work/ship-lock.out" 2>&1 &
  dpid=$!
  exec 9>&-
  wait "$dpid"
) 2>&1 )" || code=$?
output="$(cat "$work/ship-lock.out" 2>/dev/null || true)$output"
rm -f .state/assert-lock-held
expect "ship mode holds inherited lock across parent exit and closes fd 9 for children" 0 "$ahead" "Live bot running"
live_at "$second"
rm -f .state/backups.log

touch .state/status-fails
run_deploy "$first"
expect "a deploy refuses when initial daemon status fails" 1 "$second" "Could not query live bot status"
expect_binary "a failed initial status query keeps the running binary untouched" second
expect_backups "a failed initial status query takes no backup" ""
rm -f .state/status-fails

touch .state/stop-and-status-fail
run_deploy "$first"
expect "a deploy refuses to back up when stop and status both fail" 1 "$second" "Live bot did not stop"
expect_binary "a failed stop and status keeps the running binary untouched" second
expect_backups "a failed stop and status takes no backup" ""
rm -f .state/stop-and-status-fail .state/status-fails

touch .state/running-null-pid
run_deploy "$first"
expect "a deploy refuses when running daemon has null pid" 1 "$second" "Could not query live bot status"
expect_binary "running null-pid refusal keeps binary untouched" second
expect_backups "running null-pid refusal takes no backup" ""
rm -f .state/running-null-pid

touch .state/stop-leaves-null-pid
run_deploy "$first"
expect "stop_bot refuses when running daemon has null pid" 1 "$second" "Live bot did not stop"
expect_binary "stop null-pid refusal keeps binary untouched" second
expect_backups "stop null-pid refusal takes no backup" ""
rm -f .state/stop-leaves-null-pid .state/running-null-pid

touch .state/stop-fails
run_deploy "$first"
expect "a deploy refuses to back up if the live bot fails to stop" 1 "$second" "Live bot did not stop"
expect_binary "a failed stop keeps the running binary untouched" second
expect_backups "a failed stop takes no backup" ""
rm -f .state/stop-fails

touch .state/backup-fails
run_deploy "$first"
expect "a failed backup leaves .live untouched" 1 "$second" "Backup failed"
expect_binary "a failed backup keeps the running binary untouched" second
[[ ! -e .state/stopped ]] || fail "a failed backup restarts the previous bot"
rm -f .state/backup-fails .state/backups.log

live_at "$first"
touch .state/malform-status-on-start
run_deploy "$second"
expect "steady_pid rejects malformed trailing daemon status JSON and rolls back" 1 "$first" "Rolling .live back to ${first:0:7}."
expect_binary "rollback after malformed steady status reinstalls the previous binary" first
[[ ! -e .state/stopped ]] || fail "rollback after malformed status restarts the live bot"
rm -f .state/malform-status-on-start .state/malformed-status .state/restores.log .state/backups.log

live_at "$first"
touch .state/fail-pin-target
run_deploy "$second"
expect "a failed pin restores previous commit and aborts deploy" 1 "$first" "Failed to pin ${second:0:7}"
expect_binary "a failed pin reinstalls the previous binary" first
[[ ! -e .state/stopped ]] || fail "a failed pin must restart the previously running bot"
rm -f .state/fail-pin-target .state/backups.log

live_at "$first"
printf '%s' "$second" >.state/fail-pin-checkout
run_deploy "$second"
expect "a failed git checkout inside pin aborts before installing target binary" 1 "$first" "Failed to pin ${second:0:7}"
expect_binary "a failed git checkout inside pin keeps previous binary" first
[[ ! -e .state/stopped ]] || fail "a failed git checkout inside pin restarts previous bot"
rm -f .state/fail-pin-checkout .state/backups.log

live_at "$first"
touch .state/fail-pin-target
printf '%s' "$first" >.state/fail-repin-previous
run_deploy "$second"
expect "a failed recovery re-pin leaves previous commit checked out" 1 "$second" "could not restore ${first:0:7}"
[[ -e .state/stopped ]] || fail "when restoring previous .live fails the bot must stay stopped"
rm -f .state/fail-pin-target .state/fail-repin-previous .state/backups.log

live_at "$first"
touch .state/crash
run_deploy "$second"
expect "a failed deploy rolls back to the previous commit" 1 "$first" "Rolling .live back to ${first:0:7}."
expect_binary "the rollback reinstalls the previous commit's binary" first
rollback_label="$(read_backup_label "failed deploy backup label" "${second:0:7}")"
expect_restores "the rollback first has the checkout's binary put back any database it migrated, with the bot stopped" \
  "third restore --live --if-newer-schema --label ${rollback_label} stopped live=second"
rm -f .state/restores.log .state/backups.log

live_at "$first"
run_deploy "$pre_restore"
expect "a failed downgrade to a pre-restore target rolls back via the checkout binary and restarts" 1 "$first" "Rolling .live back to ${first:0:7}."
expect_binary "the failed downgrade rollback reinstalls the previous commit's binary" first
[[ ! -e .state/stopped ]] || fail "the failed downgrade rollback restarts the live bot"
downgrade_label="$(read_backup_label "failed downgrade backup label" "${pre_restore:0:7}")"
expect_restores "the failed downgrade uses the checkout binary for restore" \
  "third restore --live --if-newer-schema --label ${downgrade_label} stopped live=pre-restore"
rm -f .state/restores.log .state/backups.log

live_at "$first"
touch .state/restore-fails
run_deploy "$second"
expect "a failed restore leaves the previous commit pinned with the bot stopped" 1 "$first" "leaving the live bot stopped"
expect_binary "a rollback whose restore failed still reinstalls the previous binary" first
[[ -e .state/stopped ]] || fail "a failed restore must leave the live bot stopped"
rm -f .state/crash .state/restore-fails .state/restores.log .state/backups.log

live_at "$first"
run_deploy "$third"
expect "the running bot's binary answers busy, not the target's, which expects a newer schema" 0 "$third" "Live bot running"
expect_binary "the target's binary is installed after its migration-dependent busy was not asked" third

live_at "$second"
run_deploy "$ahead"
expect "a deploy refuses a commit that is not on main" 1 "$second" "is not on main"

run_deploy --ship "$forked"
expect "a ship deploy refuses a commit that main could not fast-forward to" 1 "$second" "does not fast-forward main"

run_deploy --ship "$ahead"
expect "a ship deploy pins a branch commit that fast-forwards main" 0 "$ahead" "Live bot running"
expect_binary "a ship deploy installs the branch commit's tested binary" fourth
[[ "$(git rev-parse main)" == "$third" ]] || fail "the deploy moved main; only ship may, after the deploy succeeds"

rm -f .state/backups.log
live_at "$third"
run_deploy
expect "default deploy is idempotent when .live is already running main" 0 "$third" "Live bot already running ${third:0:7}"
expect_backups "idempotent default deploy takes no backup" ""

live_at "$second"
run_deploy
expect "default deploy advances .live when main moved ahead" 0 "$third" "Live bot running"
expect_binary "default deploy installs main's tested binary" third
rm -f .state/backups.log

exit "$failures"
