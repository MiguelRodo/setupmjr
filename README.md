# setupmjr - Cross-platform Setup Utility

[![Test Installation Methods](https://github.com/MiguelRodo/setupmjr/actions/workflows/test-installation.yml/badge.svg)](https://github.com/MiguelRodo/setupmjr/actions/workflows/test-installation.yml)
[![Test Suite](https://github.com/MiguelRodo/setupmjr/actions/workflows/test-suite.yml/badge.svg)](https://github.com/MiguelRodo/setupmjr/actions/workflows/test-suite.yml)
[![ShellCheck](https://github.com/MiguelRodo/setupmjr/actions/workflows/shellcheck.yml/badge.svg)](https://github.com/MiguelRodo/setupmjr/actions/workflows/shellcheck.yml)

`setupmjr` is a cross-platform Go CLI for configuring shell, R, Git, repository, HPC and coding-agent environments. It also provides installation glue for the external tools it integrates with.

## Installation

Use the native package path where available:

```bash
# Debian / Ubuntu, after adding apt-miguelrodo
sudo apt-get update
sudo apt-get install -y setupmjr

# macOS
brew tap MiguelRodo/tap
brew trust MiguelRodo/tap
brew install MiguelRodo/tap/setupmjr
```

```powershell
# Windows
scoop bucket add MiguelRodo https://github.com/MiguelRodo/scoop-bucket
scoop install setupmjr
```

For a user-local Linux or macOS install without sudo:

```bash
git clone https://github.com/MiguelRodo/setupmjr.git
cd setupmjr
bash install-local.sh
```

The user-local installer prefers existing conventional user binary directories on PATH (`~/.local/bin`, `~/bin`, `~/.bin`), falls back to `~/.local/bin`, and requires SHA-256 verification before replacing the binary. See [Installation](install.qmd) for prerequisites, explicit installation directories, migration from older locations, Windows installer usage, source builds and release assets.

## Quick start

```bash
setupmjr --help
setupmjr hpc
setupmjr git
setupmjr repo devcontainer
setupmjr agent --list
setupmjr agent doctor
```

Install external tools through the top-level `install` command:

```bash
setupmjr install --repos --pj --gh-skill
setupmjr install --apptainer-utils --slurm-utils  # optional on Linux
setupmjr install agents
setupmjr install claude
setupmjr install codex
setupmjr install copilot
```

`setupmjr install agents` installs all three coding-agent CLIs through their native vendor installers, skipping those already on `PATH`. It reports each result, continues after failures and returns an error if any installation fails. Authentication, API credentials and configured model providers are unchanged.

`repos`, `pj`, `MiguelRodo/actions` and `github-projects-skill` keep ownership of their own behaviour. `setupmjr` owns the setup and integration glue around them.

## Command groups

- `setupmjr hpc` configures Linux HPC environments and exposes focused `scratch`, `apptainer`, `slurm`, `git` and `r` setup steps.
- `setupmjr shell` configures Bash or Zsh startup files; `setupmjr bash` is shorthand for Bash.
- `setupmjr r` configures `radian`, `lintr` and the optional project-local `switch_r` helper.
- `setupmjr git` configures Git identity and GitHub authentication. In a Codespace, rerun `setupmjr git auth` after upgrading to apply the host-specific helper order. See [Git configuration](git.qmd#scope-and-replacement).
- `setupmjr repo` scaffolds repository files, devcontainers and released workflow examples.
- `setupmjr install` installs or refreshes setupmjr-managed external tools and can invoke the official Claude Code, Codex and Copilot CLI installers.
- `setupmjr agent` configures coding-agent credentials, providers and opt-in subagents. `setupmjr agent update <claude|codex|copilot>` updates one installed CLI; `setupmjr agent update --all` attempts every supported CLI on PATH. See [supported update paths](agent.qmd#update-installed-clis).

Choose the provider for plain `copilot` with `setupmjr agent -p github`, `-p deepseek` or `-p openai`. To use OpenAI API credits directly through Copilot CLI, follow the [OpenAI API key and billing-route quick start](agent.qmd#copilot-openai-quickstart). In an existing Bash/Zsh terminal, load the integration once with `source ~/.config/setupmjr/agent/copilot.sh`; future switches apply on the next `copilot` invocation. After upgrading, reselect a provider and source the function once more. Existing user functions and aliases are preserved. Use `setupmjr auth --openai` or `setupmjr auth --openai --suffix PRO` to store a protected shared credential; select it with `setupmjr agent -p openai` or `setupmjr agent -p openai --suffix PRO`. Inspect the configured route with `setupmjr agent copilot-status`. See [Copilot provider setup](agent.qmd#copilot-provider).

`setupmjr --help` is the authoritative top-level syntax. `setupmjr agent --help` gives the detailed agent options.

## Utility ownership and migration

[apptainer-utils](https://github.com/MiguelRodo/apptainer-utils) and
[slurm-utils](https://github.com/MiguelRodo/slurm-utils) ship separately.
[Upgrade on the HPC](hpc.qmd#install-or-update-the-helpers) to keep existing
job scripts working. The commands and fake native tests now live upstream.
[agent-utils](https://github.com/MiguelRodo/agent-utils) provides Copilot
selection, shell integration and diagnostics through a tagged Go module.
Keep using `setupmjr agent` to provision the shell and `pj` to launch
configured agents. The standalone `agent-utils` binary is optional.

Credential provisioning stays here. `projr` already reads `GITHUB_PAT` or
Git credentials. `projcli` reads environment variables including named
GitHub and Zenodo tokens. These consumers can keep their existing account
selection without another credential store. Revisit a shared library if
they need to provision protected files themselves. The small interactive
README template remains part of `setupmjr repo`. It fits repository setup
and has no equivalent command in `repos`.

## Guides

- [Installation](install.qmd)
- [HPC](hpc.qmd)
- [Shell](shell.qmd)
- [R setup](r.qmd)
- [Git](git.qmd)
- [Repository setup](repo.qmd)
- [Agent configuration](agent.qmd)

## Releases

Pushing a `vX.Y.Z` tag runs [Go Version and Release](.github/workflows/go-version-release.yml)
for that tag, so merges to `main` never publish on their own:

```bash
git tag v0.8.0 origin/main && git push origin v0.8.0
```

The pinned `MiguelRodo/actions/go-version-release` action owns tag validation, GoReleaser,
package artefacts, signing, APT publication and floating tags.

After publishing, the workflow uses APT against only the published repository to check
signatures, index hashes and the exact `setupmjr` version for `amd64` and `arm64`, retrying
for up to about five minutes while GitHub Pages updates. A green run means
`sudo apt update && sudo apt upgrade` will see the new version. Missing `GPG_PRIVATE_KEY` or
`APT_REPO_TOKEN` fails the run rather than publishing unsigned metadata.

For recovery, re-run the failed job, or dispatch the workflow manually with an exact
`version` (to retry an existing tag at the same commit) or a `bump_type`, never both.
