#!/usr/bin/env bash
# install-local.sh - Install setupmjr CLI to a predictable user-local directory.

set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m'

RELEASE_REPO="${SETUPMJR_RELEASE_REPO:-MiguelRodo/setupmjr}"
BINARY_NAME="${SETUPMJR_BINARY_NAME:-setupmjr}"
DOWNLOAD_BASE_URL="${SETUPMJR_DOWNLOAD_BASE_URL:-}"
INSTALL_DIR="${SETUPMJR_INSTALL_DIR:-}"
STATE_DIR="${XDG_STATE_HOME:-$HOME/.local/state}/setupmjr"
STATE_FILE="${STATE_DIR}/install-dir"

map_os() {
  case "$(uname -s)" in
    Linux) echo "linux" ;;
    Darwin) echo "darwin" ;;
    *)
      echo -e "${RED}Error: Unsupported OS: $(uname -s)${NC}" >&2
      exit 1
      ;;
  esac
}

map_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *)
      echo -e "${RED}Error: Unsupported architecture: $(uname -m)${NC}" >&2
      exit 1
      ;;
  esac
}

choose_user_bin() {
  local dir
  local -a path_entries
  IFS=':' read -r -a path_entries <<< "$PATH"
  for dir in "${path_entries[@]}"; do
    # Only conventional user bin directories, never arbitrary writable PATH entries.
    dir="${dir/#\~/$HOME}"
    while [[ "$dir" == */ && "$dir" != / ]]; do dir="${dir%/}"; done
    case "$dir" in
      "$HOME/.local/bin"|"$HOME/bin"|"$HOME/.bin")
        if [ -d "$dir" ] && [ -w "$dir" ] && [ -x "$dir" ]; then
          printf '%s\n' "$dir"
          return
        fi
        ;;
    esac
  done
  printf '%s\n' "$HOME/.local/bin"
}

echo -e "${GREEN}Installing setupmjr CLI...${NC}"
echo

if ! command -v curl >/dev/null 2>&1; then
  echo -e "${RED}Error: curl is required but not installed.${NC}" >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  sha256_tool=(sha256sum)
elif command -v shasum >/dev/null 2>&1; then
  sha256_tool=(shasum -a 256)
else
  echo 'Error: sha256sum or shasum is required; refusing unverified installation.' >&2
  exit 1
fi

if [ -z "$INSTALL_DIR" ]; then
  INSTALL_DIR="$(choose_user_bin)"
fi
case "$INSTALL_DIR" in
  /*) ;;
  *) echo 'Error: SETUPMJR_INSTALL_DIR must be an absolute path.' >&2; exit 1 ;;
esac
if [[ ! "$RELEASE_REPO" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ || ! "$BINARY_NAME" =~ ^[A-Za-z0-9_-]+$ ]]; then
  echo 'Error: invalid release repository or binary name.' >&2
  exit 1
fi
OS_NAME="$(map_os)"
ARCH_NAME="$(map_arch)"
echo "Detected platform: ${OS_NAME}/${ARCH_NAME}"
echo "Install directory: ${INSTALL_DIR}"

ASSET_CANDIDATES=(
  "${BINARY_NAME}_${OS_NAME}_${ARCH_NAME}"
  "${BINARY_NAME}-${OS_NAME}-${ARCH_NAME}"
)

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/setupmjr-install.XXXXXX")"
trap 'rm -rf "$TMP_DIR"' EXIT
TMP_BIN="$TMP_DIR/binary"
TMP_SUM="$TMP_DIR/checksums.txt"
DOWNLOADED_ASSET=""
expected_sum=""

# Keep the installer for first installs. A managed command must never be shadowed.
check_user_location() {
  case "$1/" in
    /usr/*|/bin/*|*/Cellar/*|*/homebrew/*|*/linuxbrew/*)
      echo 'Error: use a user-local installation directory.' >&2
      exit 1 ;;
  esac
}
check_user_location "$INSTALL_DIR"
if [[ ${SETUPMJR_VERSION+x} && -z "$SETUPMJR_VERSION" ]]; then
  echo 'Error: SETUPMJR_VERSION must be latest or X.Y.Z, not empty.' >&2
  exit 1
fi
while IFS= read -r existing; do
  if [[ "$existing" != "$INSTALL_DIR/$BINARY_NAME" ]]; then
    echo "Error: found $existing. Use its existing upgrade path (brew upgrade or apt-get install --only-upgrade for managed installs)." >&2
    exit 1
  fi
done < <(type -aP "$BINARY_NAME" || true)
if [[ -e "$INSTALL_DIR/$BINARY_NAME" && ! -O "$INSTALL_DIR/$BINARY_NAME" ]]; then
  echo 'Error: existing executable belongs to another user.' >&2
  exit 1
fi
immutable=false
selector=latest
if [[ -n "${SETUPMJR_VERSION:-}" && "$SETUPMJR_VERSION" != latest ]]; then
  if [[ ! "$SETUPMJR_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ || -n "$DOWNLOAD_BASE_URL" ]]; then
    echo 'Error: use SETUPMJR_VERSION=X.Y.Z with GitHub Releases.' >&2
    exit 1
  fi
  selector="tags/v$SETUPMJR_VERSION"
fi

# Resolve the release once. The tag and digest come from the same GitHub release
# metadata response; the actual binary is fetched from that tag, not latest.
if [ -z "$DOWNLOAD_BASE_URL" ]; then
  curl -fsSL "https://api.github.com/repos/${RELEASE_REPO}/releases/$selector" -o "$TMP_DIR/release.json"
  if command -v jq >/dev/null 2>&1; then
    selection="$(jq -er --arg first "${ASSET_CANDIDATES[0]}" --arg second "${ASSET_CANDIDATES[1]}" '
      select(.draft == false and .prerelease == false) | . as $release |
      ([.assets[] | select(.name == $first)] | if length == 0 then [$release.assets[] | select(.name == $second)] else . end) |
      if length != 1 or .[0].state != "uploaded" then error("expected exactly one release asset") else .[0] end |
      [$release.tag_name, .name, .digest, ($release.immutable // false)] | @tsv' "$TMP_DIR/release.json")"
  elif command -v python3 >/dev/null 2>&1; then
    selection="$(python3 - "$TMP_DIR/release.json" "${ASSET_CANDIDATES[@]}" <<'PY'
import json
import sys

with open(sys.argv[1], encoding='utf-8') as source:
    release = json.load(source)
if release['draft'] or release['prerelease']:
    sys.exit('Error: expected a published stable release')
for name in sys.argv[2:]:
    matches = [asset for asset in release['assets'] if asset['name'] == name]
    if matches:
        if len(matches) != 1 or matches[0]['state'] != 'uploaded':
            sys.exit('Error: duplicate or incomplete release asset')
        print(release['tag_name'], name, matches[0].get('digest') or '', str(release.get('immutable', False)).lower(), sep='\t')
        break
else:
    sys.exit('Error: release binary not found')
PY
    )"
  else
    echo 'Error: jq or python3 is required to read GitHub release digests.' >&2
    exit 1
  fi
  IFS=$'\t' read -r tag DOWNLOADED_ASSET digest immutable <<< "$selection"
  if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ || ! "$digest" =~ ^sha256:[0-9a-fA-F]{64}$ ]] ||
     [[ "$DOWNLOADED_ASSET" != "${ASSET_CANDIDATES[0]}" && "$DOWNLOADED_ASSET" != "${ASSET_CANDIDATES[1]}" ]]; then
    echo 'Error: missing or invalid release tag, asset or SHA-256 digest; refusing installation.' >&2
    exit 1
  fi
  if [[ "$selector" != latest && "$selector" != "tags/$tag" ]]; then
    echo 'Error: release did not match requested version.' >&2
    exit 1
  fi
  expected_sum="${digest#sha256:}"
  DOWNLOAD_BASE_URL="https://github.com/${RELEASE_REPO}/releases/download/${tag}"
  curl -fsSL "${DOWNLOAD_BASE_URL}/${DOWNLOADED_ASSET}" -o "$TMP_BIN"
else
  # Explicit mirror/fixture URLs must supply checksums.txt for their exact assets.
  for asset in "${ASSET_CANDIDATES[@]}"; do
    if curl -fsSL "${DOWNLOAD_BASE_URL}/${asset}" -o "$TMP_BIN"; then
      DOWNLOADED_ASSET="$asset"
      break
    fi
  done
  if [ -z "$DOWNLOADED_ASSET" ]; then
    echo 'Error: release binary not found.' >&2
    exit 1
  fi
  curl -fsSL "${DOWNLOAD_BASE_URL}/checksums.txt" -o "$TMP_SUM"
  expected_sum="$(awk -v asset="$DOWNLOADED_ASSET" '$2 == asset || $2 == "*" asset {print $1}' "$TMP_SUM")"
fi

if [[ ! "$expected_sum" =~ ^[0-9a-fA-F]{64}$ ]]; then
  echo 'Error: expected exactly one valid SHA-256 checksum; refusing installation.' >&2
  exit 1
fi
actual_sum="$("${sha256_tool[@]}" "$TMP_BIN" | awk '{print $1}')"
if [[ "$(printf '%s' "$expected_sum" | tr A-F a-f)" != "$actual_sum" ]]; then
  echo "Error: checksum verification failed for ${DOWNLOADED_ASSET}." >&2
  exit 1
fi
if [[ "$immutable" == true ]]; then
  if command -v gh >/dev/null; then
    mv "$TMP_BIN" "$TMP_DIR/$DOWNLOADED_ASSET"
    TMP_BIN="$TMP_DIR/$DOWNLOADED_ASSET"
    gh release verify-asset "$tag" "$TMP_BIN" --repo "github.com/$RELEASE_REPO"
  else
    echo 'GitHub CLI unavailable. Verified the release API digest only.' >&2
  fi
fi
echo "Verified SHA-256 for ${DOWNLOADED_ASSET}."

# Only touch the installation after integrity verification succeeds.
(umask 077; mkdir -p "$INSTALL_DIR" "$STATE_DIR")
physical="$(cd -P "$INSTALL_DIR" && pwd -P)"
check_user_location "$physical"
directories=("$INSTALL_DIR" "$STATE_DIR")
if [[ "${INSTALL_DIR%/}" == "$HOME/.local/bin" ]]; then directories+=("$HOME/.local"); fi
for dir in "${directories[@]}"; do
  mode="$(stat -c %a "$dir" 2>/dev/null || stat -f %Lp "$dir")"
  if [[ -L "$dir" || ! -O "$dir" ]] || (( (8#$mode & 0222) != 0200 )); then
    echo "Error: $dir must be a real directory writable only by its owner. Choose a private directory." >&2
    exit 1
  fi
done
target="$INSTALL_DIR/$BINARY_NAME"
for file in "$target" "$STATE_FILE"; do
  if [[ -L "$file" || ( -e "$file" && ! -f "$file" ) ]]; then
    echo "Error: refusing unsafe target $file." >&2
    exit 1
  fi
done
backup="$INSTALL_DIR/.$BINARY_NAME-self-update"
if [[ -e "$backup" || -L "$backup" ]]; then
  echo "Error: existing update data at $backup. Use self-update or move the backup aside before reinstalling." >&2
  exit 1
fi
if [ -f "$STATE_FILE" ]; then
  previous_dir="$(head -n 1 "$STATE_FILE")"
  if [ -n "$previous_dir" ] && [ "$previous_dir" != "$INSTALL_DIR" ]; then
    echo "Notice: previous recorded install directory: ${previous_dir}" >&2
    echo "Its binary has not been removed; check type -a ${BINARY_NAME} and remove the old copy manually if appropriate." >&2
  fi
fi
if [[ ! -s "$TMP_BIN" ]]; then echo 'Empty release binary.' >&2; exit 1; fi
stage="$(mktemp -d "$INSTALL_DIR/.setupmjr-install.XXXXXX")"
trap 'rm -rf "$TMP_DIR" "$stage"; if [[ -n "${record:-}" ]]; then rm -f "$record"; fi' EXIT
record="$(mktemp "$STATE_DIR/.install-dir.XXXXXX")"
printf '%s\n' "$INSTALL_DIR" > "$record"
cp "$TMP_BIN" "$stage/new"
chmod 0755 "$stage/new"
if [[ -f "$target" ]]; then ln "$target" "$stage/old"; fi
mv -f "$stage/new" "$target"
if ! mv -f "$record" "$STATE_FILE"; then
  if [[ -e "$stage/old" ]]; then
    if ! mv -f "$stage/old" "$target"; then
      echo "Error: previous executable retained at $stage/old" >&2
      trap 'rm -rf "$TMP_DIR"; rm -f "$record"' EXIT
    fi
  else
    rm -f "$target"
  fi
  exit 1
fi

echo
echo -e "${GREEN}✓ Installed ${BINARY_NAME} (${DOWNLOADED_ASSET}) to ${INSTALL_DIR}/${BINARY_NAME}${NC}"

echo "Installing bundled dependencies..."
if ! command -v repos >/dev/null 2>&1; then
  "${INSTALL_DIR}/${BINARY_NAME}" install --repos
fi

echo "Run: ${BINARY_NAME} --help"

# Report shadowing as well as a missing PATH entry. Never edit shell startup files.
resolved="$(type -P "$BINARY_NAME" || true)"
if [ "$resolved" != "${INSTALL_DIR}/${BINARY_NAME}" ]; then
  echo "Notice: ${BINARY_NAME} does not resolve to the newly installed binary." >&2
  [ -z "$resolved" ] || echo "Currently resolves to: ${resolved}" >&2
  printf 'Add this to your shell startup file (then reload the shell):\n  export PATH=%q:"$PATH"\n' "$INSTALL_DIR"
fi
