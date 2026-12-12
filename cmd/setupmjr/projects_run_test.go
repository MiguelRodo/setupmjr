//go:build linux || darwin

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectsRunner(t *testing.T) {
	home := filepath.Join(t.TempDir(), "user's workspace")
	bin := filepath.Join(home, "bin")
	scripts := filepath.Join(home, ".agents/skills/github-projects/scripts")
	base := filepath.Join(home, ".local/share/pj-scheduled")
	cli := filepath.Join(bin, "setupmjr")
	for _, dir := range []string{bin, scripts, filepath.Join(home, "planning/issues_miguel")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("go", "build", "-o", cli, ".").CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"systemctl", "launchctl"} {
		write(filepath.Join(bin, name), "#!/bin/sh\nif test \"$1\" = print; then echo 'Could not find service';exit 1;fi\necho called >> \"$HOME/scheduler\"\n")
	}
	write(filepath.Join(bin, "git"), `#!/bin/sh
case "$3" in
 remote) echo https://github.com/MiguelRodo/issues ;;
 status) test ! -e "$HOME/dirty" || echo dirty ;;
 rev-parse) echo abc ;;
 *) exit 1 ;;
esac`)
	write(filepath.Join(bin, "gh"), `#!/bin/sh
test -z "$GH_TOKEN$GITHUB_TOKEN" || exit 5
case "$1 $2" in
 "auth status") echo '{"hosts":{"github.com":[{"state":"success","login":"MiguelRodo","scopes":"project, read:org"}]}}' ;;
 "api graphql") echo '{"data":{"viewer":{"login":"MiguelRodo"},"repository":{"nameWithOwner":"MiguelRodo/issues","isPrivate":true,"hasIssuesEnabled":true,"viewerPermission":"WRITE"},"projects":{"p40":{"viewerCanUpdate":true}}}}' ;;
 "api repos/MiguelRodo/issues/git/trees/main") echo abc ;;
 *) exit 1 ;;
esac`)
	write(filepath.Join(bin, "projects"), `#!/bin/sh
echo '{"mode":"dispatcher","repository":"MiguelRodo/issues","routes":[{"number":40,"project":{"owner":"MiguelRodo","ownerType":"user"}}]}'`)
	write(filepath.Join(scripts, "queue-preflight.sh"), `case "$1" in
 --capabilities) echo github-projects/queue-unattended-discovery/v1 ;;
 --unattended) printf 'status\tready\n' ;;
 *) exit 1 ;;
esac`)
	write(filepath.Join(scripts, "queue-execute.py"), `print("github-projects/queue-unattended/v1")`)
	write(filepath.Join(bin, "pj"), `#!/bin/sh
if test "$1" = --help; then echo 'never'; exit 0; fi
test "$*" = '-i --repo MiguelRodo/issues --agent never' || exit 4
test -f "$HOME/.local/share/pj-scheduled/review-required" || exit 3
echo called >> "$HOME/writes"
if test -e "$HOME/fail"; then echo 'synthetic-failure-detail' >&2; exit 1;fi
echo 'pj: unattended queue: 0 succeeded, 1 skipped, 0 blocked/failed.'`)
	run := func(ok bool, program string, args ...string) {
		t.Helper()
		cmd := exec.Command(program, args...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":" + os.Getenv("PATH"), "GH_TOKEN=ignored", "GITHUB_TOKEN=ignored"}
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%s %v: %v %s", program, args, err, out)
		}
	}
	absent := func(name string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s: %v", name, err)
		}
	}
	run(true, cli, "projects", "schedule", "--check")
	absent("scheduler")
	run(true, cli, "projects", "schedule")
	runner := filepath.Join(base, "run.sh")
	run(true, runner, "--check")
	write(filepath.Join(home, "dirty"), "")
	run(false, runner)
	if err := os.Remove(filepath.Join(home, "dirty")); err != nil {
		t.Fatal(err)
	}
	lock, err := queueLock(base)
	if err != nil {
		t.Fatal(err)
	}
	run(false, runner)
	lock.Close()
	absent("writes")
	run(true, runner)
	write(filepath.Join(home, "fail"), "")
	run(false, runner)
	run(false, runner)
	if schedulerFile(t, filepath.Join(home, "writes")) != "called\ncalled\n" {
		t.Fatal("unexpected retry")
	}
	guard := strings.Fields(schedulerFile(t, filepath.Join(base, "review-required")))
	receipt := filepath.Join(base, "log", guard[1])
	if schedulerFile(t, receipt) != "synthetic-failure-detail\n" {
		t.Fatal("missing diagnostics")
	}
	if info, err := os.Stat(receipt); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("receipt permissions")
	}
	if strings.Contains(schedulerFile(t, filepath.Join(base, "log/history")), "synthetic-failure-detail") {
		t.Fatal("exposed diagnostics")
	}
	run(true, cli, "projects", "unschedule")
}

func TestQueueTimeout(t *testing.T) {
	if err := runQueue(exec.Command("/bin/sh", "-c", "sleep 10 & wait"), 50*time.Millisecond, io.Discard); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
