package repo

import (
	"archive/tar"
	"archive/zip"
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

func releaseArchive(t *testing.T, binary string) []byte {
	t.Helper()
	var buf bytes.Buffer
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if strings.HasSuffix(binary, ".exe") {
		zw := zip.NewWriter(&buf)
		file, err := zw.Create(binary)
		check(err)
		_, err = file.Write([]byte("fixture"))
		check(err)
		check(zw.Close())
	} else {
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		check(tw.WriteHeader(&tar.Header{Name: binary, Mode: 0755, Size: 7}))
		_, err := tw.Write([]byte("fixture"))
		check(err)
		check(tw.Close())
		check(gz.Close())
	}
	return buf.Bytes()
}

func TestReleaseExecutable(t *testing.T) {
	for _, binary := range []string{"projects", "projects.exe"} {
		got, err := readExecutable(releaseArchive(t, binary), binary)
		if err != nil || string(got) != "fixture" {
			t.Fatalf("%s: %q, %v", binary, got, err)
		}
		if _, err := readExecutable(releaseArchive(t, "other/"+binary), binary); err == nil {
			t.Fatal("accepted an unexpected archive path")
		}
	}
}

func TestInstallCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	old := netutil.Client
	defer func() { netutil.Client = old }()
	for _, tool := range []struct {
		repo, name string
		install    func() error
	}{
		{"github-projects-skill", "projects", InstallProjects}, {"repos", "repos", SetupRepoInstallRepos},
	} {
		binary, ext := tool.name, "tar.gz"
		if runtime.GOOS == "windows" {
			binary += ".exe"
			ext = "zip"
		}
		archive := releaseArchive(t, binary)
		asset := fmt.Sprintf("%s_1.2.3_%s_%s.%s", tool.name, runtime.GOOS, runtime.GOARCH, ext)
		immutable := false
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256(archive))
		netutil.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var body io.Reader
			switch r.URL.String() {
			case "https://api.github.com/repos/MiguelRodo/" + tool.repo + "/releases/latest":
				body = strings.NewReader(fmt.Sprintf(`{"tag_name":"v1.2.3","immutable":%t,"assets":[{"state":"uploaded","name":"%s","digest":"%s"}]}`, immutable, asset, digest))
			case "https://github.com/MiguelRodo/" + tool.repo + "/releases/download/v1.2.3/" + asset:
				body = bytes.NewReader(archive)
			default:
				t.Fatalf("unexpected request %s", r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
		})}
		dest := filepath.Join(home, ".local", "bin", binary)
		if runtime.GOOS != "windows" {
			immutable = true
			if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "gh"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := tool.install(); err == nil || !strings.Contains(err.Error(), "attestation") {
				t.Fatalf("expected failed attestation, got %v", err)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("unverified archive installed")
			}
			immutable = false
		}
		bin := filepath.Dir(dest)
		if err := os.MkdirAll(bin, 0700); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(bin, "."+tool.name+"-self-update")
		if err := os.Mkdir(backup, 0700); err != nil {
			t.Fatal(err)
		}
		if err := tool.install(); err == nil || !strings.Contains(err.Error(), "update data") {
			t.Fatalf("expected backup refusal: %v", err)
		}
		if err := os.Remove(backup); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			local := filepath.Dir(bin)
			if err := os.Chmod(local, 0555); err != nil {
				t.Fatal(err)
			}
			err := tool.install()
			if restore := os.Chmod(local, 0700); restore != nil {
				t.Fatal(restore)
			}
			if err == nil || !strings.Contains(err.Error(), "unsafe") {
				t.Fatalf("expected read-only parent refusal: %v", err)
			}
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("installed despite incompatible destination")
		}
		for range 2 {
			if err := tool.install(); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(dest); err != nil || string(got) != "fixture" {
				t.Fatalf("%s: %q, %v", dest, got, err)
			}
		}
		if err := os.WriteFile(dest, []byte("user tool"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := tool.install(); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Fatalf("expected a name conflict, got %v", err)
		}
		archive = append(archive, 1)
		if err := tool.install(); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
			t.Fatalf("expected a digest error, got %v", err)
		}
		if got, err := os.ReadFile(dest); err != nil || string(got) != "user tool" {
			t.Fatalf("unexpected overwrite of %s", dest)
		}
	}
}
