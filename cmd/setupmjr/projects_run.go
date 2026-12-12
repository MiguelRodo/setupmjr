//go:build linux || darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const projectsHeader = "#!/bin/bash\n# Managed by setupmjr projects schedule\n"

func queueLock(base string) (*os.File, error) {
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("expected a private directory at %s", base)
	}
	f, err := os.OpenFile(filepath.Join(base, "run.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock projects runner: %w", err)
	}
	return f, nil
}

// Kill the whole process group on timeout, including pj's Python and gh children.
func runQueue(cmd *exec.Cmd, limit time.Duration, log io.Writer) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return context.DeadlineExceeded
	}
}

func projectsSchedule(base, workspace string, check bool) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	scripts := filepath.Join(home, ".agents", "skills", "github-projects", "scripts")
	env := []string{"HOME=" + home, "PJ_WORKSPACE=" + workspace, "GH_HOST=github.com", "GH_PROMPT_DISABLED=1", "GIT_TERMINAL_PROMPT=0", "GH_NO_UPDATE_NOTIFIER=1", "PYTHONNOUSERSITE=1", "PYTHONDONTWRITEBYTECODE=1",
		"PJ_QUEUE_PREFLIGHT_SCRIPT=" + filepath.Join(scripts, "queue-preflight.sh"),
		"PJ_QUEUE_EXECUTE_SCRIPT=" + filepath.Join(scripts, "queue-execute.py")}
	dirs := []string{}
	for _, bin := range []string{"pj", "projects", "gh", "bash", "python3", "git"} {
		path, err := exec.LookPath(bin)
		if err != nil {
			return err
		}
		if !filepath.IsAbs(path) {
			return fmt.Errorf("expected absolute path for %s", bin)
		}
		switch bin {
		case "pj":
			env = append(env, "PJ_BIN="+path)
		case "projects":
			env = append(env, "PROJECTS_BIN="+path)
		case "gh":
			env = append(env, "PROJECTS_GH_BIN="+path)
		}
		dirs = append(dirs, filepath.Dir(path))
	}
	env = append(env, "PATH="+strings.Join(dirs, ":")+":/usr/bin:/bin")
	lock, err := queueLock(base)
	if err != nil {
		return err
	}
	defer lock.Close()
	probe := exec.Command(self, "projects", "_preflight")
	probe.Env = env
	probe.Dir = home
	if err := runQueue(probe, 4*time.Minute, os.Stderr); err != nil {
		return fmt.Errorf("projects preflight: %w", err)
	}
	if check {
		return nil
	}
	if err := queueReviewed(base); err != nil {
		return err
	}
	digest, err := projectsDigest(env)
	if err != nil {
		return err
	}
	var script strings.Builder
	script.WriteString(projectsHeader + "set -eu\numask 077\nexec /usr/bin/env -i")
	for _, value := range append(env, self, "projects", "_scheduled", digest) {
		fmt.Fprintf(&script, " '%s'", strings.ReplaceAll(value, "'", "'\\''"))
	}
	script.WriteString(" \"$@\"\n")
	path := filepath.Join(base, "run.sh")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("preserving non-regular %s", path)
	}
	old, readErr := os.ReadFile(path)
	if readErr == nil && !strings.HasPrefix(string(old), projectsHeader) {
		return fmt.Errorf("preserving unmanaged %s, move it aside before migrating", path)
	}
	if readErr != nil && !os.IsNotExist(readErr) {
		return readErr
	}
	if err := writeQueueFile(path, script.String(), 0700); err != nil {
		return err
	}
	if err := projectsScheduler("schedule", path); err != nil {
		if readErr == nil {
			return errors.Join(err, writeQueueFile(path, string(old), 0700))
		}
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func writeQueueFile(path, body string, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pj-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(body)
	if err = errors.Join(err, f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func queueReviewed(base string) error {
	_, err := os.Lstat(filepath.Join(base, "review-required"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.New("previous queue attempt requires review, inspect private receipts before resuming")
}

func projectsScheduled(base, digest string, check bool) error {
	lock, err := queueLock(base)
	if err != nil {
		return err
	}
	defer lock.Close()
	log := filepath.Join(base, "log")
	if err := os.MkdirAll(log, 0700); err != nil {
		return err
	}
	report := func(msg string) error {
		line := time.Now().Format(time.RFC3339) + " " + msg + "\n"
		f, err := os.OpenFile(filepath.Join(log, "history"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(line)
		return errors.Join(err, f.Close(), writeQueueFile(filepath.Join(log, "latest"), line, 0600))
	}
	if !check {
		if err := queueReviewed(base); err != nil {
			return errors.Join(err, report("BLOCKED: "+err.Error()))
		}
	}
	got, err := projectsDigest(os.Environ())
	if err != nil || got != digest {
		return errors.Join(errors.New("review helper changes and repeat projects schedule"), report("BLOCKED: tools or helper changed"))
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := report("STARTED"); err != nil {
		return err
	}
	file, err := os.CreateTemp(log, "receipt-*")
	if err != nil {
		return err
	}
	defer file.Close()
	fail := func(stage string, err error) error {
		msg := fmt.Sprintf("%s: %v, see %s", stage, err, filepath.Base(file.Name()))
		return errors.Join(errors.New(msg), report("BLOCKED: "+msg))
	}
	if err := runQueue(exec.Command(self, "projects", "_preflight"), 4*time.Minute, file); err != nil {
		return fail("read-only preflight", err)
	}
	if check {
		os.Remove(file.Name())
		return report("READY read-only preflight passed")
	}
	// Tools may have been updated while GitHub discovery was in progress.
	if now, err := projectsDigest(os.Environ()); err != nil || now != digest {
		return fail("preflight", errors.New("tools changed during discovery"))
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return err
	}
	summary, err := queueAttempt(base, file)
	if err != nil {
		return fail("review required", err)
	}
	if err := report(summary); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(base, "review-required")); err != nil {
		return err
	}
	return os.Remove(file.Name())
}

func queueAttempt(base string, file *os.File) (string, error) {
	guard := filepath.Join(base, "review-required")
	f, err := os.OpenFile(guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintln(f, time.Now().Format(time.RFC3339), filepath.Base(file.Name()))
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	cmd := exec.Command(os.Getenv("PJ_BIN"), "-i", "--repo", projectsRepo, "--agent", "never")
	if err := runQueue(cmd, 20*time.Minute, file); err != nil {
		return "", err
	}
	data, err := os.ReadFile(file.Name())
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "OK queue empty", nil
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	summary := lines[len(lines)-1]
	if !regexp.MustCompile(`^pj: unattended queue: [0-9]+ succeeded, [0-9]+ skipped, 0 blocked/failed\.$`).MatchString(summary) {
		return "", errors.New("unrecognized pj receipt")
	}
	return summary, nil
}
