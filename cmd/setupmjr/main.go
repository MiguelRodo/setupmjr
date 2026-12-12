package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/auth"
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
	case "install":
		if err := handleInstall(os.Args[2:]); err != nil {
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
  hpc scratch
  hpc apptainer
  hpc slurm
  hpc git
  hpc r [--not-arf] [--lintr] [--switch-r]
  shell <bash|zsh> rc.d
  shell <bash|zsh> path
  shell <bash|zsh> login [--not-profile]
  bash rc.d
  bash path
  bash login [--not-profile]
  r [--not-arf] [--lintr] [--switch-r]
  git
  git profile
  git auth [text|cache|mngr] [--system|--local] [--remove]
  auth [--env <wsl|hpc|devcontainer|codespace>] [--suffix <NAME>] [-g|--github] [-f|--hf] [-z|--zenodo] [--openai] [--s3 [--profile NAME]] [-ghz] [--non-interactive] [--system|--local]
  repo readme
  repo devcontainer [--repo <owner/repo>@<branch>] [--build]
  repo action <action-name>
  install <agents|claude|codex|copilot>
  install [--repos] [--pj] [--gh-skill]
  agent [options]
  version
  help

Run 'setupmjr agent --help' for agent options.`)
}

func handleHPC(args []string) error {
	if len(args) == 0 {
		if err := hpc.SetupHPC(); err != nil {
			return err
		}
		fmt.Println("Please run 'source ~/.bashrc' to apply the changes.")
		return nil
	}

	subcmd := args[0]
	var err error
	switch subcmd {
	case "scratch":
		err = hpc.SetupHPCScratch()
	case "apptainer":
		err = hpc.SetupHPCApptainer()
	case "slurm":
		err = hpc.SetupHPCSlurm()
	case "git":
		err = gitcmd.SetupGit()
	case "r":
		err = handleR(args[1:])
	default:
		return fmt.Errorf("unknown hpc subcommand: %s", subcmd)
	}

	if err == nil {
		fmt.Println("Please run 'source ~/.bashrc' to apply the changes.")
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
	lintr := fs.Bool("lintr", false, "Create ~/.lintr with relaxed object naming rules if absent")
	notLintr := fs.Bool("not-lintr", false, "Skip lintr configuration (the default)")
	switchR := fs.Bool("switch-r", false, "Configure the switch_r script and .Rprofile")
	fs.Parse(args)

	if *lintr && *notLintr {
		return fmt.Errorf("choose either --lintr or --not-lintr")
	}
	return r.SetupR(*notArf || *notRadian, *lintr, *switchR)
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
	opts, showHelp, err := parseAuthArgs(args)
	if err != nil {
		return err
	}
	if showHelp {
		fmt.Println(`Usage:
  setupmjr auth [--env <wsl|hpc|devcontainer|codespace>] [--suffix <NAME>] [-g|--github] [-f|--hf] [-z|--zenodo] [--openai] [--s3 [--profile NAME]] [-ghz] [--non-interactive] [--system|--local] [gh|hf|zenodo|openai|s3 ...]

Configure authentication for GitHub, Hugging Face, Zenodo, OpenAI, and S3.
Use --suffix <NAME> for project-scoped tokens (e.g. --hf --suffix PROJR -> HF_TOKEN_PROJR).
Use --s3 --profile NAME to save AWS-compatible credentials (default profile: default).
If no service flag is specified, only GitHub, Hugging Face, and Zenodo are offered (blank skips in interactive mode).`)
		return nil
	}
	return auth.SetupAuth(opts)
}

func parseAuthArgs(args []string) (auth.Options, bool, error) {
	opts := auth.Options{Scope: "--global"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			return opts, true, nil
		case arg == "--non-interactive":
			opts.NonInteractive = true
		case arg == "--system":
			opts.Scope = "--system"
		case arg == "--local":
			opts.Scope = "--local"
		case arg == "--github" || arg == "--gh":
			opts.GitHub = true
		case arg == "--hf" || arg == "--huggingface":
			opts.HF = true
		case arg == "--zenodo":
			opts.Zenodo = true
		case arg == "--openai":
			opts.OpenAI = true
		case arg == "--s3":
			opts.S3 = true
		case arg == "--profile":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") || args[i+1] == "" {
				return opts, false, fmt.Errorf("--profile requires a name")
			}
			i++
			opts.Profile = args[i]
		case strings.HasPrefix(arg, "--profile="):
			opts.Profile = strings.TrimPrefix(arg, "--profile=")
			if opts.Profile == "" {
				return opts, false, fmt.Errorf("--profile requires a name")
			}
		case arg == "--env":
			if i+1 >= len(args) {
				return opts, false, fmt.Errorf("--env requires a value (wsl, hpc, devcontainer, or codespace)")
			}
			i++
			opts.Env = args[i]
		case strings.HasPrefix(arg, "--env="):
			opts.Env = strings.TrimPrefix(arg, "--env=")
		case arg == "--suffix":
			if i+1 >= len(args) {
				return opts, false, fmt.Errorf("--suffix requires a value (e.g. PROJR)")
			}
			i++
			opts.Suffix = args[i]
		case strings.HasPrefix(arg, "--suffix="):
			opts.Suffix = strings.TrimPrefix(arg, "--suffix=")
		case strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && len(arg) > 1:
			for _, ch := range arg[1:] {
				switch ch {
				case 'g':
					opts.GitHub = true
				case 'f', 'h':
					opts.HF = true
				case 'z':
					opts.Zenodo = true
				default:
					return opts, false, fmt.Errorf("unknown auth flag: -%c", ch)
				}
			}
		case !strings.HasPrefix(arg, "-"):
			switch strings.ToLower(arg) {
			case "gh", "github":
				opts.GitHub = true
			case "hf", "huggingface":
				opts.HF = true
			case "zen", "zenodo":
				opts.Zenodo = true
			case "openai":
				opts.OpenAI = true
			case "s3":
				opts.S3 = true
			default:
				return opts, false, fmt.Errorf("unknown auth service: %s (expected github, hf, zenodo, openai, or s3)", arg)
			}
		default:
			return opts, false, fmt.Errorf("unknown auth flag: %s", arg)
		}
	}
	if opts.Profile != "" && !opts.S3 {
		return opts, false, fmt.Errorf("--profile requires --s3")
	}
	return opts, false, nil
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
