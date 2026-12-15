package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
)

// Run the test executable as a stand-in for Rscript on all three platforms.
func TestMain(m *testing.M) {
	if marker := os.Getenv("SETUPMJR_TEST_RSCRIPT_MARKER"); marker != "" {
		if len(os.Args) != 3 || os.Args[1] != "--vanilla" || filepath.Base(os.Args[2]) != "install.R" {
			os.Exit(1)
		}
		dir := filepath.Dir(os.Args[2])
		suffix := filepath.Ext(os.Args[0])
		for _, name := range []string{"renv3" + suffix, "renvvv" + suffix, "renvvv_0.14.0.tar.gz", "install.R"} {
			if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != "x" {
				os.Exit(1)
			}
		}
		if err := os.WriteFile(marker, []byte(dir), 0600); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestRenv3Install(t *testing.T) {
	home := t.TempDir()
	t.Chdir(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TMPDIR", home)
	t.Setenv("PATH", home)
	t.Setenv("ARF_CONFIG", filepath.Join(home, "arf.toml"))
	marker := filepath.Join(home, "ran")
	t.Setenv("SETUPMJR_TEST_RSCRIPT_MARKER", marker)
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "Rscript"+suffix), bin, 0700); err != nil {
		t.Fatal(err)
	}
	asset := "renv3-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	requests := 0
	var archive bytes.Buffer
	var digest [32]byte
	old := netutil.Client
	defer func() { netutil.Client = old }()
	netutil.Client = &http.Client{Transport: utilityTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		body := archive.String()
		switch req.URL.String() {
		case "https://api.github.com/repos/MiguelRodo/renvvv/releases/latest":
			body = fmt.Sprintf(`{"tag_name":"v0.14.0","assets":[{"name":"%s","state":"uploaded","digest":"sha256:%x"}]}`, asset, digest)
		case "https://github.com/MiguelRodo/renvvv/releases/download/v0.14.0/" + asset:
		default:
			return nil, fmt.Errorf("unexpected request %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	for _, args := range [][]string{
		{"--renv3", "false", "--not-arf", "--not-lintr"},
		{"--renv3", "extra"},
		{"extra", "--renv3"},
	} {
		if err := handleR(args); err == nil || !strings.Contains(err.Error(), "unexpected argument") || requests != 0 {
			t.Fatalf("expected argument rejection before download for %q, got %v and %d requests", args, err, requests)
		}
	}

	for _, extra := range []string{"../escape", "install.R", "corrupt", ""} {
		archive.Reset()
		gz := gzip.NewWriter(&archive)
		tw := tar.NewWriter(gz)
		for _, name := range []string{"renv3" + suffix, "renvvv" + suffix, "renvvv_0.14.0.tar.gz", "install.R", extra} {
			if name == "" || name == "corrupt" {
				continue
			}
			if err := tw.WriteHeader(&tar.Header{Name: name, Size: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		digest = sha256.Sum256(archive.Bytes())
		if extra == "corrupt" {
			digest[0] ^= 1
		}
		err := handleHPC([]string{"r", "--renv3", "--not-lintr", "--not-arf"})
		if extra != "" {
			if _, statErr := os.Stat(marker); err == nil || !os.IsNotExist(statErr) {
				t.Fatalf("expected rejection before running Rscript for %q, got %v", extra, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.ReadFile(marker)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(string(dir)); !os.IsNotExist(err) {
			t.Fatalf("remaining stage %q: %v", dir, err)
		}
	}

	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := handleInstall([]string{"--renv3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		filepath.Join(home, "arf.toml"), filepath.Join(home, ".lintr"),
		".Rprofile", filepath.Join("scripts", "r", "switch_r.R"),
	} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("unexpected R setup for %s: %v", name, err)
		}
	}

	t.Setenv("PATH", t.TempDir())
	requests = 0
	err = handleInstall([]string{"--apptainermjr", "--renv3"})
	if err == nil || !strings.Contains(err.Error(), "install renv3:") || requests != 0 {
		t.Fatalf("expected missing Rscript to stop before Apptainer, got %v and %d requests", err, requests)
	}
}
