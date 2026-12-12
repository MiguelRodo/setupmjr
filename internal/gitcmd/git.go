package gitcmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/MiguelRodo/authmjr"
	"github.com/MiguelRodo/setupmjr/internal/shell"
)

// RunCommand runs a command and returns its standard output and error.
func RunCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func SetupGitProfile() error {
	name, _ := RunCommand("git", "config", "--global", "user.name")
	email, _ := RunCommand("git", "config", "--global", "user.email")

	reader := bufio.NewReader(os.Stdin)

	if name == "" {
		fmt.Print("Enter Git user.name: ")
		nameInput, _ := reader.ReadString('\n')
		nameInput = strings.TrimSpace(nameInput)
		if nameInput != "" {
			if _, err := RunCommand("git", "config", "--global", "user.name", nameInput); err != nil {
				return fmt.Errorf("set git user.name: %w", err)
			}
			fmt.Printf("Set git user.name to %s\n", nameInput)
		}
	} else {
		fmt.Printf("Git user.name already set to %s\n", name)
	}

	if email == "" {
		fmt.Print("Enter Git user.email: ")
		emailInput, _ := reader.ReadString('\n')
		emailInput = strings.TrimSpace(emailInput)
		if emailInput != "" {
			if _, err := RunCommand("git", "config", "--global", "user.email", emailInput); err != nil {
				return fmt.Errorf("set git user.email: %w", err)
			}
			fmt.Printf("Set git user.email to %s\n", emailInput)
		}
	} else {
		fmt.Printf("Git user.email already set to %s\n", email)
	}

	return nil
}

func SetupGitAuth(scope string) error {
	return authmjr.Options{PrepareShell: shell.PrepareAuthShell}.SetupGitAuth(scope)
}

func SetupGitAuthText(scope string) error {
	return authmjr.Options{PrepareShell: shell.PrepareAuthShell}.SetupGitAuthText(scope)
}

func SetupGitAuthCache(scope string) error {
	if _, err := RunCommand("git", "config", scope, "credential.helper", "cache"); err != nil {
		return fmt.Errorf("set credential.helper cache: %w", err)
	}
	fmt.Println("Configured git to use cache credential helper")
	return nil
}

func SetupGitAuthMngr(scope string) error {
	if _, err := RunCommand("git", "config", scope, "credential.helper", "manager"); err != nil {
		fmt.Printf("Warning: failed to set manager credential helper: %v\n", err)
	} else {
		fmt.Println("Configured git to use manager credential helper")
	}
	return nil
}

func SetupGit() error {
	if err := SetupGitProfile(); err != nil {
		return err
	}
	return SetupGitAuth("--global")
}
