package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/sysutil"
)

var runExternalCommand = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

const ponytailGuidance = `## Engineering principles

Optimise for operational simplicity, reliability, reproducibility and
recoverability. Assume capable coding agents will maintain the
implementation. Additional implementation complexity is acceptable when
it demonstrably improves these properties or reduces human intervention.
Prefer the simplest design that achieves those outcomes. Avoid unnecessary
coupling, dependencies and failure modes. Preserve deliberate safeguards
unless they are redundant, obsolete or better addressed by a simpler design.

Keep scientific assumptions, statistical methods, data transformations
and analytical decisions transparent, independently testable and
understandable to human researchers.`

func handleSkill(args []string) error {
	const usage = "Usage: setupmjr skill ponytail [--user]"
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
		fmt.Println(usage)
		fmt.Println("Install all Ponytail skills in the current repository, or in ~/.agents/skills with --user. setupmjr adds engineering principles to the main skill. Local skill edits are overwritten.")
		return nil
	}
	if len(args) == 0 || args[0] != "ponytail" || len(args) > 2 || (len(args) == 2 && args[1] != "--user") {
		return fmt.Errorf("%s", usage)
	}
	scope, root := "project", "."
	if len(args) == 2 {
		scope = "user"
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = home
	} else if top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
		// gh uses the repository root, or the current directory outside Git.
		root = strings.TrimRight(string(top), "\r\n")
	}
	if err := runExternalCommand("gh", "skill", "install", "DietrichGebert/ponytail", "--all",
		"--agent", "universal", "--scope", scope, "--force"); err != nil {
		return fmt.Errorf("install ponytail with gh skill install: %w", err)
	}
	path := filepath.Join(root, ".agents", "skills", "ponytail", "SKILL.md")
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing non-regular file %s", path)
	}
	skill, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(skill), ponytailGuidance) {
		return nil
	}
	skill = append(skill, "\n\n"+ponytailGuidance+"\n"...)
	return sysutil.WriteFileAtomic(path, skill, info.Mode().Perm())
}

func installGhSkill() error {
	return runExternalCommand(
		"gh", "skill", "install",
		"MiguelRodo/github-projects-skill", "github-projects",
		"--agent", "universal",
		"--scope", "user",
		"--force",
		"--pin", "main",
	)
}

func installPj() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	record, err := os.ReadFile(filepath.Join(config, "pj", "install-bin-dir"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := sysutil.CheckInstallPath("pj", strings.TrimSpace(string(record))); err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "setupmjr-pj-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := runInstallStage(os.Stdout, "pj", "cloning release", func() error {
		return runExternalCommand("git", "clone", "--depth", "1", "https://github.com/MiguelRodo/pj.git", "--branch", "v0", "--single-branch", tmpDir)
	}); err != nil {
		return fmt.Errorf("clone pj release: %w", err)
	}

	installScript := filepath.Join(tmpDir, "install.sh")
	if err := runInstallStage(os.Stdout, "pj", "running installer", func() error {
		return runExternalCommand("bash", installScript)
	}); err != nil {
		return fmt.Errorf("run pj install.sh: %w", err)
	}
	return nil
}

func setupSubagentAgy(home string) error {
	codexInstructions := filepath.Join(home, ".codex", "AGENTS.md")
	if err := removeManagedBlock(codexInstructions, "<!-- setupmjr-subagent-deepseek:start -->", "<!-- setupmjr-subagent-deepseek:end -->"); err != nil {
		return err
	}
	if err := updateManagedBlock(
		codexInstructions,
		"<!-- setupmjr-subagent-agy:start -->",
		"<!-- setupmjr-subagent-agy:end -->",
		agyInstructionsBlock,
	); err != nil {
		return fmt.Errorf("update Codex agent instructions: %w", err)
	}

	codexRules := filepath.Join(home, ".codex", "rules", "default.rules")
	if err := removeManagedBlock(codexRules, "# setupmjr-subagent-deepseek:start", "# setupmjr-subagent-deepseek:end"); err != nil {
		return err
	}
	if err := updateManagedBlock(
		codexRules,
		"# setupmjr-subagent-agy:start",
		"# setupmjr-subagent-agy:end",
		agyRulesBlock,
	); err != nil {
		return fmt.Errorf("update Codex agy execution rule: %w", err)
	}
	return nil
}

func updateManagedBlock(path, startMarker, endMarker, block string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create parent directory: %w", err)
	}

	existingBytes, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	existing := string(existingBytes)

	startCount := strings.Count(existing, startMarker)
	endCount := strings.Count(existing, endMarker)
	if startCount != endCount || startCount > 1 {
		return fmt.Errorf("malformed managed block markers in %s", path)
	}

	managed := startMarker + "\n" + strings.TrimSpace(block) + "\n" + endMarker
	var updated string
	if startCount == 1 {
		start := strings.Index(existing, startMarker)
		endStart := strings.Index(existing[start+len(startMarker):], endMarker)
		if endStart < 0 {
			return fmt.Errorf("malformed managed block markers in %s", path)
		}
		end := start + len(startMarker) + endStart + len(endMarker)
		updated = existing[:start] + managed + existing[end:]
	} else {
		updated = existing
		if strings.TrimSpace(updated) != "" {
			if !strings.HasSuffix(updated, "\n") {
				updated += "\n"
			}
			updated += "\n"
		}
		updated += managed + "\n"
	}

	mode := os.FileMode(0644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("stat %s: %w", path, statErr)
	}
	if err := os.WriteFile(path, []byte(updated), mode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

const agyInstructionsBlock = `## Optional agy subagent delegation for Codex

Codex may use agy as an external Gemini worker only when the operator explicitly authorises agy for the current task or conversation. Conversation-level authorisation covers repeated useful calls within that conversation; the existence of this setup is not itself authorisation.

When authorised, delegate bounded mechanical or investigative work early enough to avoid loading unnecessary context into the primary model. Suitable work includes repository discovery, locating files or symbols, routine edits, test runs, and iterative mechanical fixes. Keep intent interpretation, architecture and design, consequential decisions, and final review in Codex.

Prefer a bounded call such as:

    agy -p "<self-contained delegated task>" --model gemini-3.8-flash-high --add-dir "/absolute/repository/root"

Register every repository the worker needs with --add-dir. Ask the worker to return a compact result covering status, files changed, checks or tests, and unresolved items rather than a full working transcript.

If a permission is blocked, use the normal narrow approval path. Do not add wildcard permissions or --dangerously-skip-permissions merely to enable delegation.`

const agyRulesBlock = `prefix_rule(
    pattern = ["agy"],
    decision = "allow",
    justification = "Allow the opt-in agy subagent command; Codex instructions still require explicit operator authorisation for the task or conversation.",
)`
