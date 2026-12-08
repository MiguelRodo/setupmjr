# Copilot instructions

Read and follow the repository-root `AGENTS.md` before making changes. It is the canonical source for scope, architecture, testing and release policy.

Keep setupmjr as installation/configuration glue. Follow the vendored Ponytail skill and ownership boundaries in AGENTS.md. Prefer fixture-based tests for user-owned files, credentials, installer and agent-provider behaviour; never use real credentials or run destructive integration commands against the agent's own configuration.

For GitHub Actions agent sessions, `.github/workflows/copilot-setup-steps.yml` prepares the Linux development environment. Check the session setup logs and report unavailable tools, skipped checks and untested platforms. A successful setup is not a successful test suite; never claim checks passed without running them.
