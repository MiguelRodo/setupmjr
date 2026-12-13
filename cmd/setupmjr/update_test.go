//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMixedUpdates(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	tool := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	tool("pj", `if [ "$1" = --help ]; then echo 'pj [prompt]'; else echo prompt-launched; fi`)
	tool("repos", `if [ "$1" = --help ]; then echo '  self-update'; else echo 'repos current=1 target=2 method=apt outcome=managed'; exit 1; fi`)
	self := tool("setupmjr", `if [ "$1" = --help ]; then echo 'setupmjr self-update [--check]'; else echo "setupmjr $1 outcome=current"; fi`)
	var out strings.Builder
	if err := updateInstalled(self, &out); err == nil {
		t.Fatal("expected partial failure")
	}
	for _, want := range []string{"method=apt outcome=managed", "pj current=? target=? method=unknown outcome=unsupported", "projects current=- target=- method=absent outcome=skipped", "setupmjr self-update outcome=current"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "prompt-launched") {
		t.Fatal(out.String())
	}
	tool("pj", `if [ "$1" = --help ]; then echo 'pj self-update'; else printf 'missing helper' >&2; exit 1; fi`)
	out.Reset()
	if err := updateInstalled(self, &out); err == nil || !strings.Contains(out.String(), "missing helper\npj current=? target=? method=unknown outcome=failed") || strings.Count(out.String(), "repos current=") != 1 {
		t.Fatalf("missing or duplicate outcomes: %v\n%s", err, out.String())
	}
}
