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

func TestScratchStartup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shells")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	for range 2 {
		if err := SetupHPCScratch(); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"bash", "zsh", "dash"} {
		t.Run(name, func(t *testing.T) {
			bin, err := exec.LookPath(name)
			if err != nil {
				t.Skip(err)
			}
			dir := t.TempDir()
			scratch := filepath.Join(dir, "job space")
			if err := os.Mkdir(scratch, 0700); err != nil {
				t.Fatal(err)
			}
			entry := ".bashrc.d/hpc-scratch.sh"
			if name != "dash" {
				entry = "." + name + "rc"
			}
			cmd := exec.Command(bin, "-euc", `
. "$HOME/$ENTRY"
check_clean() {
    test -z "${R_PACKAGES_AUTO_RENV_PATHS_ROOT+x}${R_PACKAGES_AUTO_RENV_PATHS_LIBRARY_ROOT+x}"
    test -z "${R_PACKAGES_AUTO_RENV_PATHS_CACHE+x}${R_PACKAGES_AUTO_RENV_PATHS_SANDBOX+x}"
    test -z "${RENV_PATHS_ROOT+x}${RENV_PATHS_LIBRARY_ROOT+x}${RENV_PATHS_CACHE+x}${RENV_PATHS_SANDBOX+x}"
    test -z "${R_LIBS+x}${RENV_CONFIG_SANDBOX_ENABLED+x}${RENV_CONFIG_PAK_ENABLED+x}"
}
check_clean
test ! -e "$SCRATCH/renv"
test "$APPTAINER_CACHEDIR" = "/job/native"
test "$XDG_DATA_HOME" = "/job/data"
test -d "$SCRATCH/.cache/singularity"
Rscript() {
    test "$1" = "a b"
    test "$RENV_PATHS_ROOT" = "$SCRATCH/renv/state"
    test "$RENV_PATHS_LIBRARY_ROOT" = "$SCRATCH/renv/library"
    test "$RENV_PATHS_SANDBOX" = "$SCRATCH/renv/sandbox"
    test "$RENV_PATHS_CACHE" = "$SCRATCH/renv/cache"
    test -d "$RENV_PATHS_CACHE"
    # Verify the environment inherited by children of native R.
    sh -eu -c '
        test "$R_PACKAGES_AUTO_RENV_PATHS_ROOT" = "$RENV_PATHS_ROOT"
        test "$R_PACKAGES_AUTO_RENV_PATHS_LIBRARY_ROOT" = "$RENV_PATHS_LIBRARY_ROOT"
        test "$R_PACKAGES_AUTO_RENV_PATHS_SANDBOX" = "$RENV_PATHS_SANDBOX"
        test "$R_PACKAGES_AUTO_RENV_PATHS_CACHE" = "$RENV_PATHS_CACHE"
    '
}
setupmjr_native_r Rscript "a b"
check_clean
if setupmjr_native_r apptainer; then exit 1; fi
if APPTAINER_CONTAINER=pinned.sif setupmjr_native_r Rscript "a b"; then exit 1; fi
export RENV_PATHS_CACHE="$SCRATCH/custom:/readonly" RENV_PATHS_ROOT=/job/root RENV_PATHS_SANDBOX=""
mkdir -p "$SCRATCH/.local/lib/R/library"
. "$HOME/.bashrc.d/hpc-scratch.sh"
R() {
    test "$RENV_PATHS_LIBRARY_ROOT" = "$SCRATCH/.local/lib/R/library"
    test "$RENV_PATHS_CACHE" = "$SCRATCH/custom:/readonly"
    test "$RENV_PATHS_ROOT" = /job/root
    test -z "$RENV_PATHS_SANDBOX"
    test "$R_PACKAGES_AUTO_RENV_PATHS_LIBRARY_ROOT" = "$RENV_PATHS_LIBRARY_ROOT"
    test -z "${R_PACKAGES_AUTO_RENV_PATHS_ROOT+x}${R_PACKAGES_AUTO_RENV_PATHS_SANDBOX+x}${R_PACKAGES_AUTO_RENV_PATHS_CACHE+x}"
}
setupmjr_native_r R
test ! -e "$SCRATCH/custom:"
test "$RENV_PATHS_CACHE" = "$SCRATCH/custom:/readonly"
test "$RENV_PATHS_ROOT" = /job/root
test -z "${RENV_PATHS_LIBRARY_ROOT+x}"
# A pre-existing value identical to the automatic path is still explicit.
export RENV_PATHS_ROOT="$SCRATCH/renv/state"
. "$HOME/.bashrc.d/hpc-scratch.sh"
Rscript() {
    test "$RENV_PATHS_ROOT" = "$SCRATCH/renv/state"
    test -z "${R_PACKAGES_AUTO_RENV_PATHS_ROOT+x}"
}
setupmjr_native_r Rscript
unset RENV_PATHS_ROOT
SCRATCH="$SCRATCH/broken"
. "$HOME/.bashrc.d/hpc-scratch.sh"
test ! -e "$SCRATCH"
mkdir "$SCRATCH"
touch "$SCRATCH/renv"
. "$HOME/.bashrc.d/hpc-scratch.sh"
if setupmjr_native_r R; then exit 1; fi
test -z "${RENV_PATHS_ROOT+x}"
echo survived
`)
			cmd.Env = []string{"HOME=" + home, "ENTRY=" + entry, "PATH=" + os.Getenv("PATH"), "SCRATCH=" + scratch, "APPTAINER_CACHEDIR=/job/native", "XDG_DATA_HOME=/job/data"}
			if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "cannot prepare scratch") || !strings.Contains(string(out), "survived") {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
	dst := filepath.Join(home, ".bashrc.d", "hpc-scratch.sh")
	if err := os.WriteFile(dst, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetupHPCScratch(); err == nil {
		t.Fatal("accepted local edits")
	}
	if data, err := os.ReadFile(dst); err != nil || string(data) != "local" {
		t.Fatal("lost local edits")
	}
}

func TestScratchMigrationOnlyTouchesManagedSnippets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shells")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := MigrateHPCScratch(); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(home); err != nil || len(files) != 0 {
		t.Fatalf("migration touched empty home: %v, %v", files, err)
	}
	dir := filepath.Join(home, ".bashrc.d")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "hpc-scratch.sh")
	if err := os.WriteFile(dst, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateHPCScratch(); err == nil {
		t.Fatal("migration accepted local edits")
	}
	link := filepath.Join(home, ".zshrc.d")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	if err := MigrateHPCScratch(); err == nil {
		t.Fatal("migration accepted linked startup directory")
	}
}
