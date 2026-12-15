package r

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
)

func InstallRenv3() error {
	rscript, err := exec.LookPath("Rscript")
	if err != nil {
		return err
	}
	release, err := netutil.LatestStableRelease("MiguelRodo/renvvv")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "setupmjr-renv3-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	archive := fmt.Sprintf("renv3-%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	data, err := release.VerifiedArchive("renv3", archive, dir)
	if err != nil {
		return err
	}
	if err := stageRenv3(data, release.Tag[1:], dir); err != nil {
		return err
	}
	cmd := exec.Command(rscript, "--vanilla", filepath.Join(dir, "install.R"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func stageRenv3(data []byte, version, dir string) error {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	files := map[string]os.FileMode{
		"renv3" + suffix:                0700,
		"renvvv" + suffix:               0700,
		"install.R":                     0600,
		"renvvv_" + version + ".tar.gz": 0600,
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		mode, ok := files[h.Name]
		if !ok || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > 64<<20 {
			return fmt.Errorf("invalid renv3 archive entry %q", h.Name)
		}
		delete(files, h.Name)
		body, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, h.Name), body, mode); err != nil {
			return err
		}
	}
	for name := range files {
		return fmt.Errorf("renv3 archive missing %s", name)
	}
	return nil
}
