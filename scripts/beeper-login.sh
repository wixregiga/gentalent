#!/usr/bin/env bash
set -euo pipefail

root="$(dirname "$(realpath "$(git rev-parse --git-common-dir)")")"
if [[ "$PWD" != "$root" || ! -x .live/bin/gentalent ]]; then
  echo "Run beeper-login from the main checkout with the deployed bot." >&2
  exit 1
fi

exec 9>.state/.deploy.lock
flock -n 9 || { echo "A deploy or login is in progress." >&2; exit 1; }
.live/bin/gentalent busy --live
if command -v gtk-launch >/dev/null; then
  gtk-launch Beeper 9>&- >/dev/null 2>&1 || echo "Open Beeper Desktop to approve GenTalent." >&2
fi
go run ./cmd/gentalent beeper-login
.live/bin/gentalent doctor --chat
.live/bin/gentalent busy --live
mise daemons stop gentalent 9>&-
mise daemons start gentalent 9>&-
