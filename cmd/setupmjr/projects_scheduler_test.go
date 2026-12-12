package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Expose only fixtures. No test may contact a live scheduler.
func fakeProjectsScheduler(t *testing.T, command, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX command fixtures")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, command), []byte("#!/bin/sh\nset -eu\nprintf '%s\\n' \"$*\" >> \"$HOME/calls\"\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
	return home
}

func schedulerFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestProjectsSystemdScheduler(t *testing.T) {
	home := fakeProjectsScheduler(t, "systemctl", `test "$1" = --user
if [ "$2" = disable ] && [ -f "$HOME/busy" ]; then exit 1; fi`)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "systemd", "user")
	timer := filepath.Join(dir, "setupmjr-projects.timer")
	unit := filepath.Join(dir, "setupmjr-projects.service")
	script := home + `/space $name %h "test"/run.sh`
	run := func(action string) error { return projectsUserScheduler("linux", action, script) }
	for _, op := range []string{"status", "unschedule", "schedule", "schedule", "status"} {
		if err := run(op); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(schedulerFile(t, timer), "OnCalendar=hourly") || !strings.Contains(schedulerFile(t, unit), `ExecStart=/bin/bash --noprofile --norc "`+home+`/space $$name %%h \"test\"/run.sh"`) {
		t.Fatal("missing hourly schedule or escaped command")
	}
	if err := os.WriteFile(filepath.Join(home, "busy"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("unschedule"); err == nil {
		t.Fatal("ignored failure to disable timer")
	}
	if err := os.Remove(filepath.Join(home, "busy")); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"unschedule", "unschedule"} {
		if err := run(op); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{timer, unit} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("%s still present", file)
		}
	}
	calls := schedulerFile(t, filepath.Join(home, "calls"))
	for _, want := range []string{"--user enable --now setupmjr-projects.timer", "--user show setupmjr-projects.timer", "--user disable --now setupmjr-projects.timer"} {
		if !strings.Contains(calls, want) {
			t.Fatalf("missing %q: %s", want, calls)
		}
	}
}

func TestProjectsSchedulerPreservesOtherFiles(t *testing.T) {
	home := fakeProjectsScheduler(t, "systemctl", "exit 1")
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "systemd", "user")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	timer := filepath.Join(dir, "setupmjr-projects.timer")
	if err := os.WriteFile(timer, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"schedule", "unschedule"} {
		if err := projectsUserScheduler("linux", op, home+"/run.sh"); err == nil {
			t.Fatal("foreign timer accepted")
		}
	}
	if schedulerFile(t, timer) != "unrelated" {
		t.Fatal("overwrote unrelated timer")
	}
	for _, file := range []string{filepath.Join(dir, "setupmjr-projects.service"), filepath.Join(home, "calls")} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("unexpected side effect %s", file)
		}
	}
	if err := os.Remove(timer); err != nil {
		t.Fatal(err)
	}
	if err := projectsUserScheduler("linux", "schedule", home+"/run.sh"); err == nil {
		t.Fatal("ignored registration failure")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("failed registration left jobs: %v, %v", entries, err)
	}
}

func TestProjectsLaunchdScheduler(t *testing.T) {
	home := fakeProjectsScheduler(t, "launchctl", `case "$1" in
 print) [ -f "$HOME/loaded" ] || { echo "Could not find service"; exit 113; }; echo 'state = waiting' ;;
 bootstrap) : > "$HOME/loaded" ;;
 bootout) : ;;
 *) exit 1 ;;
esac`)
	const label = "io.github.miguelrodo.setupmjr.projects"
	path := filepath.Join(home, "Library", "LaunchAgents", label+".plist")
	for _, op := range []string{"schedule", "schedule", "status", "unschedule", "unschedule"} {
		if err := projectsUserScheduler("darwin", op, home+"/a & b/run.sh"); err != nil {
			t.Fatal(err)
		}
		if op == "status" {
			plist := schedulerFile(t, path)
			if !strings.Contains(plist, "<integer>3600</integer>") || !strings.Contains(plist, "<string>"+home+"/a &amp; b/run.sh</string>") {
				t.Fatal(plist)
			}
		}
	}
	calls := schedulerFile(t, filepath.Join(home, "calls"))
	if strings.Count(calls, "bootstrap gui/") != 1 || strings.Count(calls, "bootout gui/") != 1 {
		t.Fatal(calls)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("plist still present")
	}
}

func TestProjectsWSLScheduler(t *testing.T) {
	home := fakeProjectsScheduler(t, "powershell.exe", `test "$1" = -NoProfile
test "$2" = -NonInteractive
test "$3" = -Command`)
	script := home + "/a '$(echo intercepted)/run.sh"
	if err := projectsWindowsTask("schedule", script, "Test Linux", "alice", home); err != nil {
		t.Fatal(err)
	}
	calls := schedulerFile(t, filepath.Join(home, "calls"))
	args := `-d "Test Linux" -u "alice" --cd "` + home + `" --exec /bin/bash --noprofile --norc "` + script + `"`
	for _, want := range []string{base64.StdEncoding.EncodeToString([]byte(args)), "-MultipleInstances IgnoreNew", "-RepetitionInterval (New-TimeSpan -Hours 1)", "-LogonType Interactive", "-RunLevel Limited"} {
		if !strings.Contains(calls, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(calls, script) || strings.Contains(calls, "-Force") {
		t.Fatal("unsafe scheduled task command")
	}
	if err := projectsWindowsTask("schedule", script+"\"", "Test Linux", "alice", home); err == nil {
		t.Fatal("accepted quote in WSL path")
	}
}
