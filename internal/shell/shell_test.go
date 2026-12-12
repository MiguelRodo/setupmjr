//go:build !windows

package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartup(t *testing.T) {
	for _, name := range []string{"bash", "dash", "zsh"} {
		t.Run(name, func(t *testing.T) {
			bin, err := exec.LookPath(name)
			if err != nil {
				t.Skip(err)
			}
			home := t.TempDir()
			t.Setenv("HOME", home)
			shell, profile := "bash", ".profile"
			if name == "zsh" {
				shell, profile = "zsh", ".zprofile"
			}
			rc := "." + shell + "rc"
			if err := SetupShellRCD(shell); err != nil {
				t.Fatal(err)
			}
			run := func(script string) {
				t.Helper()
				cmd := exec.Command(bin, "-eu", "-c", script, bin, profile, rc)
				cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", script, err, out)
				}
			}
			run(`. "$HOME/$2"`) // Empty rc.d
			if err := SetupShellPath(shell); err != nil {
				t.Fatal(err)
			}
			if err := SetupShellLogin(shell, false); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, rc+".d", "count loads.sh"), []byte(`loads=$((${loads:-0}+1))`), 0600); err != nil {
				t.Fatal(err)
			}
			run(`. "$HOME/$2"; test "$loads" = 1`)
			// Source the login file explicitly to avoid reading system profiles.
			run(`. "$HOME/$1"; test "$loads" = 1
. "$HOME/$2"; test "$loads" = 1
"$0" -eu -c '. "$HOME/$1"; test "$loads" = 1' "$0" "$1"`)
		})
	}
}

func TestUpgradeStartup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, ".bashrc.d"), 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".zshrc":  `for i in $HOME/.zshrc.d/*; do [ -r "$i" ] && source "$i"; done`,
		".bashrc": `for i in "$HOME/.bashrc.d/"*; do [ -f "$i" ] && [ -r "$i" ] && source "$i"; done`,
		".profile": `# Added by setupmjr
if [ -z "$SETUPMJR_ENV_SOURCED" ] && [ -d "$HOME/.bashrc.d" ]; then
    export SETUPMJR_ENV_SOURCED=1
    for i in "$HOME/.bashrc.d"/*; do [ -r "$i" ] && source "$i"; done
fi`,
		".bashrc.d/login.sh": "# setupmjr-github-token:start\n# setupmjr-github-token:end",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(home, name), []byte("# before\n"+body+"\n# after"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := SetupShellRCD("zsh"); err != nil {
			t.Fatal(err)
		}
		if err := PrepareAuthShell("bash"); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range files {
		b, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			t.Fatal(err)
		}
		got := string(b)
		if strings.HasSuffix(name, "login.sh") {
			if got != "# before\n"+body+"\n# after" {
				t.Fatalf("modified existing login.sh: %s", got)
			}
		} else if !strings.HasPrefix(got, "# before\n") || !strings.HasSuffix(got, "\n# after") ||
			strings.Contains(got, "source ") || strings.Count(got, `. "$_setupmjr_file"`) != 1 {
			t.Fatalf("unexpected %s: %s", name, got)
		}
	}
}

func TestStartupRefusesSymlinks(t *testing.T) {
	for _, name := range []string{".bashrc", ".profile", ".bashrc.d", ".bashrc.d/login.sh", ".bashrc.d/path-executables.sh"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			path := filepath.Join(home, name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			target := t.TempDir()
			if name != ".bashrc.d" {
				target = filepath.Join(target, "user-file")
				if err := os.WriteFile(target, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			setup := PrepareAuthShell
			if strings.HasSuffix(name, "path-executables.sh") {
				setup = SetupShellPath
			}
			if err := setup("bash"); err == nil {
				t.Fatal("accepted symlink")
			}
		})
	}
}

func TestSetupShellPathPreservesEdits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for range 2 {
		if err := SetupShellPath("bash"); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, ".bashrc.d", "path-executables.sh")
	if err := os.WriteFile(path, []byte("# local edits"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetupShellPath("bash"); err == nil {
		t.Fatal("accepted changed PATH snippet")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "# local edits" {
		t.Fatalf("local edits lost: %s, %v", got, err)
	}
}
