#!/usr/bin/env bash
set -euo pipefail

scenario="${1:?scenario required}"
bin="${2:?setupmjr binary required}"

root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
export HOME="$root/home"
export XDG_CONFIG_HOME="$HOME/.config"
export GIT_CONFIG_NOSYSTEM=1
mkdir -p "$HOME" "$root/bin"
PATH="$(dirname "$bin"):$root/bin:$PATH"
export PATH

install_fake_gh() {
  cat > "$root/bin/gh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${FAKE_GH_LOG:?}"
if [ "${1:-} ${2:-}" = "auth status" ]; then
  [ "${FAKE_GH_AUTHENTICATED:-0}" = "1" ]
  exit $?
fi
if [ "${1:-} ${2:-}" = "auth setup-git" ]; then
  [ "${FAKE_GH_AUTHENTICATED:-0}" = "1" ] || exit 1
  git config --global --replace-all credential.https://github.com.helper ''
  git config --global --add credential.https://github.com.helper '!gh auth git-credential'
  exit 0
fi
if [ "${1:-} ${2:-}" = "auth git-credential" ]; then
  operation="${3:-}"
  cat >/dev/null
  if [ "$operation" = "get" ]; then
    printf 'username=oauth2\npassword=%s\n' "${FAKE_GH_TOKEN:?}"
  fi
  exit 0
fi
exit 2
EOF
  chmod +x "$root/bin/gh"
  export FAKE_GH_LOG="$root/gh.log"
  : > "$FAKE_GH_LOG"
}

secret_in_managed_files() {
  local token="$1"
  local path
  for path in "$HOME/.gitconfig" "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.bashrc.d/login.sh" "$HOME/.zshrc.d/login.sh"; do
    if [ -f "$path" ] && grep -Fq "$token" "$path"; then
      echo "secret leaked into $path" >&2
      return 0
    fi
  done
  return 1
}

assert_token_fallback() {
  local token="$1"
  local token_file="$HOME/.config/setupmjr/auth/github.token"

  test -f "$token_file"
  test "$(cat "$token_file")" = "$token"
  test "$(stat -c '%a' "$HOME/.config/setupmjr/auth")" = "700"
  test "$(stat -c '%a' "$token_file")" = "600"

  if secret_in_managed_files "$token"; then
    exit 1
  fi

  for shell_name in bash zsh; do
    rc="$HOME/.${shell_name}rc"
    login="$HOME/.${shell_name}rc.d/login.sh"
    test -f "$rc"
    test -f "$login"
    ! grep -q '^# setupmjr-github-token:start$' "$rc"
    test "$(grep -c '^# setupmjr-github-token:start$' "$login")" = "1"
    grep -Fq 'github.token' "$login"
  done

  unset GH_TOKEN GITHUB_TOKEN
  creds="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill)"
  grep -Fq 'username=x-access-token' <<<"$creds"
  grep -Fq "password=$token" <<<"$creds"

  bash -c 'source "$HOME/.bashrc"; test "$GH_TOKEN" = "'"$token"'"'
  zsh_path="$(command -v zsh || true)"
  if [ -n "$zsh_path" ]; then
    "$zsh_path" -c 'source "$HOME/.zshrc"; test "$GH_TOKEN" = "'"$token"'"'
  fi
}

case "$scenario" in
  inherited-helpers)
    install_fake_gh
    unset GIT_CONFIG_NOSYSTEM GH_TOKEN GITHUB_TOKEN
    export GIT_CONFIG_SYSTEM="$root/system.gitconfig"
    export GIT_TERMINAL_PROMPT=0
    git config --system credential.helper "!f() { printf 'username=system\\npassword=fixture-only\\n'; }; f"
    git init -q "$root/repo"
    cd "$root/repo"

    # Local gh selection must win over the system helper inside this checkout.
    export FAKE_GH_AUTHENTICATED=1 FAKE_GH_TOKEN='fixture-gh'
    "$bin" git auth --local </dev/null
    creds="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill)"
    grep -Fxq "password=$FAKE_GH_TOKEN" <<<"$creds"

    # Migrate an old global configuration and rerun with a Codespaces-style helper.
    cd "$root"
    git config --global credential.https://github.com.helper old-helper
    export GH_TOKEN='fixture-pat' GITHUB_TOKEN='fixture-container-token'
    for _ in 1 2; do
      "$bin" git auth text </dev/null
      mapfile -t helpers < <(git config --global --get-all credential.https://github.com.helper)
      test "${#helpers[@]}" = 2
      test -z "${helpers[0]}"
      test -n "${helpers[1]}"
      creds="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill)"
      grep -Fxq "password=$GH_TOKEN" <<<"$creds"
    done
    creds="$(printf 'protocol=https\nhost=example.org\n\n' | git credential fill)"
    grep -Fxq 'password=fixture-only' <<<"$creds"
    ;;

  hpc-text)
    install_fake_gh
    export FAKE_GH_AUTHENTICATED=1 FAKE_GH_TOKEN=unused
    export GH_TOKEN=fixture-cluster
    unset GITHUB_PAT GITHUB_TOKEN
    git config --global user.name test
    git config --global user.email test@example.org
    "$bin" hpc git </dev/null
    test ! -s "$FAKE_GH_LOG"
    assert_token_fallback fixture-cluster
    ;;

  token-env)
    install_fake_gh
    export FAKE_GH_AUTHENTICATED=0
    export FAKE_GH_TOKEN='unused'
    token='ghp_setupmjr_actions_env_token'
    export GH_TOKEN="$token"
    unset GITHUB_TOKEN || true
    "$bin" git auth </dev/null
    assert_token_fallback "$token"

    export GH_TOKEN="$token"
    "$bin" git auth </dev/null
    test "$(grep -c '^# setupmjr-github-token:start$' "$HOME/.bashrc.d/login.sh")" = "1"
    test "$(grep -c '^# setupmjr-github-token:start$' "$HOME/.zshrc.d/login.sh")" = "1"
    test "$(cat "$HOME/.config/setupmjr/auth/github.token")" = "$token"
    ;;

  existing-token)
    install_fake_gh
    export FAKE_GH_AUTHENTICATED=0
    export FAKE_GH_TOKEN='unused'
    token='ghp_setupmjr_actions_existing_token'
    mkdir -p "$HOME/.config/setupmjr/auth"
    chmod 700 "$HOME/.config/setupmjr/auth"
    printf '%s\n' "$token" > "$HOME/.config/setupmjr/auth/github.token"
    chmod 600 "$HOME/.config/setupmjr/auth/github.token"
    unset GH_TOKEN GITHUB_TOKEN || true
    "$bin" git auth </dev/null
    assert_token_fallback "$token"
    ;;

  gh-helper)
    install_fake_gh
    token='ghp_setupmjr_actions_gh_token'
    export FAKE_GH_AUTHENTICATED=1
    export FAKE_GH_TOKEN="$token"
    unset GH_TOKEN GITHUB_TOKEN || true

    "$bin" git auth </dev/null
    grep -Fq 'auth status --hostname github.com' "$FAKE_GH_LOG"
    grep -Fq 'auth setup-git --hostname github.com' "$FAKE_GH_LOG"
    test ! -e "$HOME/.config/setupmjr/auth/github.token"

    creds="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill)"
    grep -Fq 'username=oauth2' <<<"$creds"
    grep -Fq "password=$token" <<<"$creds"
    ;;

  gh-unavailable-piped-token)
    install_fake_gh
    export FAKE_GH_AUTHENTICATED=0
    export FAKE_GH_TOKEN='unused'
    token='ghp_setupmjr_actions_piped_token'
    unset GH_TOKEN GITHUB_TOKEN || true
    printf '%s\n' "$token" | "$bin" git auth
    assert_token_fallback "$token"
    ;;

  legacy-login-migration)
    install_fake_gh
    export FAKE_GH_AUTHENTICATED=0
    export FAKE_GH_TOKEN='unused'
    old_token='ghp_setupmjr_legacy_leaked_token'
    new_token='ghp_setupmjr_actions_migrated_token'
    mkdir -p "$HOME/.bashrc.d" "$HOME/.zshrc.d"
    for path in "$HOME/.bashrc.d/login.sh" "$HOME/.zshrc.d/login.sh"; do
      cat > "$path" <<EOF
KEEP_ME=yes
GITHUB_USERNAME="miguel"
GH_TOKEN="$old_token"
HF_TOKEN="keep-huggingface-alone"
EOF
      chmod 755 "$path"
    done
    export GH_TOKEN="$new_token"
    "$bin" git auth </dev/null
    assert_token_fallback "$new_token"
    for path in "$HOME/.bashrc.d/login.sh" "$HOME/.zshrc.d/login.sh"; do
      ! grep -Fq "$old_token" "$path"
      ! grep -q '^GH_TOKEN=' "$path"
      ! grep -q '^GITHUB_USERNAME=' "$path"
      grep -Fq 'KEEP_ME=yes' "$path"
      grep -Fq 'HF_TOKEN="keep-huggingface-alone"' "$path"
      test "$(grep -c '^# setupmjr-github-token:start$' "$path")" = "1"
    done
    ;;

  direct-rc-migration)
    install_fake_gh
    export FAKE_GH_AUTHENTICATED=0
    export FAKE_GH_TOKEN='unused'
    token='ghp_setupmjr_actions_direct_rc_token'
    export GH_TOKEN="$token"
    for rc in "$HOME/.bashrc" "$HOME/.zshrc"; do
      cat > "$rc" <<'EOF'
# setupmjr-github-token:start
old-direct-wiring=yes
# setupmjr-github-token:end
EOF
    done
    "$bin" git auth </dev/null
    assert_token_fallback "$token"
    ! grep -Fq 'old-direct-wiring=yes' "$HOME/.bashrc"
    ! grep -Fq 'old-direct-wiring=yes' "$HOME/.zshrc"
    ;;

  fallback-to-gh)
    install_fake_gh
    fallback_token='ghp_setupmjr_actions_fallback_token'
    gh_token='ghp_setupmjr_actions_switched_gh_token'
    export FAKE_GH_AUTHENTICATED=0
    export FAKE_GH_TOKEN="$gh_token"
    export GH_TOKEN="$fallback_token"
    "$bin" git auth </dev/null
    assert_token_fallback "$fallback_token"

    unset GH_TOKEN GITHUB_TOKEN || true
    export FAKE_GH_AUTHENTICATED=1
    : > "$FAKE_GH_LOG"
    "$bin" git auth </dev/null
    grep -Fq 'auth setup-git --hostname github.com' "$FAKE_GH_LOG"
    for path in "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.bashrc.d/login.sh" "$HOME/.zshrc.d/login.sh"; do
      if [ -f "$path" ]; then
        ! grep -q '^# setupmjr-github-token:start$' "$path"
      fi
    done
    test "$(cat "$HOME/.config/setupmjr/auth/github.token")" = "$fallback_token"

    creds="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill)"
    grep -Fq 'username=oauth2' <<<"$creds"
    grep -Fq "password=$gh_token" <<<"$creds"
    ;;

  *)
    echo "unknown scenario: $scenario" >&2
    exit 2
    ;;
esac
