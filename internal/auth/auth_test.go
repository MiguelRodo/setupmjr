package auth

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetupAuthHPCStoresProtectedTokensAndScrubsLegacy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GH_TOKEN", "ghp-hpc-secret")
	t.Setenv("GITHUB_PAT", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("HF_TOKEN", "hf-hpc-secret")
	t.Setenv("HF_PAT", "")
	t.Setenv("ZENODO_TOKEN", "zen-hpc-secret")

	// Seed a legacy login.sh with plaintext HF and Zenodo tokens.
	legacyLogin := filepath.Join(home, ".bashrc.d", "login.sh")
	if err := os.MkdirAll(filepath.Dir(legacyLogin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyLogin, []byte("KEEP_ME=1\nHF_PAT=\"old-hf\"\nZENODO_TOKEN=\"old-zen\"\n"), 0755); err != nil {
		t.Fatal(err)
	}

	err := SetupAuth(Options{
		Env:            EnvHPC,
		GitHub:         true,
		HF:             true,
		Zenodo:         true,
		NonInteractive: true,
		Scope:          "--global",
	})
	if err != nil {
		t.Fatalf("SetupAuth(hpc): %v", err)
	}

	wantFiles := map[string]string{
		"github.token":      "ghp-hpc-secret",
		"huggingface.token": "hf-hpc-secret",
		"zenodo.token":      "zen-hpc-secret",
	}
	for name, want := range wantFiles {
		p := filepath.Join(home, ".config", "setupmjr", "auth", name)
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got := strings.TrimSpace(string(b)); got != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
		if runtime.GOOS != "windows" {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0600 {
				t.Fatalf("%s mode = %o, want 600", name, info.Mode().Perm())
			}
		}
	}

	for _, shellName := range []string{"bash", "zsh"} {
		loginBytes, err := os.ReadFile(filepath.Join(home, "."+shellName+"rc.d", "login.sh"))
		if err != nil {
			t.Fatal(err)
		}
		text := string(loginBytes)
		for _, secret := range []string{"ghp-hpc-secret", "hf-hpc-secret", "zen-hpc-secret", "old-hf", "old-zen"} {
			if strings.Contains(text, secret) {
				t.Fatalf("%s login.sh leaked secret %q", shellName, secret)
			}
		}
		for _, marker := range []string{hfBlockStart, zenodoBlockStart} {
			if strings.Count(text, marker) != 1 {
				t.Fatalf("%s login.sh marker %s count = %d, want 1", shellName, marker, strings.Count(text, marker))
			}
		}
	}
	bashLogin, _ := os.ReadFile(legacyLogin)
	if !strings.Contains(string(bashLogin), "KEEP_ME=1") {
		t.Fatal("unrelated content in bash login.sh was removed")
	}
}

func TestSetupAuthCodespaceWiresGitHubPatFallbackPrecedence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell precedence check")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	if err := SetupAuth(Options{
		Env:            EnvCodespace,
		GitHub:         true,
		NonInteractive: true,
		Scope:          "--global",
	}); err != nil {
		t.Fatalf("SetupAuth(codespace): %v", err)
	}

	loginPath := filepath.Join(home, ".bashrc.d", "login.sh")

	// Case 1: GH_TOKEN takes precedence over GITHUB_TOKEN for GITHUB_PAT.
	cmd := exec.Command("bash", "-c", `. "$1" && printf '%s|%s' "$GH_TOKEN" "$GITHUB_PAT"`, "_", loginPath)
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GH_TOKEN=broad-gh", "GITHUB_TOKEN=scoped-cs"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bash case 1 failed: %v (%s)", err, out)
	}
	if string(out) != "broad-gh|broad-gh" {
		t.Fatalf("case 1 got %q, want broad-gh|broad-gh", out)
	}

	// Case 2: Only GITHUB_TOKEN present -> populates both GH_TOKEN and GITHUB_PAT.
	cmd = exec.Command("bash", "-c", `. "$1" && printf '%s|%s' "$GH_TOKEN" "$GITHUB_PAT"`, "_", loginPath)
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GITHUB_TOKEN=scoped-cs"}
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bash case 2 failed: %v (%s)", err, out)
	}
	if string(out) != "scoped-cs|scoped-cs" {
		t.Fatalf("case 2 got %q, want scoped-cs|scoped-cs", out)
	}
}

func TestSetupAuthNonInteractiveSkipsImplicitMissingAndErrorsExplicitMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	}
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_PAT", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("HF_TOKEN", "")
	t.Setenv("HF_PAT", "")
	t.Setenv("ZENODO_TOKEN", "")

	// Implicit all-services in non-interactive mode skips missing tokens cleanly.
	if err := SetupAuth(Options{Env: EnvHPC, NonInteractive: true}); err != nil {
		t.Fatalf("implicit non-interactive SetupAuth: %v", err)
	}

	// Explicit --zenodo with no token errors in non-interactive mode.
	if err := SetupAuth(Options{Env: EnvHPC, Zenodo: true, NonInteractive: true}); err == nil {
		t.Fatal("expected error for explicit --zenodo with no token in non-interactive mode")
	}
}

func TestSetupAuthSuffixedTokenCoexistsWithDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	}
	t.Setenv("HF_TOKEN", "hf-default")
	t.Setenv("HF_PAT", "")
	t.Setenv("HF_TOKEN_PROJR", "hf-projr-scoped")
	t.Setenv("HF_PAT_PROJR", "")

	if err := SetupAuth(Options{Env: EnvHPC, HF: true, NonInteractive: true}); err != nil {
		t.Fatalf("default HF: %v", err)
	}
	if err := SetupAuth(Options{Env: EnvHPC, HF: true, Suffix: "projr", NonInteractive: true}); err != nil {
		t.Fatalf("suffixed HF: %v", err)
	}

	scopedPath := filepath.Join(home, ".config", "setupmjr", "auth", "huggingface_projr.token")
	b, err := os.ReadFile(scopedPath)
	if err != nil {
		t.Fatalf("read scoped token: %v", err)
	}
	if got := strings.TrimSpace(string(b)); got != "hf-projr-scoped" {
		t.Fatalf("scoped token = %q, want hf-projr-scoped", got)
	}

	loginBytes, err := os.ReadFile(filepath.Join(home, ".bashrc.d", "login.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(loginBytes)
	if !strings.Contains(text, "# setupmjr-hf-token:start") || !strings.Contains(text, "# setupmjr-hf-token-projr:start") {
		t.Fatalf("expected both default and suffixed HF blocks in login.sh:\n%s", text)
	}
	if !strings.Contains(text, "HF_TOKEN_PROJR") {
		t.Fatalf("expected HF_TOKEN_PROJR export in login.sh:\n%s", text)
	}
}
