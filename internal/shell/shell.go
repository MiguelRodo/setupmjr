package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/assets"
	"github.com/MiguelRodo/setupmjr/internal/sysutil"
)

func ensureRCD(home, shellName string) (string, error) {
	if shellName != "bash" && shellName != "zsh" {
		return "", fmt.Errorf("unsupported shell: %s", shellName)
	}
	dir := filepath.Join(home, "."+shellName+"rc.d")
	if err := sysutil.EnsureDirExists(dir, 0755); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("expected a directory, refusing symlink at %s", dir)
	}
	return dir, nil
}

// SetupShellRCD wires the interactive shell's startup file.
func SetupShellRCD(shellName string) error {
	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}
	dir, err := ensureRCD(home, shellName)
	if err != nil {
		return err
	}
	legacy := fmt.Sprintf(`for i in "$HOME/%s/"*; do [ -f "$i" ] && [ -r "$i" ] && source "$i"; done`, filepath.Base(dir))
	older := fmt.Sprintf(`for i in $HOME/%s/*; do [ -r "$i" ] && source "$i"; done`, filepath.Base(dir))
	return wireStartup(filepath.Join(home, "."+shellName+"rc"), shellName, legacy, older)
}

// SetupShellPath copies path-executables.sh to ~/.<shell>rc.d.
func SetupShellPath(shellName string) error {
	if err := SetupShellRCD(shellName); err != nil {
		return err
	}

	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}

	dst := filepath.Join(home, "."+shellName+"rc.d", "path-executables.sh")
	if err := sysutil.CopyEmbedFile(assets.FS, "bashrc.d/path-executables.sh", dst, 0755); err != nil {
		return fmt.Errorf("copy path-executables.sh: %w", err)
	}
	fmt.Printf("Copied path-executables.sh to %s\n", dst)

	return nil
}

// PrepareAuthShell wires login.sh before authmjr adds a managed export.
func PrepareAuthShell(shellName string) error {
	if err := SetupShellRCD(shellName); err != nil {
		return err
	}
	return SetupShellLogin(shellName, false)
}

// SetupShellLogin copies login.sh to ~/.<shell>rc.d and configures the login profile.
func SetupShellLogin(shellName string, notProfile bool) error {
	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}

	dir, err := ensureRCD(home, shellName)
	if err != nil {
		return err
	}

	// Existing login.sh files may contain authmjr blocks and local edits.
	dst := filepath.Join(dir, "login.sh")
	if _, err := regularFile(dst); os.IsNotExist(err) {
		if err := sysutil.CopyEmbedFile(assets.FS, "bashrc.d/login.sh", dst, 0755); err != nil {
			return fmt.Errorf("copy login.sh: %w", err)
		}
		fmt.Printf("Copied login.sh to %s\n", dst)
	} else if err != nil {
		return err
	}
	return SetupShellProfile(shellName, notProfile)
}

func regularFile(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing non-regular file %s", path)
	}
	return info, err
}

// SetupShellProfile wires the shell's preferred login profile.
func SetupShellProfile(shellName string, notProfile bool) error {
	if notProfile {
		fmt.Println("Skipping profile configuration due to --not-profile flag.")
		return nil
	}

	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}

	var profileFile string
	switch shellName {
	case "bash":
		profileFile = ".profile"
		for _, name := range []string{".bash_profile", ".bash_login"} {
			if _, err := regularFile(filepath.Join(home, name)); err == nil {
				profileFile = name
				break
			} else if !os.IsNotExist(err) {
				return err
			}
		}
	case "zsh":
		profileFile = ".zprofile"
	default:
		return fmt.Errorf("unsupported shell for profile setup: %s", shellName)
	}

	legacy := fmt.Sprintf(`# Added by setupmjr
if [ -z "$SETUPMJR_ENV_SOURCED" ] && [ -d "$HOME/%[1]s" ]; then
    export SETUPMJR_ENV_SOURCED=1
    for i in "$HOME/%[1]s"/*; do [ -r "$i" ] && source "$i"; done
fi`, "."+shellName+"rc.d")
	return wireStartup(filepath.Join(home, profileFile), shellName, legacy)
}

// Use the same shell-local guard whether the profile or the rc file runs first.
func wireStartup(path, shellName string, previous ...string) error {
	rcDir := "." + shellName + "rc.d"
	glob := "*"
	if shellName == "zsh" {
		glob = "*(N)" // An empty directory otherwise raises NOMATCH in Zsh.
	}
	block := fmt.Sprintf(`# Added by setupmjr
if [ "${_setupmjr_%[1]s_loaded:-}" != "$$" ] && [ -d "$HOME/%[2]s" ]; then
    _setupmjr_%[1]s_loaded=$$
    for _setupmjr_file in "$HOME/%[2]s"/%[3]s; do
        if [ -f "$_setupmjr_file" ] && [ -r "$_setupmjr_file" ]; then
            . "$_setupmjr_file"
        fi
    done
    unset _setupmjr_file
fi`, shellName, rcDir, glob)

	info, err := regularFile(path)
	if err == nil {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Replace only complete, unchanged lines emitted by older releases.
		content := "\n" + string(b) + "\n"
		for _, legacy := range previous {
			if updated := strings.Replace(content, "\n"+legacy+"\n", "\n"+block+"\n", 1); updated != content {
				return sysutil.WriteFileAtomic(path, []byte(updated[1:len(updated)-1]), info.Mode().Perm())
			}
		}
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, rcDir) {
				return nil // Already wired, possibly by the user.
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return sysutil.AppendToFileIfNotExists(path, block+"\n", 0644)
}
