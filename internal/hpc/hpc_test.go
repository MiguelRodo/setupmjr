package hpc

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetupHPCRejectsNonLinuxBeforeChangingHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	err := setupHPC("darwin")
	if err == nil || err.Error() != "HPC setup is Linux-only" {
		t.Fatalf("setupHPC(darwin) error = %v, want Linux-only error", err)
	}

	for _, path := range []string{".bashrc", ".bashrc.d", ".zshrc", ".zshrc.d", ".config"} {
		if _, err := os.Stat(filepath.Join(home, path)); !os.IsNotExist(err) {
			t.Fatalf("setupHPC(darwin) changed %s before failing", path)
		}
	}
}

func TestSlurmSbatchRespectsGitIgnoreAndIncludesJobID(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("SLURM helper scripts are Linux-only")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := SetupHPCSlurm(); err != nil {
		t.Fatalf("SetupHPCSlurm() error = %v", err)
	}

	binDir := filepath.Join(home, ".local", "bin")
	stubSbatch := filepath.Join(binDir, "sbatch")
	argsFile := filepath.Join(t.TempDir(), "sbatch-args.txt")
	stubContent := "#!/usr/bin/env bash\nprintf '%s\\n' \"$@\" > '" + argsFile + "'\necho 'Submitted batch job 424242'\n"
	if err := os.WriteFile(stubSbatch, []byte(stubContent), 0o755); err != nil {
		t.Fatalf("write stub sbatch: %v", err)
	}

	repo := t.TempDir()
	initCmd := exec.Command("git", "init", repo)
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %v (%s)", err, out)
	}
	gitignorePath := filepath.Join(repo, ".gitignore")
	initialIgnore := "_tmp/**\n"
	if err := os.WriteFile(gitignorePath, []byte(initialIgnore), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}

	jobScript := filepath.Join(repo, "job.sbatch")
	if err := os.WriteFile(jobScript, []byte("#!/usr/bin/env bash\necho ok\n"), 0o755); err != nil {
		t.Fatalf("write job script: %v", err)
	}

	cmd := exec.Command(filepath.Join(binDir, "slurm-sbatch"), "job.sbatch")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "PATH="+binDir+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("slurm-sbatch failed: %v\n%s", err, out)
	}

	gotIgnore, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if string(gotIgnore) != initialIgnore {
		t.Fatalf(".gitignore was modified:\ngot:\n%s\nwant:\n%s", gotIgnore, initialIgnore)
	}

	argsBytes, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read sbatch args: %v", err)
	}
	if !strings.Contains(string(argsBytes), "_%j_out.txt") {
		t.Fatalf("sbatch args missing %%j log pattern: %s", argsBytes)
	}
	if !strings.Contains(string(out), "_424242_out.txt") {
		t.Fatalf("slurm-sbatch output did not resolve job ID in log path:\n%s", out)
	}
}

func TestApptainerPathFindsSIFWhenOptionalDirsMissing(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Apptainer helper scripts are Linux-only")
	}

	home := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("HOME", home)
	if err := SetupHPCApptainer(); err != nil {
		t.Fatalf("SetupHPCApptainer() error = %v", err)
	}

	wantSIF := filepath.Join(cacheDir, "compacscytoftcells.sif")
	if err := os.WriteFile(wantSIF, []byte("sif"), 0o644); err != nil {
		t.Fatalf("write dummy sif: %v", err)
	}

	binDir := filepath.Join(home, ".local", "bin")
	cmd := exec.Command(filepath.Join(binDir, "apptainer-path"), "-f", "compacscytoftcells")
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"APPTAINER_CACHE_DIR="+cacheDir,
		"USER=nonexistent_user_for_test",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("apptainer-path failed: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != wantSIF {
		t.Fatalf("apptainer-path = %q, want %q", got, wantSIF)
	}
}
