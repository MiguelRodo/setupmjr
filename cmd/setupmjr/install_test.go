package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestHandleInstallDispatchesAllTargetsInOrder(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	originalInstallRepos := installRepos
	originalRunner := runExternalCommand
	originalStdout := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	defer func() {
		installRepos = originalInstallRepos
		runExternalCommand = originalRunner
		os.Stdout = originalStdout
		read.Close()
		write.Close()
	}()

	var calls []string
	installRepos = func() error {
		calls = append(calls, "repos")
		fmt.Println("starting repos")
		return nil
	}
	runExternalCommand = func(name string, args ...string) error {
		switch name {
		case "gh":
			calls = append(calls, "gh-skill")
			fmt.Println("starting gh-skill")
			want := []string{
				"skill", "install",
				"MiguelRodo/github-projects-skill", "github-projects",
				"--agent", "universal",
				"--scope", "user",
				"--force",
				"--pin", "main",
			}
			if !reflect.DeepEqual(args, want) {
				t.Fatalf("gh args = %#v, want %#v", args, want)
			}
		case "git":
			calls = append(calls, "pj-clone")
			fmt.Println("starting pj-clone")
			joined := strings.Join(args, " ")
			if !strings.Contains(joined, "https://github.com/MiguelRodo/pj.git") || !strings.Contains(joined, "--branch v0") {
				t.Fatalf("pj clone did not preserve canonical v0 release semantics: %q", joined)
			}
		case "bash":
			calls = append(calls, "pj-install")
			fmt.Println("starting pj-install")
		default:
			t.Fatalf("unexpected command %q", name)
		}
		return nil
	}

	if err := handleInstall([]string{"--pj", "--repos", "--gh-skill"}); err != nil {
		t.Fatalf("handleInstall failed: %v", err)
	}
	write.Close()
	os.Stdout = originalStdout
	output, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	text := string(output)
	for _, pair := range [][2]string{
		{"repos: installing latest release", "starting repos"},
		{"github-projects skill: installing with gh skill", "starting gh-skill"},
		{"pj: cloning MiguelRodo/pj", "starting pj-clone"},
		{"pj: cloning release", "starting pj-clone"},
		{"pj: running installer", "starting pj-install"},
	} {
		stage, start := strings.Index(text, pair[0]), strings.Index(text, pair[1])
		if stage < 0 || start < 0 || stage > start {
			t.Fatalf("missing or late stage %q before %q in %q", pair[0], pair[1], text)
		}
	}

	want := []string{"repos", "gh-skill", "pj-clone", "pj-install"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestFlagInstallReportsSlowStages(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	oldRunner, oldStdout, oldHeartbeat := runExternalCommand, os.Stdout, installHeartbeat
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, installHeartbeat = write, 5*time.Millisecond
	defer func() {
		runExternalCommand, os.Stdout, installHeartbeat = oldRunner, oldStdout, oldHeartbeat
		read.Close()
		write.Close()
	}()

	lines := make(chan string, 1)
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		scanner := bufio.NewScanner(read)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), ": still ") {
				select {
				case lines <- scanner.Text():
				default:
				}
			}
		}
	}()
	runExternalCommand = func(name string, args ...string) error {
		var want string
		switch name {
		case "gh":
			want = "github-projects skill: still installing with gh skill"
		case "git":
			want = "pj: still cloning release"
		case "bash":
			want = "pj: still running installer"
		default:
			return fmt.Errorf("unexpected command %s", name)
		}
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case line := <-lines:
				if strings.Contains(line, want) {
					return nil
				}
			case <-timer.C:
				return fmt.Errorf("timed out waiting for %s heartbeat", name)
			}
		}
	}

	err = handleInstall([]string{"--gh-skill", "--pj"})
	write.Close()
	<-scanned
	if err != nil {
		t.Fatal(err)
	}
}

func TestHandleInstallStopsOnFirstError(t *testing.T) {
	originalInstallRepos := installRepos
	originalRunner := runExternalCommand
	defer func() {
		installRepos = originalInstallRepos
		runExternalCommand = originalRunner
	}()

	wantErr := errors.New("repos failed")
	installRepos = func() error { return wantErr }
	calledExternal := false
	runExternalCommand = func(string, ...string) error {
		calledExternal = true
		return nil
	}

	err := handleInstall([]string{"--repos", "--pj", "--gh-skill"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want wrapped %v", err, wantErr)
	}
	if calledExternal {
		t.Fatal("later installers ran after repos failed")
	}
}

func TestHandleInstallRequiresTargetAndRejectsPositionals(t *testing.T) {
	if err := handleInstall(nil); err == nil {
		t.Fatal("install without a target unexpectedly succeeded")
	}
	if err := handleInstall([]string{"repos"}); err == nil {
		t.Fatal("install positional target unexpectedly succeeded")
	}
	if err := handleInstall([]string{"--PJ"}); err == nil {
		t.Fatal("upper-case install flag unexpectedly succeeded")
	}
}

func TestRepoInstallReposIsRemoved(t *testing.T) {
	if err := handleRepo([]string{"install", "repos"}); err == nil {
		t.Fatal("repo install repos unexpectedly succeeded")
	}
}

func TestInstallProjectsBundle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX command fixtures")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	oldProjects, oldRunner := installProjects, runExternalCommand
	defer func() { installProjects, runExternalCommand = oldProjects, oldRunner }()
	var calls []string
	installProjects = func() error { calls = append(calls, "projects"); return nil }
	runExternalCommand = func(name string, args ...string) error {
		calls = append(calls, name)
		return nil
	}
	if err := handleInstall([]string{"--projects-cli"}); err != nil || strings.Join(calls, ",") != "projects" {
		t.Fatalf("standalone CLI called %v: %v", calls, err)
	}
	calls = nil
	for _, name := range []string{"git", "bash", "gh"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := handleInstall([]string{"projects"}); err == nil || !strings.Contains(err.Error(), "--projects-cli") || len(calls) > 0 {
		t.Fatalf("old gh preflight: %v, %v", err, calls)
	}
	if err := os.WriteFile(filepath.Join(home, "gh"), []byte("#!/bin/sh\n[ \"$*\" = 'skill install --help' ]\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := handleInstall([]string{"projects"}); err != nil || strings.Join(calls, ",") != "projects,gh,git,bash" {
		t.Fatalf("new bundle: %v, %v", err, calls)
	}
	skill := filepath.Join(home, ".agents", "skills", "github-projects")
	if err := os.MkdirAll(skill, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("local"), 0644); err != nil {
		t.Fatal(err)
	}
	calls = nil
	if err := handleInstall([]string{"projects"}); err != nil || strings.Join(calls, ",") != "projects,git,bash" {
		t.Fatalf("existing user skill: %v, %v", err, calls)
	}
}

func TestPonytailSkill(t *testing.T) {
	project, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := runExternalCommand("git", "init", "-q", project); err != nil {
		t.Fatal(err)
	}
	const upstream = "---\nname: ponytail\nmetadata:\n  source: github\n---\n# Ponytail\n"
	var paths []string
	for _, root := range []string{project, home} {
		dir := filepath.Join(root, ".agents", "skills", "ponytail")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "SKILL.md")
		if err := os.WriteFile(path, []byte(upstream), 0644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	t.Chdir(filepath.Dir(paths[0]))
	original := runExternalCommand
	defer func() { runExternalCommand = original }()
	var calls []string
	failure := errors.New("gh failed")
	runExternalCommand = func(name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if len(calls) == 2 {
			return failure
		}
		return nil
	}
	for _, args := range [][]string{nil, {"other"}, {"ponytail", "extra"}, {"ponytail", "--unknown"}} {
		if handleSkill(args) == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if err := handleSkill([]string{"ponytail"}); err != nil {
		t.Fatal(err)
	}
	if err := handleSkill([]string{"ponytail", "--user"}); !errors.Is(err, failure) {
		t.Fatalf("expected gh failure, got %v", err)
	}
	if got, err := os.ReadFile(paths[1]); err != nil || string(got) != upstream {
		t.Fatalf("failed install changed user skill: %q, %v", got, err)
	}
	for i, args := range [][]string{{"ponytail"}, {"ponytail", "--user"}} {
		if err := handleSkill(args); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(paths[i])
		if err != nil || string(got) != upstream+"\n\n"+ponytailGuidance+"\n" {
			t.Fatalf("unexpected skill: %q, %v", got, err)
		}
	}
	const prefix = "gh skill install DietrichGebert/ponytail ponytail --agent universal --scope "
	if !reflect.DeepEqual(calls, []string{prefix + "project --force", prefix + "user --force", prefix + "project --force", prefix + "user --force"}) {
		t.Fatalf("unexpected calls: %v", calls)
	}
}

func TestInstallRejectsOtherCopiesBeforeCloningOrDownloading(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	bin := filepath.Join(home, ".local", "bin")
	managed := filepath.Join(home, "scoop", "shims")
	for _, dir := range []string{bin, managed} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+managed)
	original := runExternalCommand
	t.Cleanup(func() { runExternalCommand = original })
	runExternalCommand = func(string, ...string) error { t.Fatal("invoked an external installer"); return nil }
	for name, flag := range map[string]string{"repos": "--repos", "projects": "--projects-cli", "pj": "--pj"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(managed, name), []byte("managed"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := handleInstall([]string{flag}); err == nil || !strings.Contains(err.Error(), "scoop update") {
			t.Fatalf("%s: %v", flag, err)
		}
		if _, err := os.Stat(filepath.Join(bin, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected shadow copy: %s", name)
		}
	}
	// A standalone executable earlier on PATH must not mask a second installation.
	repos := "repos"
	if runtime.GOOS == "windows" {
		repos += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, repos), []byte("standalone"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := handleInstall([]string{"--repos"}); err == nil || !strings.Contains(err.Error(), "scoop update") {
		t.Fatal(err)
	}
}
