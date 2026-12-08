package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/auth"
)

type agentOptions struct {
	codexProvider   string
	copilotProvider string
	copilotSuffix   string
	copilotModel    string
	copilotEffort   string
	subagent        string
	authEndpoint    string
	showConfig      bool
	list            bool
	help            bool
}

func handleAgent(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "copilot-status":
			if len(args) != 1 {
				return fmt.Errorf("usage: setupmjr agent copilot-status")
			}
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			printCopilotStatus(home)
			return nil
		case "update":
			return handleAgentUpdate(args[1:])
		case "doctor":
			return handleAgentDoctor(args[1:])
		}
	}
	opts, err := parseAgentArgs(args)
	if err != nil {
		return err
	}
	if opts.help || len(args) == 0 {
		printAgentUsage()
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find home directory: %w", err)
	}

	if opts.list {
		printAgentList()
	}
	if opts.authEndpoint != "" {
		if err := setupAgentAuth(home, opts.authEndpoint); err != nil {
			return err
		}
	}
	if opts.copilotProvider != "" {
		if opts.copilotProvider == "openai" {
			if err := configureCopilotOpenAISelection(home, opts.copilotSuffix, opts.copilotModel, opts.copilotEffort); err != nil {
				return err
			}
		} else if err := switchCopilotProvider(home, opts.copilotProvider); err != nil {
			return err
		}
		if _, err := exec.LookPath("copilot"); err != nil {
			fmt.Println("Note: Copilot CLI is not currently on PATH; install it before using this provider configuration.")
		}
	}
	if opts.codexProvider != "" {
		if err := switchCodexProvider(home, opts.codexProvider); err != nil {
			return err
		}
	}
	if opts.subagent != "" {
		switch opts.subagent {
		case "agy":
			if err := setupSubagentAgy(home); err != nil {
				return err
			}
			fmt.Println("Configured Codex to use agy as the opt-in subagent.")
			if _, err := exec.LookPath("agy"); err != nil {
				fmt.Println("Note: agy is not currently on PATH; install and authenticate Google Antigravity CLI before using the subagent setup.")
			}
		case "deepseek":
			if err := setupSubagentDeepSeek(home); err != nil {
				return err
			}
			fmt.Println("Configured Codex to use DeepSeek Flash as the opt-in subagent.")
		default:
			return fmt.Errorf("unsupported subagent %q", opts.subagent)
		}
	}
	if opts.showConfig {
		if err := printAgentConfig(home); err != nil {
			return err
		}
	}
	return nil
}

func parseAgentArgs(args []string) (agentOptions, error) {
	var opts agentOptions
	var suffixSpecified bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-h", "--help":
			opts.help = true
		case "--list":
			opts.list = true
		case "--config":
			opts.showConfig = true
		case "-a", "--auth":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return agentOptions{}, fmt.Errorf("%s requires an endpoint, for example: --auth deepseek", arg)
			}
			i++
			normalised, err := normaliseAuthEndpoint(args[i])
			if err != nil {
				return agentOptions{}, err
			}
			opts.authEndpoint = normalised
		case "-p", "--copilot-provider":
			value := "github"
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				value = args[i+1]
				i++
			}
			normalised, err := normaliseCopilotProvider(value)
			if err != nil {
				return agentOptions{}, err
			}
			opts.copilotProvider = normalised
		case "--model", "--effort", "--reasoning-effort":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return agentOptions{}, fmt.Errorf("%s requires a value", arg)
			}
			i++
			if arg == "--model" {
				opts.copilotModel = args[i]
			} else {
				opts.copilotEffort = args[i]
			}
		case "--suffix":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return agentOptions{}, fmt.Errorf("--suffix requires a name")
			}
			i++
			var err error
			opts.copilotSuffix, err = auth.NormalizeSuffix(args[i])
			if err != nil {
				return agentOptions{}, err
			}
			if opts.copilotSuffix == "" {
				return agentOptions{}, fmt.Errorf("--suffix requires a nonempty name")
			}
			suffixSpecified = true
		case "-c", "--codex-provider":
			value := "openai"
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				value = args[i+1]
				i++
			}
			normalised, err := normaliseCodexProvider(value)
			if err != nil {
				return agentOptions{}, err
			}
			opts.codexProvider = normalised
		case "-s", "--subagent":
			value := "agy"
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				value = args[i+1]
				i++
			}
			normalised, err := normaliseSubagent(value)
			if err != nil {
				return agentOptions{}, err
			}
			opts.subagent = normalised
		case "--subagent-agy":
			fmt.Fprintln(os.Stderr, "Warning: --subagent-agy is deprecated; use --subagent or -s instead.")
			opts.subagent = "agy"
		default:
			return agentOptions{}, fmt.Errorf("unknown agent option: %s", arg)
		}
	}
	if suffixSpecified && opts.copilotProvider != "openai" {
		return agentOptions{}, fmt.Errorf("--suffix requires --copilot-provider openai")
	}
	if opts.copilotModel != "" || opts.copilotEffort != "" {
		if opts.copilotProvider != "openai" {
			return agentOptions{}, fmt.Errorf("--model and --effort require --copilot-provider openai")
		}
		var err error
		opts.copilotModel, opts.copilotEffort, err = normaliseCopilotOpenAIOptions(opts.copilotModel, opts.copilotEffort)
		if err != nil {
			return agentOptions{}, err
		}
	}
	return opts, nil
}

func normaliseCodexProvider(value string) (string, error) {
	switch strings.ToLower(value) {
	case "o", "openai", "chatgpt":
		return "openai", nil
	case "d", "deepseek":
		return "deepseek", nil
	default:
		return "", fmt.Errorf("unknown Codex provider %q; use openai (o) or deepseek (d)", value)
	}
}

func normaliseSubagent(value string) (string, error) {
	switch strings.ToLower(value) {
	case "a", "agy":
		return "agy", nil
	case "d", "deepseek":
		return "deepseek", nil
	default:
		return "", fmt.Errorf("unknown subagent %q; use agy or deepseek", value)
	}
}

func printAgentUsage() {
	fmt.Println(`Usage: setupmjr agent [options]
       setupmjr agent update <agy|claude|codex|copilot>
       setupmjr agent update --all
       setupmjr agent doctor
       setupmjr agent copilot-status

Commands:
  copilot-status                     Show selected Copilot route and key presence, never key contents.
  update <agent>|--all                Update installed coding-agent CLIs natively.
  doctor                             Check installations and local authentication without changing configuration.

Options:
  -a, --auth <endpoint>              Store authentication for an endpoint.
  -p, --copilot-provider [provider]  Select provider for plain copilot. Defaults to github.
      --suffix <NAME>                Select a named OpenAI credential with -p openai.
      --model <ID>                   OpenAI API model (default gpt-6.2-sol).
      --effort <LEVEL>                OpenAI reasoning effort (default medium); alias --reasoning-effort.
  -c, --codex-provider [provider]    Switch Codex provider. Defaults to openai when omitted.
  -s, --subagent [subagent]          Configure opt-in subagent. Defaults to agy when omitted.
      --config                       Show the current effective agent configuration.
      --list                         List available endpoints, providers and subagents.
  -h, --help                         Show this help.

Examples:
  setupmjr agent --auth deepseek     Store the DeepSeek API credential
  setupmjr agent -p d                Switch Copilot to DeepSeek
  setupmjr auth --openai             Store the default OpenAI API key
  setupmjr agent -p openai           Select OpenAI API for plain copilot
  setupmjr agent -p openai --suffix PRO --model gpt-6.2-sol --effort high
  setupmjr agent -p                  Switch Copilot back to GitHub-managed models
  setupmjr agent -c                  Switch Codex back to OpenAI/ChatGPT
  setupmjr agent -c d                Switch Codex to DeepSeek
  setupmjr agent -s                  Configure agy as the opt-in subagent
  setupmjr agent -s deepseek         Configure DeepSeek as the opt-in subagent`)
}

func printAgentList() {
	fmt.Println(`Auth endpoints:
  d, deepseek          Store/reuse the DeepSeek API credential only

Copilot providers:
  g, github, default   GitHub-managed Copilot models (default for -p)
  d, deepseek          DeepSeek Flash via DeepSeek's Anthropic-compatible endpoint
  o, openai            OpenAI Responses API, configurable model/effort (default Sol 6.2/medium), key from environment or shared auth file

Codex providers:
  o, openai, chatgpt   OpenAI/ChatGPT (default for -c)
  d, deepseek          DeepSeek

Subagents:
  a, agy               Google Antigravity via agy (default for -s)
  d, deepseek          DeepSeek Flash via isolated Codex`)
}

func printAgentConfig(home string) error {
	provider, err := currentCodexProvider(home)
	if err != nil {
		return err
	}
	subagent, err := currentSubagent(home)
	if err != nil {
		return err
	}
	fmt.Printf("Codex provider:   %s\n", provider)
	printCopilotStatus(home)
	fmt.Printf("Subagent:         %s\n", subagent)
	return nil
}

func currentSubagent(home string) (string, error) {
	instructions := filepath.Join(home, ".codex", "AGENTS.md")
	content, err := os.ReadFile(instructions)
	if err != nil {
		if os.IsNotExist(err) {
			return "none", nil
		}
		return "", fmt.Errorf("read Codex instructions: %w", err)
	}
	text := string(content)
	hasAgy := strings.Contains(text, "<!-- setupmjr-subagent-agy:start -->")
	hasDeepSeek := strings.Contains(text, "<!-- setupmjr-subagent-deepseek:start -->")
	switch {
	case hasAgy && hasDeepSeek:
		return "multiple (check configuration)", nil
	case hasDeepSeek:
		return "deepseek", nil
	case hasAgy:
		return "agy", nil
	default:
		return "none", nil
	}
}
