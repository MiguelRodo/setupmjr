package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAgentCopilotShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Bash integration")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	rc := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(rc, []byte("export EXISTING=yes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := handleAgent([]string{"-p", "openai", "--suffix", "PRO", "--model", "gpt-example", "--effort", "high"}); err != nil {
		t.Fatal(err)
	}
	// Exercise the shared credential contract across the two released modules.
	t.Setenv("OPENAI_API_KEY_PRO", "fake-pro")
	if err := handleAuth([]string{"--openai", "--suffix", "PRO", "--non-interactive"}); err != nil {
		t.Fatal(err)
	}
	fake := `#!/bin/sh
set -eu
test "$EXISTING" = yes
test "$COPILOT_OFFLINE" = true
test "$COPILOT_PROVIDER_API_KEY" = fake-pro
test -z "${OPENAI_API_KEY:-}${OPENAI_API_KEY_PRO:-}"
test "$3" = gpt-example
test "$5" = high
test "$6" = "two words"
`
	if err := os.WriteFile(filepath.Join(home, "copilot"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", `set -eu
. "$HOME/.bashrc"
test "$OPENAI_API_KEY_PRO" = fake-pro
unset OPENAI_API_KEY_PRO
copilot "two words"
`)
	cmd.Env = []string{"HOME=" + home, "PATH=" + home + ":" + os.Getenv("PATH"), "OPENAI_API_KEY=fake-default", "HF_PAT="}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
