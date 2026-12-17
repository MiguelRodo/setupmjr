package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
)

// Coding-agent installers are owned by their vendors. setupmjr only stages and
// invokes the documented installers; it does not manage logins or API tokens.
const (
	agyUnixInstaller    = "https://antigravity.google/cli/install.sh"
	agyWinInstaller     = "https://antigravity.google/cli/install.ps1"
	claudeUnixInstaller = "https://claude.ai/install.sh"
	codexUnixInstaller  = "https://chatgpt.com/codex/install.sh"
	codexWinInstaller   = "https://chatgpt.com/codex/install.ps1"
	copilotInstaller    = "https://gh.io/copilot-install"
)

type codingAgentInstallPlan struct {
	command string
	args    []string
	url     string // Empty for package-manager installations.
	ext     string
}

var (
	codingAgentDownload = netutil.DownloadFileWithProgress
	installHeartbeat    = 15 * time.Second
	codingAgentLookPath = exec.LookPath
	codingAgentRun      = func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		// Codex can prompt through /dev/tty even with stdin closed.
		cmd.Env = append(os.Environ(), "CODEX_NON_INTERACTIVE=1")
		cmd.SysProcAttr = installerProcessAttrs()
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
)

func codingAgentInstallPlanFor(agent, goos string) (codingAgentInstallPlan, error) {
	switch goos {
	case "windows":
		switch agent {
		case "agy":
			return codingAgentInstallPlan{command: "powershell.exe", args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}, url: agyWinInstaller, ext: ".ps1"}, nil
		case "claude":
			return codingAgentInstallPlan{command: "winget", args: []string{"install", "--id", "Anthropic.ClaudeCode", "--exact", "--source", "winget", "--disable-interactivity"}}, nil
		case "codex":
			return codingAgentInstallPlan{command: "powershell.exe", args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}, url: codexWinInstaller, ext: ".ps1"}, nil
		case "copilot":
			return codingAgentInstallPlan{command: "winget", args: []string{"install", "--id", "GitHub.Copilot", "--exact", "--source", "winget", "--disable-interactivity"}}, nil
		}
	case "linux", "darwin":
		switch agent {
		case "agy":
			return codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: agyUnixInstaller, ext: ".sh"}, nil
		case "claude":
			return codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: claudeUnixInstaller, ext: ".sh"}, nil
		case "codex":
			return codingAgentInstallPlan{command: "sh", url: codexUnixInstaller, ext: ".sh"}, nil
		case "copilot":
			return codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: copilotInstaller, ext: ".sh"}, nil
		}
	default:
		return codingAgentInstallPlan{}, fmt.Errorf("coding-agent installation is unsupported on %s", goos)
	}
	return codingAgentInstallPlan{}, fmt.Errorf("unknown coding agent %q (choose agy, claude, codex or copilot)", agent)
}

func installCodingAgent(agent string) error {
	return installCodingAgentForOS(agent, runtime.GOOS, os.Stdout)
}

func installCodingAgentForOS(agent, goos string, out io.Writer) error {
	plan, err := codingAgentInstallPlanFor(agent, goos)
	if err != nil {
		return err
	}
	if _, err := codingAgentLookPath(plan.command); err != nil {
		return fmt.Errorf("install %s: %s is required: %w", agent, plan.command, err)
	}

	// WinGet is responsible for fetching and validating its signed packages.
	if plan.url == "" {
		if err := runCodingAgentInstaller(out, agent, "installing with "+plan.command, plan.command, plan.args...); err != nil {
			return fmt.Errorf("install %s using %s: %w", agent, plan.command, err)
		}
		return nil
	}

	// Never pipe a partially downloaded remote script into a shell. The
	// bounded downloader must finish successfully before any code executes.
	tempDir, err := os.MkdirTemp("", "setupmjr-agent-install-*")
	if err != nil {
		return fmt.Errorf("prepare %s installer: %w", agent, err)
	}
	defer os.RemoveAll(tempDir)
	script := filepath.Join(tempDir, "install"+plan.ext)
	fmt.Fprintf(out, "%s: downloading installer from %s\n", agent, plan.url)
	if err := codingAgentDownload(plan.url, script, netutil.ProgressPrinter(out, agent)); err != nil {
		return fmt.Errorf("download %s installer: %w", agent, err)
	}
	args := append(append([]string(nil), plan.args...), script)
	if err := runCodingAgentInstaller(out, agent, "running vendor installer", plan.command, args...); err != nil {
		return fmt.Errorf("run %s installer: %w", agent, err)
	}
	return nil
}

// Vendor installers may download large binaries silently (Claude Code's is
// hundreds of MB), so report elapsed time until the installer exits.
func runCodingAgentInstaller(out io.Writer, agent, stage, name string, args ...string) error {
	return runInstallStage(out, agent, stage, func() error {
		return codingAgentRun(name, args...)
	})
}

func runInstallStage(out io.Writer, tool, stage string, run func() error) error {
	fmt.Fprintf(out, "%s: %s...\n", tool, stage)
	start := time.Now()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(installHeartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				fmt.Fprintf(out, "%s: still %s (%s elapsed)\n", tool, stage, time.Since(start).Round(time.Second))
			}
		}
	}()
	err := run()
	close(stop)
	<-stopped
	return err
}
