package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/MiguelRodo/actions/selfupdate"
	"github.com/MiguelRodo/authmjr"
	"github.com/MiguelRodo/setupmjr/internal/gitcmd"
	"github.com/MiguelRodo/setupmjr/internal/hpc"
	"github.com/MiguelRodo/setupmjr/internal/r"
	"github.com/MiguelRodo/setupmjr/internal/repo"
	"github.com/MiguelRodo/setupmjr/internal/shell"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "hpc":
		if err := handleHPC(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "bash":
		if err := handleBash(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "shell":
		if len(os.Args) < 3 {
			fmt.Fprintf(os.Stderr, "Error: shell requires a shell name (e.g., bash, zsh)\n")
			os.Exit(1)
		}
		if err := handleShellCmd(os.Args[3:], os.Args[2]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "r":
		if err := handleR(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "git":
		if err := handleGit(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "auth":
		if err := handleAuth(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "repo":
		if err := handleRepo(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "projects":
		if err := handleProjects(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "self-update":
		if err := selfupdate.Run("setupmjr", "setupmjr", version, os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "update":
		if err := runUpdate(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "install":
		if err := handleInstall(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "skill":
		if err := handleSkill(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "agent":
		if err := handleAgent(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "version", "--version", "-v":
		fmt.Printf("setupmjr version %s\n", version)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`setupmjr - Cross-platform setup utility

Usage:
  setupmjr <command> [options]

Commands:
  hpc
  hpc scratch [--migrate]
  hpc apptainer
  hpc slurm
  hpc git
  hpc r [--not-arf] [--not-lintr] [--switch-r] [--renv3]
  shell <bash|zsh> rc.d
  shell <bash|zsh> path
  shell <bash|zsh> login [--not-profile]
  bash rc.d
  bash path
  bash login [--not-profile]
  r [--not-arf] [--not-lintr] [--switch-r] [--renv3]
  git
  git profile
  git auth [text|cache|mngr] [--system|--local] [--remove]
  auth [--env <desktop|wsl|hpc|devcontainer|codespace>] [--suffix <NAME>] [-g|--github] [-f|--hf] [-z|--zenodo] [--openai] [--s3 [--profile NAME]] [-ghz] [--non-interactive] [--system|--local]
  auth --token NAME [--token NAME ...] [--non-interactive]
  auth --s3 [--profile NAME] --access-key-env NAME --secret-key-env NAME [--session-token-env NAME]
  repo readme
  repo devcontainer [--repo <owner/repo>@<branch>] [--build]
  repo action <action-name>
  projects auth|schedule [--check]|status|unschedule
  install projects  (projects CLI, github-projects skill and pj)
  install <agents|agy|claude|codex|copilot>
  install [--repos] [--projects-cli] [--pj] [--gh-skill] [--renv3] [--apptainermjr] [--slurmmjr]
  skill ponytail [--user]  (install or replace the agent skill)
  agent [options]
  self-update [--check] [--version X.Y.Z] | self-update --rollback
  update --all
  version
  help

Run 'setupmjr agent --help' for agent options.`)
}

func handleHPC(args []string) error {
	if len(args) == 0 {
		if err := hpc.SetupHPC(); err != nil {
			return err
		}
		fmt.Println("Start a new shell to apply the changes.")
		return nil
	}

	subcmd := args[0]
	var err error
	switch subcmd {
	case "scratch":
		switch {
		case len(args) == 1:
			err = hpc.SetupHPCScratch()
		case len(args) == 2 && args[1] == "--migrate":
			err = hpc.MigrateHPCScratch()
		default:
			return fmt.Errorf("usage: setupmjr hpc scratch [--migrate]")
		}
	case "apptainer":
		err = hpc.SetupHPCApptainer()
	case "slurm":
		err = hpc.SetupHPCSlurm()
	case "git":
		if err = gitcmd.SetupGitProfile(); err == nil {
			err = gitcmd.SetupGitAuthText("--global")
		}
	case "r":
		err = handleR(args[1:])
	default:
		return fmt.Errorf("unknown hpc subcommand: %s", subcmd)
	}

	if err == nil {
		fmt.Println("Start a new shell to apply the changes.")
	}

	return err
}

func handleBash(args []string) error {
	return handleShellCmd(args, "bash")
}

func handleShellCmd(args []string, shellName string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s requires a subcommand: rc.d, path, or login", shellName)
	}

	subcmd := args[0]
	switch subcmd {
	case "rc.d":
		return shell.SetupShellRCD(shellName)
	case "path":
		return shell.SetupShellPath(shellName)
	case "login":
		fs := flag.NewFlagSet("login", flag.ExitOnError)
		notProfile := fs.Bool("not-profile", false, "Do not configure profile files (~/.profile, etc.)")
		fs.Parse(args[1:])

		return shell.SetupShellLogin(shellName, *notProfile)
	default:
		return fmt.Errorf("unknown %s subcommand: %s", shellName, subcmd)
	}
}

func handleR(args []string) error {
	fs := flag.NewFlagSet("r", flag.ExitOnError)
	notArf := fs.Bool("not-arf", false, "Skip arf console configuration")
	notRadian := fs.Bool("not-radian", false, "Deprecated alias for --not-arf")
	lintr := fs.Bool("lintr", true, "Create ~/.lintr with relaxed object naming rules if absent")
	notLintr := fs.Bool("not-lintr", false, "Skip lintr configuration")
	renv3 := fs.Bool("renv3", false, "Install renv3 and renvvv from the latest stable renvvv release using Rscript")
	switchR := fs.Bool("switch-r", false, "Configure the switch_r script and .Rprofile")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("r: unexpected argument %q", fs.Arg(0))
	}

	var explicitLintr bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "lintr" {
			explicitLintr = true
		}
	})
	if explicitLintr && *lintr && *notLintr {
		return fmt.Errorf("choose either --lintr or --not-lintr")
	}
	if *renv3 {
		if err := r.InstallRenv3(); err != nil {
			return fmt.Errorf("install renv3: %w", err)
		}
	}
	return r.SetupR(*notArf || *notRadian, *lintr && !*notLintr, *switchR)
}

func handleGit(args []string) error {
	if len(args) == 0 {
		return gitcmd.SetupGit()
	}

	subcmd := args[0]
	switch subcmd {
	case "profile":
		return gitcmd.SetupGitProfile()
	case "auth":
		fs := flag.NewFlagSet("auth", flag.ExitOnError)
		system := fs.Bool("system", false, "Use system git config")
		local := fs.Bool("local", false, "Use local git config")
		remove := fs.Bool("remove", false, "Remove existing credential helpers in the selected scope")

		loginSubcmd := ""
		authArgs := args[1:]

		if len(authArgs) > 0 && !strings.HasPrefix(authArgs[0], "-") {
			loginSubcmd = authArgs[0]
			fs.Parse(authArgs[1:])
		} else {
			fs.Parse(authArgs)
			if len(fs.Args()) > 0 {
				loginSubcmd = fs.Args()[0]
			}
		}

		scope := "--global"
		if *system {
			scope = "--system"
		} else if *local {
			scope = "--local"
		}

		if *remove {
			gitcmd.RunCommand("git", "config", scope, "--unset-all", "credential.helper")
			gitcmd.RunCommand("git", "config", scope, "--unset-all", "credential.https://github.com.helper")
		}

		if loginSubcmd == "" {
			return gitcmd.SetupGitAuth(scope)
		}

		switch loginSubcmd {
		case "text":
			return gitcmd.SetupGitAuthText(scope)
		case "cache":
			return gitcmd.SetupGitAuthCache(scope)
		case "mngr":
			return gitcmd.SetupGitAuthMngr(scope)
		default:
			return fmt.Errorf("unknown git auth subcommand: %s", loginSubcmd)
		}
	default:
		return fmt.Errorf("unknown git subcommand: %s", subcmd)
	}
}

func handleAuth(args []string) error {
	return authmjr.Run("setupmjr auth", args, shell.PrepareAuthShell)
}

func handleRepo(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("repo requires a subcommand: readme, devcontainer, or action")
	}

	subcmd := args[0]
	switch subcmd {
	case "readme":
		return repo.SetupRepoReadme()
	case "devcontainer":
		fs := flag.NewFlagSet("devcontainer", flag.ExitOnError)
		repoFlag := fs.String("repo", "MiguelRodo/comp@main", "Repository and branch to copy .devcontainer from, formatted as <owner/repo>@<branch>")
		buildFlag := fs.Bool("build", false, "Copy devcontainer prebuild action")
		fs.Parse(args[1:])

		repoStr := *repoFlag
		branchStr := "main"
		if strings.Contains(repoStr, "@") {
			parts := strings.SplitN(repoStr, "@", 2)
			repoStr = parts[0]
			branchStr = parts[1]
		}

		return repo.SetupRepoDevcontainer(repoStr, branchStr, *buildFlag)
	case "action":
		if len(args) < 2 {
			return fmt.Errorf("repo action requires an action name")
		}
		return repo.SetupRepoAction(args[1])
	default:
		return fmt.Errorf("unknown repo subcommand: %s", subcmd)
	}
}
