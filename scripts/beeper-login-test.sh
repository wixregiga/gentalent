#!/usr/bin/env bash
set -euo pipefail

script="$(realpath scripts/beeper-login.sh)"
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
cd "$root"
git init -q
mkdir -p .live/bin .state bin
export PATH="$root/bin:$PATH"
cat >bin/tool <<'SH'
#!/usr/bin/env bash
set -eu
echo "$(basename "$0") $*" >> calls
if [[ "$*" == "${fail:-}" ]]; then exit 1; fi
SH
chmod +x bin/tool
for tool in go gtk-launch mise; do ln -s tool "bin/$tool"; done
ln -s "$root/bin/tool" .live/bin/gentalent
for fail in "busy --live" "run ./cmd/gentalent beeper-login" "doctor --chat" "daemons stop gentalent"; do
  : >calls
  if fail="$fail" "$script"; then echo "Ignored failed $fail"; exit 1; fi
  if grep -q 'mise daemons start' calls; then echo "Started after failed $fail"; exit 1; fi
  if [[ "$fail" != "daemons stop gentalent" ]] && grep -q '^mise ' calls; then echo "Stopped after failed $fail"; exit 1; fi
done
: >calls
"$script"
diff -u - calls <<'CALLS'
gentalent busy --live
gtk-launch Beeper
go run ./cmd/gentalent beeper-login
gentalent doctor --chat
gentalent busy --live
mise daemons stop gentalent
mise daemons start gentalent
CALLS
echo "beeper-login checks passed"
