package hpc

import (
	"fmt"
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
	return r.SetupR(false, false, false)
}

// SetupHPCScratch installs the same sourceable snippet for Bash and Zsh.
func SetupHPCScratch() error {
	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}

	const legacy = "5d3b76e86714b2f68c1c78180975d952077776262f0f75c63556a28d536ed5f3"
	for _, name := range []string{"bash", "zsh"} {
		if err := shell.SetupShellRCD(name); err != nil {
			return err
		}
		dst := filepath.Join(home, "."+name+"rc.d", "hpc-scratch.sh")
		if err := sysutil.CopyEmbedFile(assets.FS, "bashrc.d/hpc-scratch.sh", dst, 0755, legacy); err != nil {
			return err
		}
		fmt.Printf("Configured %s\n", dst)
	}
	return nil
}

func SetupHPCApptainer() error { return installUtility("apptainermjr") }

func SetupHPCSlurm() error { return installUtility("slurmmjr") }
