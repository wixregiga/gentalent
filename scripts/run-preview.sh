#!/usr/bin/env bash
set -euo pipefail

unset ELECTRON_RUN_AS_NODE
export PATH="$PATH:$HOME/.local/share/mise/shims:$HOME/.local/bin"

root="$(cd "$(dirname "$(realpath "$0")")/.." && pwd)"
cd "$root"

go_bin="$(go env GOROOT)/bin/go"
preview_dir="$root/.preview"
bot="$preview_dir/bin/gentalent"
mkdir -p "$preview_dir/bin"
"$go_bin" build -o "$bot.new" ./cmd/gentalent
mv "$bot.new" "$bot"

exec "$bot" preview --state-dir "$preview_dir" "$@"
