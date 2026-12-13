# Agent contract

This repository is setup and integration glue. Keep it small.

<!-- github-projects:start -->
## GitHub issues and Projects

For GitHub issue or Project administration, use
`.agents/skills/github-projects/SKILL.md` and read
`.projects/project.md` before acting.
<!-- github-projects:end -->

## Default working style

- Apply the vendored Ponytail skill at `.agents/skills/ponytail/SKILL.md` in **full** mode for coding work. Use **ultra** only when explicitly requested.
- Understand the real execution path before editing it, then make the smallest correct change.
- Prefer deletion, reuse, the Go standard library, native platform behaviour, and existing repository patterns over new abstractions or dependencies.
- Do not add frameworks, generic configuration systems, one-implementation interfaces, factories, or speculative extension points unless the task demonstrably requires them.
- Security, validation, error handling that prevents data loss, and explicitly requested behaviour are not places to cut corners.

## Ownership boundaries

`setupmjr` owns installation, configuration, environment setup, and the glue needed to connect external tools. It should not become a second implementation of tools owned elsewhere.

- `MiguelRodo/apptainermjr` and `MiguelRodo/slurmmjr` own the HPC helper commands, compatibility names and release assets. Keep scratch setup and verified installation here.
- `MiguelRodo/agentmjr` owns Copilot routing, runtime shell function, status and diagnostics. Consume its tagged Go module. Keep shell startup wiring, vendor installation, Codex provisioning, opt-in subagents and agent-specific DeepSeek setup here.
- `MiguelRodo/authmjr` owns shared credential provisioning and GitHub authentication. Consume its tagged Go module in `setupmjr auth` and Git setup. Keep startup file wiring here and preserve the existing credential paths and suffix semantics.
- `MiguelRodo/pj` owns `pj` behaviour and its installer/release contract.
- `MiguelRodo/repos` owns `repos` behaviour and its installer/release contract.
- `MiguelRodo/actions` owns reusable GitHub Actions and canonical workflow examples.
- `MiguelRodo/github-projects-skill` owns shared GitHub Projects semantics.

Before adding or copying behaviour from one of those projects, inspect the canonical owner and prefer delegation or consumption of its supported interface. Preserve existing release/channel semantics unless the task explicitly changes them.

## Agent provider integrations

- Extend the existing provider-switch workflow, following the DeepSeek pattern: `setupmjr` selects the provider and ordinary `copilot` remains the normal launch command.
- Do not require provider-specific launch commands or introduce a redundant provider framework.
- Consume API keys from the launching environment rather than embedding credentials in managed configuration. Preserve existing protected credential sources where already supported.
- Use documented provider and protocol configuration; let the CLI validate its own options rather than parsing help on every launch. A model name alone does not establish the billing route; verify actual requests before claiming the integration works.

## User environment changes

- Treat `$HOME`, shell startup files, Git configuration, credentials, HPC configuration, and generated project files as user-owned state.
- Managed edits must be idempotent and preserve unrelated user content.
- Store secrets once. Never copy literal credentials into shell startup files, Git config, repository files, Dockerfiles, or devcontainer configuration when a protected source plus standard consumer mechanism will work.
- Prefer existing `rc.d` conventions for shell snippets rather than adding unrelated setup directly to `.bashrc` or `.zshrc`.
- Keep platform-specific behaviour explicit. Do not pretend Linux/HPC, macOS, and Windows have identical capabilities.

## Testing

- Non-trivial behaviour needs the smallest focused regression test that would fail if the change broke.
- Prefer extending the existing Go or GitHub Actions test paths over introducing a new test framework.
- For security-sensitive, installer, shell, or cross-platform changes, test the relevant boundary rather than only a helper function.
- Do not add coverage for its own sake.

## Change discipline

- Fix root causes in the shared path instead of patching individual callers.
- Keep diffs narrow and avoid unrelated cleanup.
- Update documentation when user-visible commands, defaults, storage locations, or ownership boundaries change.
- Do not silently broaden `setupmjr`'s responsibilities to solve a neighbouring repository's problem.

## Development environment and validation

The root Go module is authoritative for the minimum Go version; CI tests with stable Go on Linux, Windows and macOS. Copilot Actions setup is in `.github/workflows/copilot-setup-steps.yml`. Run from the repository root:

```bash
go test ./...
go vet ./...
go build -o /tmp/setupmjr-agent ./cmd/setupmjr
shellcheck --severity=warning install-local.sh
```

Use gofmt on changed Go files. For release, authentication and terminal changes, consult `.github/workflows/test-suite.yml`, `test-installation.yml` and `test-git-auth.yml` for fixture-based checks (including `.github/scripts/test-release-workflow.sh`, `test-readme-pty.py` and `test-git-auth.sh`). Use temporary HOME/XDG paths and fake release assets; do not install over the agent's real tools, edit its real credentials or use actual secrets in tests. GoReleaser snapshot builds are for testing, not publishing. For Quarto changes run `quarto render` if available. Linux setup is not evidence of native Windows/macOS or HPC validation. Report the commands actually run and any skips or blocked checks.

## Releases

Use `.github/workflows/go-version-release.yml` and the canonical reusable action for release channels (including signed APT publication). Do not change a release version, create a tag, publish a package or bypass the release-publication checks unless explicitly requested. Documentation and agent setup changes alone do not warrant a product release.

## Native R and HPC storage

- Keep `setupmjr hpc scratch` responsible for shell integration. Scope native R paths to `setupmjr_native_r` and its children. Preserve explicitly empty variables and ordered cache lists. Leave container paths to the image and apptainermjr.
- Existing managed snippets may support pinned images. Keep migration explicit, check both shells before writing, and preserve user edits, links and unrelated state. Cover these cases with temporary homes and scratch paths in `go test ./internal/hpc`.
- Update `hpc.qmd` when the helper or migration changes. Check which release includes the behavior before recommending an upgrade.

## Engineering principles

Optimise for operational simplicity, reliability, reproducibility and
recoverability. Assume capable coding agents will maintain the
implementation. Additional implementation complexity is acceptable when
it demonstrably improves these properties or reduces human intervention.
Prefer the simplest design that achieves those outcomes. Avoid unnecessary
coupling, dependencies and failure modes. Preserve deliberate safeguards
unless they are redundant, obsolete or better addressed by a simpler design.

Keep scientific assumptions, statistical methods, data transformations
and analytical decisions transparent, independently testable and
understandable to human researchers.
