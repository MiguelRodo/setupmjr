package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const projectsRepo = "MiguelRodo/issues"
const projectsAccount = "MiguelRodo"
const projectsUsage = `setupmjr projects auth                Verify gh and prepare the planning checkout
setupmjr projects schedule --check    Check access and queue discovery without writes to GitHub
setupmjr projects schedule            Register hourly pj --agent never for MiguelRodo/issues
setupmjr projects status              Show local scheduler and last run
setupmjr projects unschedule          Remove the hourly trigger and keep diagnostics`

func handleProjects(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(projectsUsage)
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	workspace := os.Getenv("PJ_WORKSPACE")
	if workspace == "" {
		workspace = filepath.Join(home, "planning")
	}
	if !filepath.IsAbs(workspace) {
		return fmt.Errorf("PJ_WORKSPACE must be absolute")
	}
	checkout := filepath.Join(workspace, "issues_miguel")
	base := filepath.Join(home, ".local", "share", "pj-scheduled")
	script := filepath.Join(base, "run.sh")
	if len(args) == 2 && args[0] == "schedule" && args[1] == "--check" {
		return projectsSchedule(base, workspace, true)
	}
	if (len(args) == 2 || len(args) == 3 && args[2] == "--check") && args[0] == "_scheduled" {
		return projectsScheduled(base, args[1], len(args) == 3)
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: %s", projectsUsage)
	}
	switch args[0] {
	case "auth":
		gh, err := exec.LookPath("gh")
		if err != nil {
			return err
		}
		if _, err := os.Lstat(checkout); os.IsNotExist(err) {
			if err := projectsAccess(gh, projectsAccount, projectsRepo, "", true); err != nil {
				return err
			}
			// Scope Git credentials to this clone, even on machines without a Git helper.
			clone := projectsCommand("git", "-c", "credential.helper=", "-c", "credential.https://github.com.helper=!gh auth git-credential", "clone", "--single-branch", "--branch", "main", "https://github.com/"+projectsRepo+".git", checkout)
			clone.Env = append(clone.Env, "GIT_TERMINAL_PROMPT=0")
			clone.Stderr = os.Stderr
			if err := clone.Run(); err != nil {
				return fmt.Errorf("clone planning checkout: %w", err)
			}
		}
		if err := projectsAccess(gh, projectsAccount, projectsRepo, checkout, true); err != nil {
			return err
		}
		fmt.Println("Verified the GitHub account, private issue repository and dispatcher Projects.")
		return nil
	case "status":
		for _, name := range []string{"log/latest", "review-required"} {
			data, err := os.ReadFile(filepath.Join(base, name))
			if err == nil {
				fmt.Printf("%s: %s\n", name, strings.TrimSpace(string(data)))
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		return projectsScheduler("status", script)
	case "unschedule":
		return projectsScheduler("unschedule", script)
	case "schedule":
		return projectsSchedule(base, workspace, false)
	case "_preflight":
		return projectsPreflight(workspace, checkout)
	}
	return fmt.Errorf("usage: %s", projectsUsage)
}

// Bind the unattended job to the reviewed pj, projects and helper scripts.
func projectsDigest(env []string) (string, error) {
	paths := map[string]string{}
	for _, pair := range env {
		k, v, _ := strings.Cut(pair, "=")
		paths[k] = v
	}
	h := sha256.New()
	dir := filepath.Dir(paths["PJ_QUEUE_PREFLIGHT_SCRIPT"])
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	tools := []string{paths["PJ_BIN"], paths["PROJECTS_BIN"], paths["PROJECTS_GH_BIN"]}
	for _, file := range files {
		if ext := filepath.Ext(file.Name()); ext == ".py" || ext == ".sh" {
			tools = append(tools, filepath.Join(dir, file.Name()))
		}
	}
	for _, path := range tools {
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00", path)
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func projectsPreflight(workspace, checkout string) error {
	gh := os.Getenv("PROJECTS_GH_BIN")
	if err := projectsAccess(gh, projectsAccount, projectsRepo, checkout, false); err != nil {
		return err
	}
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", checkout}, args...)...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	switch strings.TrimSuffix(git("remote", "get-url", "origin"), ".git") {
	case "https://github.com/" + projectsRepo, "git@github.com:" + projectsRepo:
	default:
		return fmt.Errorf("unexpected planning checkout origin")
	}
	dirty, err := exec.Command("git", "-C", checkout, "status", "--porcelain", "--untracked-files=all", "--ignored", "--", ".projects", "AGENTS.md").Output()
	if err != nil || len(dirty) > 0 {
		return fmt.Errorf("check local edits in %s/.projects and AGENTS.md", checkout)
	}
	tree := git("rev-parse", "HEAD:.projects", "HEAD:AGENTS.md")
	remote, err := projectsCommand(gh, "api", "repos/"+projectsRepo+"/git/trees/main", "--jq", `.tree | map(select(.path==".projects" or .path=="AGENTS.md")) | sort_by(.path) | .[].sha`).Output()
	if err != nil || tree == "" || tree != strings.TrimSpace(string(remote)) {
		return fmt.Errorf("cannot match live routing files, check connectivity and fast-forward %s", checkout)
	}
	pre := os.Getenv("PJ_QUEUE_PREFLIGHT_SCRIPT")
	for _, check := range [][]string{{"bash", pre, "github-projects/queue-unattended-discovery/v1"}, {"python3", os.Getenv("PJ_QUEUE_EXECUTE_SCRIPT"), "github-projects/queue-unattended/v1"}} {
		out, err := exec.Command(check[0], check[1], "--capabilities").Output()
		if err != nil || strings.TrimSpace(string(out)) != check[2] {
			return fmt.Errorf("incompatible queue helper %s", check[1])
		}
	}
	help, err := exec.Command(os.Getenv("PJ_BIN"), "--help").Output()
	if err != nil || !strings.Contains(string(help), "never") {
		return fmt.Errorf("pj lacks unattended support")
	}
	cmd := exec.Command("bash", pre, "--unattended", "--workspace", workspace, "--repo", projectsRepo)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("read-only queue discovery: %w", err)
	}
	state, _, _ := strings.Cut(string(out), "\n")
	if state != "status\tready" && state != "status\tempty" {
		return fmt.Errorf("no matching queue")
	}
	for _, line := range strings.Split(string(out), "\n") {
		cols := strings.Split(line, "\t")
		if cols[0] == "candidate" && (len(cols) != 8 || cols[1] != projectsRepo || cols[6] != checkout || !strings.HasPrefix(cols[7], checkout+"/.projects/")) {
			return fmt.Errorf("queue candidate outside verified planning checkout")
		}
	}
	fmt.Println("Read-only preflight passed.")
	return nil
}
