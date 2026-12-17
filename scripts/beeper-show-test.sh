#!/usr/bin/env bash
set -euo pipefail

bin="$(mktemp -d)"
trap 'rm -rf "$bin"' EXIT
cat > "$bin/gtk-launch" <<'SH'
#!/usr/bin/env bash
[[ $# == 1 && $1 == Beeper ]] || exit 1
echo "$1" >> "$0.calls"
SH
chmod +x "$bin/gtk-launch"
PATH="$bin:$PATH" mise run beeper-show
diff -u <(echo Beeper) "$bin/gtk-launch.calls"
echo "beeper-show checks passed"
