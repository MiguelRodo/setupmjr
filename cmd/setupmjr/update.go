package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

func runUpdate(args []string) error {
	if len(args) != 1 || args[0] != "--all" {
		return errors.New("usage: setupmjr update --all")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return updateInstalled(self, os.Stdout)
}

// Keep setupmjr last. Each installed program owns its download and replacement.
func updateInstalled(self string, out io.Writer) error {
	var failures []error
	for _, name := range []string{"repos", "pj", "projects", "setupmjr"} {
		path := self
		if name != "setupmjr" {
			p, err := exec.LookPath(name)
			if errors.Is(err, exec.ErrNotFound) {
				fmt.Fprintf(out, "%s current=- target=- method=absent outcome=skipped\n", name)
				continue
			}
			if err != nil {
				fmt.Fprintf(out, "%s current=? target=? method=unknown outcome=failed (%v)\n", name, err)
				failures = append(failures, err)
				continue
			}
			path = p
		}
		// Older pj treats arbitrary positional arguments as prompts. Never probe it
		// with the subcommand itself.
		help, err := exec.Command(path, "--help").Output()
		if err != nil || !advertisesSelfUpdate(name, string(help)) {
			fmt.Fprintf(out, "%s current=? target=? method=unknown outcome=unsupported\n", name)
			failures = append(failures, fmt.Errorf("%s does not advertise self-update", name))
			continue
		}
		cmd := exec.Command(path, "self-update")
		var log strings.Builder
		stream := io.MultiWriter(out, &log)
		cmd.Stdout, cmd.Stderr = stream, stream
		if err := cmd.Run(); err != nil {
			reported := false
			for _, line := range strings.Split(log.String(), "\n") {
				if strings.HasPrefix(line, name+" current=") && strings.Contains(line, " outcome=") {
					reported = true
					break
				}
			}
			if !reported {
				if log.Len() > 0 && !strings.HasSuffix(log.String(), "\n") {
					fmt.Fprintln(out)
				}
				fmt.Fprintf(out, "%s current=? target=? method=unknown outcome=failed\n", name)
			}
			fmt.Fprintf(out, "%s update failed (%v)\n", name, err)
			failures = append(failures, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

func advertisesSelfUpdate(name, help string) bool {
	for _, line := range strings.Split(help, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == name {
			fields = fields[1:]
		}
		if len(fields) > 0 && fields[0] == "self-update" {
			return true
		}
	}
	return false
}
