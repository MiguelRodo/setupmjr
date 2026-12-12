package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/hpc"
	"github.com/MiguelRodo/setupmjr/internal/repo"
)

var installRepos = repo.SetupRepoInstallRepos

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
		case "agents":
			return installCodingAgents()
		case "agy", "claude", "codex", "copilot":
			if err := installCodingAgent(args[0]); err != nil {
				return err
			}
			fmt.Printf("%s installer completed. Restart your shell if needed; sign-in is separate.\n", args[0])
			return nil
		default:
			return fmt.Errorf("unknown install subcommand %q (choose agents, agy, claude, codex or copilot)", args[0])
		}
	}
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	apptainer := fs.Bool("apptainermjr", false, "Install or update Apptainer helpers on Linux")
	slurm := fs.Bool("slurmmjr", false, "Install or update Slurm helpers on Linux")
	reposFlag := fs.Bool("repos", false, "Install or update the repos CLI")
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
	if !*reposFlag && !*pj && !*ghSkill && !*apptainer && !*slurm {
		return fmt.Errorf("install requires agents, agy, claude, codex, copilot, --repos, --pj, --gh-skill, --apptainermjr or --slurmmjr")
	}

	if *reposFlag {
		fmt.Println("repos: installing latest release from MiguelRodo/repos...")
		if err := installRepos(); err != nil {
			return fmt.Errorf("install repos: %w", err)
		}
	}
	if *ghSkill {
		if err := runInstallStage(os.Stdout, "github-projects skill", "installing with gh skill", installGhSkill); err != nil {
			return fmt.Errorf("install github-projects skill: %w", err)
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

func printInstallUsage() {
	fmt.Println(`Usage:
  setupmjr install <agents|agy|claude|codex|copilot>
  setupmjr install [--repos] [--gh-skill] [--pj] [--apptainermjr] [--slurmmjr]

The Linux HPC flags install verified releases in ~/.local/bin. Native tools are separate.

The coding-agent subcommands run vendor-supported CLI installers.
The agents subcommand installs all four, skipping CLIs already on PATH.
It reports each result and continues after errors, returning failure if any fail.
They do not sign you in or change your existing agent provider configuration.
Install flags may be combined. Agent subcommands are separate.`)
}
