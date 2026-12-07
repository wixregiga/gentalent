#!/usr/bin/env bash
# Deploy a commit to the live bot: test it in a scratch checkout, check Beeper still behaves
# as doc/beeper-api.md says, pin .live to it, restart, and roll back if it does not stay up.
#   mise run deploy                    deploy HEAD
#   mise run deploy <commit>           deploy, or roll back to, a specific commit
#   mise run deploy -- --check [ref]   run every check, change nothing
# Runs only from the main checkout, which owns .live, config.json and the daemons. A real
# deploy takes only commits already on main. scripts/ship.sh passes --ship to deploy a branch
# commit that fast-forwards main, and moves main to it only after this deploy succeeds.
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."
root="$PWD"
common="$(dirname "$(realpath "$(git rev-parse --git-common-dir 9>&-)" 9>&-)" 9>&-)"
if [[ "$root" != "$common" ]]; then
  echo "Deploy from the main checkout ($common), not a worktree." >&2
  exit 1
fi

check_only=""
shipping=""
case "${1:-}" in
  --check) check_only=1; shift ;;
  --ship) shipping=1; shift ;;
esac
explicit_target="${1:-}"

# Resolve the tools here, at the trusted repo root, so nothing depends on how mise treats the
# mise.toml inside a scratch checkout or .live.
go="$(go env GOROOT 9>&-)/bin/go"
if ! jq="$(command -v jq)"; then
  echo "jq is missing, so the deploy cannot tell whether the bot stays up. Run mise install." >&2
  exit 1
fi

query_daemon_pid() {
  local raw pid
  raw="$(mise daemons status --json 9>&- 2>/dev/null)" || return 1
  pid="$(printf '%s\n' "$raw" | "$jq" -r '
    select(.name == "gentalent" and .status == "running")
    | if (.pid | (type == "number" or (type == "string" and length > 0))) then (.pid | tostring) else error("running daemon missing pid") end
  ' 2>/dev/null)" || return 1
  printf '%s' "$pid"
}

target="$(git rev-parse --verify "${1:-HEAD}^{commit}" 9>&-)"
echo "Target: $(git log -1 --format='%h %s' "$target" 9>&-)"
if [[ -n "$shipping" ]]; then
  if ! git merge-base --is-ancestor main "$target" 9>&-; then
    echo "${target:0:7} does not fast-forward main, so ship could not move main to it." >&2
    exit 1
  fi
elif [[ -z "$check_only" ]] && ! git merge-base --is-ancestor "$target" main 9>&-; then
  echo "${target:0:7} is not on main. Release it with: mise run ship <branch>." >&2
  exit 1
fi
if ! git show "$target:mise.toml" 9>&- | grep -q '\./\.live/scripts/run-gentalent-live\.sh' 9>&-; then
  echo "$target predates the pinned .live layout; deploying it would run the working tree." >&2
  exit 1
fi
if ! git show "$target:scripts/run-gentalent-live.sh" 9>&- 2>/dev/null | grep -q 'bin/gentalent' 9>&-; then
  echo "${target:0:7} does not start .live/bin/gentalent, the binary the deploy tests and installs." >&2
  exit 1
fi

lock_acquired=""
if [[ -z "$check_only" && -z "$shipping" && -z "$explicit_target" ]]; then
  mkdir -p "$root/.state" 9>&-
  exec 9>"$root/.state/.deploy.lock"
  if ! flock -n 9; then
    echo "Another deploy is already in progress." >&2
    exit 1
  fi
  lock_acquired=1
  if [[ -e .live && "$(git -C .live rev-parse --show-toplevel 9>&- 2>/dev/null)" == "$root/.live" \
    && -z "$(git -C .live status --porcelain --untracked-files=all 9>&-)" \
    && "$(git -C .live rev-parse HEAD 9>&- 2>/dev/null || true)" == "$target" \
    && -x .live/bin/gentalent ]] \
    && pid="$(query_daemon_pid 2>/dev/null)" && [[ -n "$pid" ]]; then
    echo "Live bot already running ${target:0:7} (pid $pid); nothing to deploy."
    exit 0
  fi
fi

scratch="$(mktemp -d 9>&-)"
cleanup() {
  git worktree remove --force "$scratch/code" 9>&- >/dev/null 2>&1 || true
  rm -rf "$scratch" 9>&-
  git worktree prune 9>&-
}
trap cleanup EXIT
git worktree add --quiet --detach "$scratch/code" "$target" 9>&-
gentalent="$scratch/bin/gentalent"
if ! (cd "$scratch/code" && "$go" build -o "$gentalent" ./cmd/gentalent && "$go" vet ./... && "$go" test ./...) >"$scratch/tests.log" 2>&1 9>&-; then
  tail -n 30 "$scratch/tests.log"
  echo "Tests failed at $target; live bot untouched." >&2
  exit 1
fi
echo "Tests passed."

"$gentalent" --config "$root/config.json" doctor --contract 9>&-

ship_locked="${GENTALENT_SHIP_LOCK:-}"
unset GENTALENT_SHIP_LOCK
if [[ -z "$check_only" && -z "$lock_acquired" ]]; then
  mkdir -p "$root/.state" 9>&-
  if [[ -n "$shipping" && -n "$ship_locked" ]]; then
    if ! (: >&9) 2>/dev/null || (exec 8>"$root/.state/.deploy.lock" && flock -n 8); then
      echo "Ship did not hold deploy lock." >&2
      exit 1
    fi
  else
    exec 9>"$root/.state/.deploy.lock"
    if ! flock -n 9; then
      echo "Another deploy is already in progress." >&2
      exit 1
    fi
  fi
fi

if [[ -e .live && "$(git -C .live rev-parse --show-toplevel 9>&- 2>/dev/null)" != "$root/.live" ]]; then
  echo ".live exists but is not a git worktree; refusing to touch it." >&2
  exit 1
fi
# A checkout keeps local edits, so a dirty .live would run code no test saw.
if [[ -e .live && -n "$(git -C .live status --porcelain --untracked-files=all 9>&-)" ]]; then
  echo ".live has local changes, so pinning it would run untested code. Nothing was changed." >&2
  git -C .live status --short --untracked-files=all 9>&- >&2
  echo "Move them out of .live (commit them on a branch and ship it, or delete them), then deploy again." >&2
  exit 1
fi
previous="$(git -C .live rev-parse HEAD 9>&- 2>/dev/null || true)"

# Ask the running bot's own binary: its searches are the ones a restart abandons, and it reads the
# databases at the schema it migrated them to. Before the first deploy there is none to ask.
running="$gentalent"
if [[ -x .live/bin/gentalent ]]; then
  running="$root/.live/bin/gentalent"
fi
if ! "$running" --config "$root/config.json" busy --live 9>&-; then
  # A restart abandons a running photo or who search for good (it is never rerun).
  echo "The live bot is mid-operation (an AI search is running). Try again in a few minutes." >&2
  exit 1
fi

if [[ -n "$check_only" ]]; then
  echo "Check only: would pin .live ${previous:+from ${previous:0:7} }to ${target:0:7} and restart."
  exit 0
fi

# pin COMMIT [BINARY]: check out COMMIT in .live and install BINARY, the bot built and tested
# from that commit, as .live/bin/gentalent. Never build in .live: it may hold ignored files.
pin() {
  if [[ -d .live ]]; then
    git -C .live checkout --quiet --detach "$1" 9>&- || return 1
  else
    git worktree add --quiet --detach .live "$1" 9>&- || return 1
  fi
  if [[ -n "${2:-}" ]]; then
    mkdir -p .live/bin 9>&- || return 1
    if ! cp "$2" .live/bin/gentalent.new 9>&- \
      || ! chmod 755 .live/bin/gentalent.new 9>&- \
      || ! mv .live/bin/gentalent.new .live/bin/gentalent 9>&-; then
      rm -f .live/bin/gentalent.new 9>&-
      return 1
    fi
  fi
}

# Not `mise daemons restart`: that is pitchfork's `start --force`, which also force-restarts
# dependencies, and it restarted the Beeper app on the first deploy. Stop and start only gentalent.
stop_bot() {
  timeout 60 mise daemons stop gentalent 9>&- || true
  local pid=""
  for _ in $(seq 1 5); do
    if pid="$(query_daemon_pid)" && [[ -z "$pid" ]]; then
      return 0
    fi
    sleep 1 9>&-
  done
  pid="$(query_daemon_pid)" && [[ -z "$pid" ]]
}

steady_pid() {
  local old="$1" pid check
  for _ in $(seq 1 12); do
    sleep 5 9>&-
    if pid="$(query_daemon_pid 2>/dev/null)" && [[ -n "$pid" && "$pid" != "$old" ]]; then
      sleep 10 9>&-
      if check="$(query_daemon_pid 2>/dev/null)" && [[ "$check" == "$pid" ]]; then
        echo "$pid"
        return 0
      fi
    fi
  done
  return 1
}

previous_binary=""
if [[ -x .live/bin/gentalent ]]; then
  previous_binary="$scratch/previous-gentalent"
  cp .live/bin/gentalent "$previous_binary" 9>&-
fi
if ! old_pid="$(query_daemon_pid)"; then
  echo "Could not query live bot status; refusing to deploy ${target:0:7}." >&2
  exit 1
fi
if ! stop_bot; then
  echo "Live bot did not stop (pid $(query_daemon_pid 2>/dev/null || true)); refusing to take checkpoint or deploy ${target:0:7}." >&2
  exit 1
fi
# Stop the bot and verify it is no longer running before taking the checkpoint so both nominations
# and messaging databases match the same cursor and processed-message boundary, and run this
# checkout's gentalent so older commits still get backed up cleanly.
checkpoint_label="before-${target:0:7}-$(date -u +%Y%m%d%H%M%S 9>&-)-$$"
if ! "$go" run ./cmd/gentalent --config "$root/config.json" backup --live --require-stopped --label "$checkpoint_label" 9>&-; then
  echo "Backup failed; restarting previous live bot without deploying ${target:0:7}." >&2
  if [[ -n "$old_pid" ]]; then
    timeout 120 mise daemons start gentalent 9>&- || true
  fi
  exit 1
fi

if ! pin "$target" "$gentalent"; then
  if [[ -n "$previous" ]]; then
    if ! pin "$previous" "$previous_binary"; then
      echo "Failed to pin ${target:0:7} and could not restore ${previous:0:7}; leaving the live bot stopped." >&2
      exit 1
    fi
  fi
  if [[ -n "$old_pid" ]]; then
    timeout 120 mise daemons start gentalent 9>&- || true
  fi
  echo "Failed to pin ${target:0:7}; restored previous live state and aborted deploy." >&2
  exit 1
fi
timeout 120 mise daemons start gentalent 9>&- || true
if pid="$(steady_pid "$old_pid")"; then
  echo "Live bot running $(git -C .live log -1 --format='%h %s' 9>&-) (pid $pid)."
  exit 0
fi

echo "Live bot did not stay up on ${target:0:7}." >&2
mise daemons logs gentalent -n 20 >&2 9>&- || true
if [[ -z "$previous" ]]; then
  echo "No earlier pinned commit to roll back to; .live stays on ${target:0:7}." >&2
  exit 1
fi
echo "Rolling .live back to ${previous:0:7}." >&2
failed_pid="$(query_daemon_pid 2>/dev/null || true)"
if ! stop_bot; then
  echo "Failed live bot did not stop (pid $(query_daemon_pid 2>/dev/null || true)); refusing to restore databases while it is running." >&2
  exit 1
fi
# The target may have migrated a database past what the previous binary knows, and that binary
# refuses a newer schema. Run this checkout's gentalent (even if the failed target predates
# restore) so paired pre-deploy backups still restore cleanly whenever any schema advanced.
if ! "$go" run ./cmd/gentalent --config "$root/config.json" restore --live --if-newer-schema --label "$checkpoint_label" 9>&-; then
  pin "$previous" "$previous_binary" || true
  echo "Restoring the backup taken before ${target:0:7} failed; leaving the live bot stopped so databases are not started in a split state." >&2
  exit 1
fi
if ! pin "$previous" "$previous_binary"; then
  echo "Could not restore ${previous:0:7} into .live; leaving the live bot stopped." >&2
  exit 1
fi
timeout 120 mise daemons start gentalent 9>&- || true
if pid="$(steady_pid "$failed_pid")"; then
  echo "Rolled back; live bot running ${previous:0:7} (pid $pid)." >&2
else
  echo "Rollback did not come up either. Check: mise daemons logs gentalent" >&2
fi
exit 1
