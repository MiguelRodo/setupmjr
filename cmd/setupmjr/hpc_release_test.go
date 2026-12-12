package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
)

type utilityTransport func(*http.Request) (*http.Response, error)

func (f utilityTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHPCReleaseInstallation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux helpers")
	}
	home := filepath.Join(t.TempDir(), "test home")
	t.Setenv("HOME", home)
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	queue := filepath.Join(bin, "slurm-squeue")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(queue, "custom")
	old := netutil.Client
	defer func() { netutil.Client = old }()
	mode := "ok"
	netutil.Client = &http.Client{Transport: utilityTransport(func(r *http.Request) (*http.Response, error) {
		name := strings.Split(r.URL.Path, "/")[3]
		script := "#!/bin/sh\necho \"$0\"\n"
		body := script
		status := 200
		switch r.URL.String() {
		case "https://api.github.com/repos/MiguelRodo/" + name + "/releases/latest":
			body = fmt.Sprintf(`{"tag_name":"v1.2.3","assets":[{"name":"%s","digest":"sha256:%x"}]}`, name, sha256.Sum256([]byte(script)))
		case "https://github.com/MiguelRodo/slurm-utils/releases/download/v1.2.3/slurm-utils", "https://github.com/MiguelRodo/apptainer-utils/releases/download/v1.2.3/apptainer-utils":
			if mode == "bad digest" {
				body += "corruption"
			}
			if mode == "missing" {
				status = 404
			}
		default:
			t.Fatalf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if err := handleHPC([]string{"slurm"}); err == nil || !strings.Contains(err.Error(), queue) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if got, _ := os.ReadFile(queue); string(got) != "custom" {
		t.Fatal("overwrote custom file")
	}
	write(queue, "#!/usr/bin/env bash\n\nsqueue -u \"$USER\" \"$@\"\n")
	if err := handleInstall([]string{"--apptainer-utils", "--slurm-utils"}); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"slurm", "apptainer"} {
		if err := handleHPC([]string{tool}); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode = range []string{"bad digest", "missing"} {
		if err := handleInstall([]string{"--slurm-utils"}); err == nil {
			t.Fatalf("accepted %s", mode)
		}
		for _, cmd := range []string{"slurm-utils", "slurm-squeue", "slurm-sbatch", "slurm-sintx", "apptainer-utils", "apptainer-run", "apptainer-rscript", "apptainer-path", "apptainer-pull", "apptainer-exists"} {
			path := filepath.Join(bin, cmd)
			if got, err := exec.Command(path).Output(); err != nil || string(got) != path+"\n" {
				t.Fatalf("%s after %s: %q %v", cmd, mode, got, err)
			}
		}
	}

	mode = "ok"
	write(queue, "user edit")
	if err := handleHPC([]string{"slurm"}); err == nil || !strings.Contains(err.Error(), "modified executable") {
		t.Fatalf("expected conflict, got %v", err)
	}
	if got, _ := os.ReadFile(queue); string(got) != "user edit" {
		t.Fatal("overwrote customised release")
	}
}
