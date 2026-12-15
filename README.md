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

For a clean installation on Linux (including HPC) or macOS, check `type -a setupmjr` for an existing copy. Then run these commands in an empty directory as your own user.

```bash
curl -fsSL https://raw.githubusercontent.com/MiguelRodo/setupmjr/main/install-local.sh -o install-local.sh
# Review the script first. Set SETUPMJR_VERSION=0.19.0 for that exact release.
SETUPMJR_VERSION=latest bash install-local.sh
```

On Windows, check `Get-Command setupmjr -All` first, then use PowerShell in an empty directory.

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/MiguelRodo/setupmjr/main/install.ps1 -OutFile install.ps1
# Review the script before running it.
$env:SETUPMJR_VERSION = "latest"
.\install.ps1
Remove-Item Env:SETUPMJR_VERSION
```

Both installers support amd64 and arm64. Replace `latest` with a stable version such as `0.19.0` for that exact release. They verify the selected binary’s SHA-256 and refuse to shadow another copy on PATH. See [Installation](install.qmd) for prerequisites and custom locations.

## Updates

[Version 0.19.0](https://github.com/MiguelRodo/setupmjr/releases/tag/v0.19.0) includes `self-update`. If you use a standalone copy of 0.18.0 or earlier, back it up and run the installer above with the same installation directory. Check `setupmjr --version` before using these commands.

| Goal | Command |
| --- | --- |
| Check the latest stable version without writing files | `setupmjr self-update --check` |
| Upgrade a standalone copy | `setupmjr self-update` |
| Select a specific stable release, including an older one | `setupmjr self-update --version X.Y.Z` |
| Restore the previous binary offline | `setupmjr self-update --rollback` |
| Ask installed repos, pj, projects and setupmjr to update | `setupmjr update --all` |

Bulk updates skip missing tools, report individual outcomes and return an error if any installed tool fails. Each tool must advertise `self-update`. Use `setupmjr agent update --all` separately for coding agents.

For managed copies use `sudo apt-get install --only-upgrade setupmjr` after refreshing APT indexes, `brew upgrade setupmjr` or `scoop update setupmjr`. Rebuild root-owned containers from reviewed pins. See [updates and rollback](install.qmd#updates-and-rollback) for verification, migration and recovery.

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
setupmjr install --repos
setupmjr install projects
setupmjr install --renv3  # requires Rscript and a build listing --renv3 in install --help
setupmjr install --apptainermjr --slurmmjr  # optional on Linux
setupmjr install agents
setupmjr install claude
setupmjr install codex
setupmjr install copilot
```

Run `setupmjr skill ponytail` to install the latest [Ponytail agent skill](install.qmd#ponytail) in the current repository. setupmjr adds its engineering principles for reliable operations and transparent scientific analysis. Add `--user` for a user-wide install. Rerunning the command overwrites local skill edits.

[GitHub Projects setup](projects.qmd) installs the `projects` CLI, the user-level `github-projects` skill and the `pj` launcher. Use `setupmjr install --projects-cli` for the executable alone. Run `projects contract validate` in an existing configured checkout.

For the private MiguelRodo issue store, see [optional hourly queue setup](projects.qmd#optional-hourly-queue). Check access with `setupmjr projects auth` and preview discovery with `setupmjr projects schedule --check`.

`setupmjr install agents` installs all four coding-agent CLIs through their native vendor installers, skipping those already on `PATH`. It reports each result, continues after failures and returns an error if any installation fails. Authentication, API credentials and configured model providers are unchanged.

`repos`, `pj`, `MiguelRodo/actions` and `github-projects-skill` keep ownership of their own behaviour. `setupmjr` owns the setup and integration glue around them.

## Command groups

- `setupmjr hpc` configures Linux HPC environments and exposes focused `scratch`, `apptainer`, `slurm`, `git` and `r` setup steps.
- `setupmjr shell` configures Bash or Zsh startup files; `setupmjr bash` is shorthand for Bash.
- `setupmjr r` configures `arf` and `lintr` by default. Use `--not-lintr` to skip lint settings. The project-local `switch_r` helper is optional.
- `setupmjr auth` configures [shared credentials](auth.qmd) for GitHub, Hugging Face, Zenodo, OpenAI and S3.
- `setupmjr git` configures Git identity and GitHub authentication. In a Codespace, rerun `setupmjr git auth` after upgrading to apply the host-specific helper order. See [Git configuration](git.qmd#scope-and-replacement).
- `setupmjr repo` scaffolds repository files, devcontainers and released workflow examples.
- `setupmjr install` installs or refreshes setupmjr-managed external tools and can invoke the official Claude Code, Codex and Copilot CLI installers.
- `setupmjr agent` configures coding-agent credentials, providers and opt-in subagents. `setupmjr agent update <claude|codex|copilot>` updates one installed CLI; `setupmjr agent update --all` attempts every supported CLI on PATH. See [supported update paths](agent.qmd#update-installed-clis).

Choose the provider for plain `copilot` with `setupmjr agent -p github`, `-p deepseek` or `-p openai`. To use OpenAI API credits directly through Copilot CLI, follow the [OpenAI API key and billing-route quick start](agent.qmd#copilot-openai-quickstart). In an existing Bash/Zsh terminal, load the integration once with `source ~/.config/setupmjr/agent/copilot.sh`; future switches apply on the next `copilot` invocation. After upgrading, reselect a provider and source the function once more. Existing user functions and aliases are preserved. Use `setupmjr auth --openai` or `setupmjr auth --openai --suffix PRO` to store a protected shared credential; select it with `setupmjr agent -p openai` or `setupmjr agent -p openai --suffix PRO`. Inspect the configured route with `setupmjr agent copilot-status`. See [Copilot provider setup](agent.qmd#copilot-provider).

`setupmjr --help` is the authoritative top-level syntax. `setupmjr agent --help` gives the detailed agent options.

## Utility ownership and migration

[apptainermjr](https://github.com/MiguelRodo/apptainermjr) and
[slurmmjr](https://github.com/MiguelRodo/slurmmjr) ship separately.
[Upgrade on the HPC](hpc.qmd#install-or-update-the-helpers) to keep existing
job scripts working. The commands and fake native tests now live upstream.
[agentmjr](https://github.com/MiguelRodo/agentmjr) provides Copilot
selection, shell integration and diagnostics through a tagged Go module.
Keep using `setupmjr agent` to provision the shell and `pj` to launch
configured agents. The standalone `agentmjr` binary is optional.

[authmjr](https://github.com/MiguelRodo/authmjr) supplies the credential
commands through a tagged Go module. Use `setupmjr auth` as before to
include shell startup wiring. The standalone `authmjr` command accepts
the same flags. Both use the same protected files, named credentials and
AWS profiles. No migration or additional sign-in is needed.

The interactive README template stays in `setupmjr repo`. It fits repository
setup and has no equivalent command in `repos`.

## Guides

- [Installation](install.qmd)
- [HPC](hpc.qmd)
- [Shell](shell.qmd)
- [R setup](r.qmd)
- [Git](git.qmd)
- [Authentication](auth.qmd)
- [Repository setup](repo.qmd)
- [Agent configuration](agent.qmd)

## Releases

Pushing a `vX.Y.Z` tag runs [Go Version and Release](.github/workflows/go-version-release.yml)
for that tag. To release from a tested `main` without creating a tag by hand, run

```bash
gh workflow run go-version-release.yml --ref main -f bump_type=minor
```

The pinned `MiguelRodo/actions/go-version-release` action owns tag validation, GoReleaser,
package artefacts, signing, APT publication and floating tags.

After publishing, the workflow uses APT against only the published repository to check
signatures, index hashes and the exact `setupmjr` version for `amd64` and `arm64`, retrying
for up to about five minutes while GitHub Pages updates. A green run means
`sudo apt update && sudo apt upgrade` will see the new version. Missing `GPG_PRIVATE_KEY` or
`APT_REPO_TOKEN` fails the run rather than publishing unsigned metadata.

If publication failed before the release became public, retry at the same
commit with the exact version. Once the immutable release exists, verify its
checksums and repair only the failed APT, Homebrew or Scoop publication
using those exact assets. Confirm the floating tags and signed indexes.
