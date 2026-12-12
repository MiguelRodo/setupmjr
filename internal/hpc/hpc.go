package hpc

import (
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/MiguelRodo/setupmjr/internal/assets"
	"github.com/MiguelRodo/setupmjr/internal/auth"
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
	if err := auth.SetupAuth(auth.Options{Env: auth.EnvHPC, Scope: "--global"}); err != nil {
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

// SetupHPCScratch copies the hpc-scratch.sh script.
func SetupHPCScratch() error {
	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}

	bashrcd := filepath.Join(home, ".bashrc.d")
	if err := sysutil.EnsureDirExists(bashrcd, 0755); err != nil {
		return err
	}

	dst := filepath.Join(bashrcd, "hpc-scratch.sh")
	if err := sysutil.CopyEmbedFile(assets.FS, "bashrc.d/hpc-scratch.sh", dst, 0755); err != nil {
		return fmt.Errorf("copy hpc-scratch.sh: %w", err)
	}
	fmt.Printf("Copied hpc-scratch.sh to %s\n", dst)

	return nil
}

func SetupHPCApptainer() error { return installUtility("apptainer-utils") }

func SetupHPCSlurm() error { return installUtility("slurm-utils") }
