package main

import (
	"fmt"
	"path/filepath"

	"github.com/MiguelRodo/agent-utils"
)

func selectCopilot(home string, opts agentOptions) error {
	if err := copilot.Select(home, opts.copilotProvider, opts.copilotSuffix, opts.copilotModel, opts.copilotEffort); err != nil {
		return err
	}
	sourceBlock := `if [ -r "$HOME/.config/setupmjr/agent/copilot.sh" ]; then
    . "$HOME/.config/setupmjr/agent/copilot.sh"
fi`
	for _, rc := range []string{".bashrc", ".zshrc"} {
		if err := updateManagedBlock(
			filepath.Join(home, rc),
			"# setupmjr-copilot-provider:start",
			"# setupmjr-copilot-provider:end",
			sourceBlock,
		); err != nil {
			return fmt.Errorf("configure %s for Copilot provider: %w", rc, err)
		}
	}
	fmt.Println("On first setup or after upgrading, run source ~/.config/setupmjr/agent/copilot.sh in an open Bash/Zsh terminal.")
	fmt.Println("New shells load the function automatically. Use plain copilot after switching providers.")
	fmt.Println("Configured route/status: setupmjr agent copilot-status (actual API billing is not verified).")
	return nil
}
