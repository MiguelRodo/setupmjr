package hpc

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/MiguelRodo/authmjr"
	"github.com/MiguelRodo/setupmjr/internal/assets"
	"github.com/MiguelRodo/setupmjr/internal/gitcmd"
	"github.com/MiguelRodo/setupmjr/internal/r"
	"github.com/MiguelRodo/setupmjr/internal/shell"
	"github.com/MiguelRodo/setupmjr/internal/sysutil"
)

// SetupHPC runs the master HPC setup.
func SetupHPC() error {
	return setupHPC(runtime.GOOS)
}

func setupHPC(goos string) error {
	if goos != "linux" {
		return fmt.Errorf("HPC setup is Linux-only")
	}

	fmt.Println("Running master HPC setup...")

	if err := shell.SetupShellPath("bash"); err != nil {
		return err
	}
	if err := shell.SetupShellLogin("bash", false); err != nil {
		return err
	}
	if err := shell.SetupShellPath("zsh"); err != nil {
		return err
	}
	if err := shell.SetupShellLogin("zsh", false); err != nil {
		return err
	}
	if err := gitcmd.SetupGitProfile(); err != nil {
		return err
	}
	if err := authmjr.SetupAuth(authmjr.Options{Env: authmjr.EnvHPC}); err != nil {
		return err
	}
	if err := SetupHPCScratch(); err != nil {
		return err
	}
	if err := SetupHPCApptainer(); err != nil {
		return err
	}
	if err := SetupHPCSlurm(); err != nil {
		return err
	}
	return r.SetupR(false, true, false)
}

// SetupHPCScratch installs the same sourceable snippet for Bash and Zsh.
func SetupHPCScratch() error {
	return setupScratch(false)
}

// MigrateHPCScratch updates existing managed files without wiring login scripts.
func MigrateHPCScratch() error {
	return setupScratch(true)
}

func setupScratch(migrate bool) error {
	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}
	const src = "bashrc.d/hpc-scratch.sh"
	const legacy = "5d3b76e86714b2f68c1c78180975d952077776262f0f75c63556a28d536ed5f3"
	const global = "3794caa653f94ed002ab89a85b4565e6f5d2cec207bf01f7a771c5d43dec68ea"
	const scoped = "4c61b014e13f75fb4bb8ea4d0b6ea34265d3673349a9812685449d0900290db7"
	current, err := assets.FS.ReadFile(src)
	if err != nil {
		return err
	}

	// Check both shells before changing either. An existing account may
	// depend on global exports for an older image.
	var install []string
	for _, name := range []string{"bash", "zsh"} {
		dir := filepath.Join(home, "."+name+"rc.d")
		if info, err := os.Lstat(dir); err != nil && !os.IsNotExist(err) {
			return err
		} else if err == nil && !info.IsDir() {
			return fmt.Errorf("expected a directory, refusing %s", dir)
		}
		dst := filepath.Join(dir, "hpc-scratch.sh")
		info, err := os.Lstat(dst)
		if os.IsNotExist(err) {
			if !migrate {
				install = append(install, name)
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular file %s", dst)
		}
		old, err := os.ReadFile(dst)
		if err != nil {
			return err
		}
		switch fmt.Sprintf("%x", sha256.Sum256(old)) {
		case legacy, global, scoped:
			if !migrate {
				fmt.Printf("Keeping %s. Review existing jobs before running setupmjr hpc scratch --migrate.\n", dst)
				continue
			}
		case fmt.Sprintf("%x", sha256.Sum256(current)):
		default:
			return fmt.Errorf("preserving modified %s, review local edits before migration", dst)
		}
		install = append(install, name)
	}
	for _, name := range install {
		var previous []string
		if migrate {
			previous = []string{legacy, global, scoped}
		} else if err := shell.SetupShellRCD(name); err != nil {
			return err
		}
		dst := filepath.Join(home, "."+name+"rc.d", "hpc-scratch.sh")
		if err := sysutil.CopyEmbedFile(assets.FS, src, dst, 0755, previous...); err != nil {
			return err
		}
		fmt.Printf("Configured %s\n", dst)
	}
	return nil
}

func SetupHPCApptainer() error { return installUtility("apptainermjr") }

func SetupHPCSlurm() error { return installUtility("slurmmjr") }
