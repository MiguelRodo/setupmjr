package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// A forwarded token must not mask the stored account the scheduled job will use.
func projectsCommand(path string, args ...string) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "GH_TOKEN", "GITHUB_TOKEN", "GITHUB_PAT", "GH_DEBUG", "GH_HOST":
			return true
		}
		return false
	})
	cmd.Env = append(cmd.Env, "GH_HOST=github.com")
	return cmd
}

func projectsLogin(ghPath, account string, interactive bool) error {
	out, err := projectsCommand(ghPath, "auth", "status", "--active", "--hostname", "github.com", "--json", "hosts").Output()
	var status struct {
		Hosts map[string][]struct{ Login, State, Scopes string }
	}
	if err != nil || json.Unmarshal(out, &status) != nil || status.Hosts == nil {
		return fmt.Errorf("cannot check the active GitHub CLI account with gh auth status")
	}
	accounts := status.Hosts["github.com"]
	action := "login"
	if len(accounts) > 0 {
		user := accounts[0]
		if !strings.EqualFold(user.Login, account) {
			return fmt.Errorf("expected GitHub account %s, check gh auth switch --hostname github.com --user %s", account, account)
		}
		if user.State != "success" {
			return fmt.Errorf("cannot verify the GitHub CLI login for %s, check gh auth status", account)
		}
		scopes := strings.FieldsFunc(user.Scopes, func(r rune) bool { return r == ',' || r == ' ' })
		org := slices.Contains(scopes, "read:org") || slices.Contains(scopes, "write:org") || slices.Contains(scopes, "admin:org")
		if org && slices.Contains(scopes, "project") {
			return nil
		}
		action = "refresh"
	}
	if !interactive {
		return fmt.Errorf("run setupmjr projects auth for %s with project and read:org scopes", account)
	}
	args := []string{"auth", action, "--hostname", "github.com", "--scopes", "project,read:org"}
	if action == "login" {
		args = append(args, "--web", "--git-protocol", "https")
	}
	cmd := projectsCommand(ghPath, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gh auth %s failed: %w", action, err)
	}
	return projectsLogin(ghPath, account, false)
}

func projectsAccess(ghPath, account, repo, checkout string, interactive bool) error {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || account == "" || strings.Contains(name, "/") {
		return fmt.Errorf("expected a GitHub account and owner/repository")
	}
	if err := projectsLogin(ghPath, account, interactive); err != nil {
		return err
	}

	// Before the initial clone only the repository can be checked.
	var contract struct {
		Mode, Repository string
		Routes           []struct {
			Number  int
			Project struct{ Owner, OwnerType string }
		}
	}
	query := `query($owner:String!, $name:String!) {
		viewer { login }
		repository(owner:$owner, name:$name) { nameWithOwner isPrivate hasIssuesEnabled viewerPermission }
	`
	if checkout != "" {
		validator := "projects"
		if !interactive && os.Getenv("PROJECTS_BIN") != "" {
			validator = os.Getenv("PROJECTS_BIN")
		}
		out, err := projectsCommand(validator, "contract", "validate", "--root", checkout, "--json", "--quiet").Output()
		if err != nil || json.Unmarshal(out, &contract) != nil {
			return fmt.Errorf("cannot validate the dispatcher with projects contract validate --root %s", checkout)
		}
		if contract.Mode != "dispatcher" || !strings.EqualFold(contract.Repository, repo) || len(contract.Routes) == 0 {
			return fmt.Errorf("expected a dispatcher for %s with at least one Project", repo)
		}
		query += "projects: viewer {"
		for _, route := range contract.Routes {
			if route.Number <= 0 || !strings.EqualFold(route.Project.Owner, account) || route.Project.OwnerType != "user" {
				return fmt.Errorf("expected dispatcher Projects owned by %s", account)
			}
			query += fmt.Sprintf(" p%d: projectV2(number:%d) { viewerCanUpdate }", route.Number, route.Number)
		}
		query += "}"
	}
	out, err := projectsCommand(ghPath, "api", "graphql", "--hostname", "github.com",
		"-f", "query="+query+"}", "-f", "owner="+owner, "-f", "name="+name).Output()
	var result struct {
		Data struct {
			Viewer     struct{ Login string }
			Repository struct {
				NameWithOwner, ViewerPermission string
				IsPrivate, HasIssuesEnabled     bool
			}
			Projects map[string]struct{ ViewerCanUpdate bool }
		}
		Errors []json.RawMessage
	}
	if err != nil || json.Unmarshal(out, &result) != nil || len(result.Errors) > 0 {
		return fmt.Errorf("cannot verify access to %s and its GitHub Projects", repo)
	}
	if !strings.EqualFold(result.Data.Viewer.Login, account) {
		return fmt.Errorf("GitHub did not confirm the expected account %s", account)
	}
	r := result.Data.Repository
	if !strings.EqualFold(r.NameWithOwner, repo) || !r.IsPrivate || !r.HasIssuesEnabled ||
		!slices.Contains([]string{"ADMIN", "MAINTAIN", "WRITE"}, r.ViewerPermission) {
		return fmt.Errorf("expected write access to private repository %s with issues enabled", repo)
	}
	for _, route := range contract.Routes {
		if !result.Data.Projects[fmt.Sprintf("p%d", route.Number)].ViewerCanUpdate {
			return fmt.Errorf("cannot update GitHub Project %s/%d", account, route.Number)
		}
	}
	return nil
}
