#!/usr/bin/env bash
set -euo pipefail
[[ "${SETUPMJR_DOWNLOAD_BASE_URL:-}" == file:///* ]] || { echo "Use a local release fixture." >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp/home" XDG_STATE_HOME="$tmp/state" SETUPMJR_BINARY_NAME=setupmjr
bin="$HOME/.local/bin"
target="$bin/setupmjr"
record="$XDG_STATE_HOME/setupmjr/install-dir"
mkdir -p "$tmp/tools"
# Keep real standalone and system installations off the fixture PATH.
for tool in bash curl awk uname mktemp mkdir stat cp mv ln chmod head tr rm sha256sum; do
  ln -s "$(command -v "$tool")" "$tmp/tools/$tool"
done
ln -s /bin/true "$tmp/tools/repos"
run_install() {
  PATH="$bin:$tmp/tools" bash install-local.sh
}
refuse() {
  if run_install; then echo "expected installer to refuse unsafe state"; exit 1; fi
}

cellar="$HOME/homebrew/Cellar/setupmjr/1"
mkdir -p "$cellar" "$HOME/.local"
printf original > "$cellar/setupmjr"
ln -s "$cellar" "$bin"
refuse
test "$(cat "$cellar/setupmjr")" = original
rm "$bin"
chmod 0775 "$HOME/.local"
refuse
test ! -e "$target"
chmod 0755 "$HOME/.local"
chmod 0775 "$bin"
refuse
test ! -e "$target"
rmdir "$bin" "$HOME/.local"
mkdir "$record"
refuse
test ! -e "$target"
rmdir "$record" "$bin" "$HOME/.local"
(umask 002; run_install)
test -x "$target"
test "$(stat -c %a "$bin")" = 700
test "$(stat -c %a "$HOME/.local")" = 700
mv() {
  if [[ "${3:-}" == "$XDG_STATE_HOME/setupmjr/install-dir" ]]; then return 1; fi
  command mv "$@"
}
export -f mv
printf old > "$target"
refuse
test "$(cat "$target")" = old
rm "$target"
refuse
test ! -e "$target"
unset -f mv
mkdir "$bin/.setupmjr-self-update"
printf saved > "$bin/.setupmjr-self-update/backup"
refuse
test ! -e "$target"
test "$(cat "$bin/.setupmjr-self-update/backup")" = saved
mv "$bin/.setupmjr-self-update" "$tmp/previous"
run_install
test -x "$target"
