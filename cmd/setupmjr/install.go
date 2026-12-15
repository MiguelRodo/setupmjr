package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/hpc"
	"github.com/MiguelRodo/setupmjr/internal/r"
	"github.com/MiguelRodo/setupmjr/internal/repo"
)

var installRepos = repo.SetupRepoInstallRepos
var installProjects = repo.InstallProjects

func handleInstall(args []string) error {
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		printInstallUsage()
		return nil
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if len(args) != 1 {
			return fmt.Errorf("install %s does not accept additional arguments", args[0])
		}
		switch args[0] {
		case "projects":
			return installProjectTools()
		case "agents":
			return installCodingAgents()
		case "agy", "claude", "codex", "copilot":
			if err := installCodingAgent(args[0]); err != nil {
				return err
			}
			fmt.Printf("%s installer completed. Restart your shell if needed; sign-in is separate.\n", args[0])
			return nil
		default:
			return fmt.Errorf("unknown install subcommand %q (choose projects, agents, agy, claude, codex or copilot)", args[0])
		}
	}
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	renv3 := fs.Bool("renv3", false, "Install renv3 and renvvv from the latest stable renvvv release using Rscript")
	apptainer := fs.Bool("apptainermjr", false, "Install or update Apptainer helpers on Linux")
	slurm := fs.Bool("slurmmjr", false, "Install or update Slurm helpers on Linux")
	reposFlag := fs.Bool("repos", false, "Install or update the repos CLI")
	projects := fs.Bool("projects-cli", false, "Install the projects CLI only")
	pj := fs.Bool("pj", false, "Install or update the pj launcher from MiguelRodo/pj")
	// Accept flags from the first release installer without adding generic names to PATH.
	fs.BoolVar(apptainer, "apptainer-utils", false, "Alias for --apptainermjr")
	fs.BoolVar(slurm, "slurm-utils", false, "Alias for --slurmmjr")
	ghSkill := fs.Bool("gh-skill", false, "Install the github-projects skill for universal agents at user scope")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("install does not accept positional arguments")
	}
	if !*reposFlag && !*projects && !*pj && !*ghSkill && !*renv3 && !*apptainer && !*slurm {
		return fmt.Errorf("install requires projects, agents, agy, claude, codex, copilot, --repos, --projects-cli, --pj, --gh-skill, --renv3, --apptainermjr or --slurmmjr")
	}

	if *reposFlag {
		fmt.Println("repos: installing latest release from MiguelRodo/repos...")
		if err := installRepos(); err != nil {
			return fmt.Errorf("install repos: %w", err)
		}
	}
	if *projects {
		if err := installProjects(); err != nil {
			return fmt.Errorf("install projects CLI: %w", err)
		}
	}
	if *ghSkill {
		if err := runInstallStage(os.Stdout, "github-projects skill", "installing with gh skill", installGhSkill); err != nil {
			return fmt.Errorf("install github-projects skill: %w (requires GitHub CLI 2.96+ with gh skill install)", err)
		}
		fmt.Println("Installed github-projects at universal user scope.")
	}
	if *pj {
		fmt.Println("pj: cloning MiguelRodo/pj and running its installer...")
		if err := installPj(); err != nil {
			return fmt.Errorf("install pj launcher: %w", err)
		}
		fmt.Println("Installed or updated pj launcher from canonical source MiguelRodo/pj.")
	}
	if *renv3 {
		if err := r.InstallRenv3(); err != nil {
			return fmt.Errorf("install renv3: %w", err)
		}
	}
	if *apptainer {
		if err := hpc.SetupHPCApptainer(); err != nil {
			return err
		}
	}
	if *slurm {
		return hpc.SetupHPCSlurm()
	}
	return nil
}

// Keep the bundle opt-in. Check support before installing anything and keep
// an existing user skill, which may contain local changes.
func installProjectTools() error {
	for _, name := range []string{"bash", "git"} {
		if _, err := exec.LookPath(name); err != nil {
			return fmt.Errorf("install projects requires %s: %w", name, err)
		}
	}
	if err := exec.Command("gh", "skill", "install", "--help").Run(); err != nil {
		return fmt.Errorf("install projects requires GitHub CLI 2.96+ with gh skill install. Upgrade gh at https://cli.github.com/ or use setupmjr install --projects-cli for the CLI alone: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	skill := filepath.Join(home, ".agents", "skills", "github-projects")
	flags := []string{"--projects-cli", "--pj"}
	if _, err := os.Lstat(skill); os.IsNotExist(err) {
		flags = append(flags, "--gh-skill")
	} else if err != nil {
		return err
	} else if info, err := os.Stat(filepath.Join(skill, "SKILL.md")); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("missing SKILL.md in %s; review the existing directory before reinstalling", skill)
	} else {
		fmt.Printf("Keeping existing user skill in %s. Use setupmjr install --gh-skill to replace it.\n", skill)
	}
	if err := handleInstall(flags); err != nil {
		return err
	}
	fmt.Println("Check projects --version, pj --show-default and gh skill list --scope user. Run pj --init only when ready to configure a repository.")
	return nil
}

func printInstallUsage() {
	fmt.Println(`Usage:
  setupmjr install projects
  setupmjr install <agents|agy|claude|codex|copilot>
  setupmjr install [--repos] [--projects-cli] [--gh-skill] [--pj] [--renv3] [--apptainermjr] [--slurmmjr]

The projects subcommand installs the projects CLI, the github-projects skill
at user scope if absent, and the pj launcher. It requires Git, Bash and gh 2.96+.
Use --projects-cli for the CLI alone, --pj for the launcher, or --gh-skill to
install or replace the user skill. Repository setup is separate (pj --init).

--renv3 uses Rscript to install renv3 and renvvv from the latest stable
renvvv release without configuring R.

The Linux HPC flags install verified releases in ~/.local/bin. Native tools are separate.

The coding-agent subcommands run vendor-supported CLI installers.
The agents subcommand installs all four, skipping CLIs already on PATH.
It reports each result and continues after errors, returning failure if any fail.
They do not sign you in or change your existing agent provider configuration.
Install flags may be combined. Agent subcommands are separate.`)
}
