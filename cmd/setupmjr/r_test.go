package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRSetup(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	t.Setenv("ARF_CONFIG", "")
	if err := os.Unsetenv("ARF_CONFIG"); err != nil {
		t.Fatal(err)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	arf := filepath.Join(dir, "arf", "arf.toml")
	lint := filepath.Join(home, ".lintr")
	radian := filepath.Join(home, ".radian_profile")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v", path, got, err)
		}
	}
	absent := func(path string) {
		t.Helper()
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s: %v", path, err)
		}
	}
	const rules = "linters: linters_with_defaults(\n    object_length_linter = NULL,\n    object_name_linter = NULL)\n"
	write(radian, "personal")
	for _, flag := range []string{"--not-arf", "--not-radian"} {
		if err := handleR([]string{flag, "--not-lintr"}); err != nil {
			t.Fatal(err)
		}
		absent(arf)
		absent(lint)
	}
	for range 2 {
		if err := handleR(nil); err != nil {
			t.Fatal(err)
		}
		check(arf, "[editor]\nauto_match = false\n")
		check(lint, rules)
	}
	if err := os.Remove(lint); err != nil {
		t.Fatal(err)
	}
	if err := handleR([]string{"--lintr=false"}); err != nil {
		t.Fatal(err)
	}
	absent(lint)
	write(arf, "[editor]\nauto_match = true\n")
	if err := handleHPC([]string{"r"}); err != nil {
		t.Fatal(err)
	}
	check(lint, rules)
	write(lint, "linters: list()\n")
	if err := handleR([]string{"--lintr"}); err != nil {
		t.Fatal(err)
	}
	check(arf, "[editor]\nauto_match = true\n")
	check(lint, "linters: list()\n")
	check(radian, "personal")
	custom := filepath.Join(home, "other folder", "console.toml")
	t.Setenv("ARF_CONFIG", custom)
	if err := handleR([]string{"--lintr", "--not-lintr"}); err == nil {
		t.Fatal("accepted conflicting flags")
	}
	absent(custom)
	if err := handleR(nil); err != nil {
		t.Fatal(err)
	}
	check(custom, "[editor]\nauto_match = false\n")
	if runtime.GOOS != "windows" {
		link := filepath.Join(home, "link")
		if err := os.Symlink(arf, link); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ARF_CONFIG", link)
		if err := handleR(nil); err == nil {
			t.Fatal("followed a symlink")
		}
		check(arf, "[editor]\nauto_match = true\n")
	}
}
