package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProjectsAccess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Projects scheduling uses WSL on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	t.Setenv("GH_CONFIG_DIR", home)
	t.Setenv("GH_HOST", "enterprise.example.org")
	t.Setenv("PROJECTS_BIN", "")
	for _, key := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GITHUB_PAT", "GH_DEBUG"} {
		t.Setenv(key, "ignored")
	}
	gh := filepath.Join(home, "gh")
	if err := os.WriteFile(gh, []byte(`#!/bin/sh
set -eu
[ -z "${GH_TOKEN-}${GITHUB_TOKEN-}${GITHUB_PAT-}${GH_DEBUG-}" ] || exit 8
[ "$GH_HOST" = github.com ] || exit 13
echo "$1 $2" >> "$HOME/log"
case "$*" in
  "auth status --active --hostname github.com --json hosts")
    if [ -e "$HOME/authorized" ]; then echo "$GOOD"; else echo "$STATUS"; fi ;;
  "auth login --hostname github.com --scopes project,read:org --web --git-protocol https"|"auth refresh --hostname github.com --scopes project,read:org")
    [ "$CANCEL" = no ] || exit 1
    : > "$HOME/authorized" ;;
  "api graphql --hostname github.com -f query=query("*" -f owner=MiguelRodo -f name=issues")
    case "$*" in *mutation*) exit 9 ;; esac
    case "$CHECKOUT:$*" in
      :*projectV2*) exit 10 ;;
      :*|*projectV2\(number:37\)*projectV2\(number:40\)*) echo "$RESULT" ;;
      *) exit 11 ;;
    esac ;;
  *) exit 12 ;;
esac
`), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "projects"), []byte(`#!/bin/sh
set -eu
[ "$*" = "contract validate --root $CHECKOUT --json --quiet" ] || exit 1
echo "$CONTRACT"
`), 0755); err != nil {
		t.Fatal(err)
	}
	const good = `{"hosts":{"github.com":[{"state":"success","login":"MiguelRodo","scopes":"repo, project, read:org"}]}}`
	const contract = `{"mode":"dispatcher","repository":"MiguelRodo/issues","routes":[
		{"number":37,"project":{"owner":"MiguelRodo","ownerType":"user"}},
		{"number":40,"project":{"owner":"MiguelRodo","ownerType":"user"}}]}`
	const result = `{"data":{"viewer":{"login":"MiguelRodo"},"repository":{"nameWithOwner":"MiguelRodo/issues","isPrivate":true,"hasIssuesEnabled":true,"viewerPermission":"ADMIN"},"projects":{"p37":{"viewerCanUpdate":true},"p40":{"viewerCanUpdate":true}}}}`
	const missing = `{"hosts":{}}`
	read := strings.Replace(good, "project", "read:project", 1)
	t.Setenv("GOOD", good)
	for _, tc := range []struct {
		name, status, dispatcher, response string
		interactive                        bool
		action, wantErr                    string
	}{
		{"existing", good, contract, result, true, "", ""},
		{"unattended", strings.Replace(good, "read:org", "admin:org", 1), contract, result, false, "", ""},
		{"initial login", missing, "", result, true, "login", ""},
		{"scope refresh", read, contract, result, true, "refresh", ""},
		{"cancel", read, contract, result, true, "refresh", "failed"},
		{"no login", missing, contract, result, false, "", "projects auth"},
		{"no refresh", read, contract, result, false, "", "projects auth"},
		{"no org scope", strings.Replace(good, "read:org", "user", 1), contract, result, false, "", "projects auth"},
		{"wrong account", strings.Replace(read, "MiguelRodo", "other", 1), contract, result, true, "", "expected GitHub account"},
		{"wrong viewer", good, contract, strings.Replace(result, "MiguelRodo", "other", 1), false, "", "expected account"},
		{"wrong dispatcher", good, strings.Replace(contract, "/issues", "/other", 1), result, false, "", "dispatcher"},
		{"public repo", good, contract, strings.Replace(result, "true", "false", 1), false, "", "private repository"},
		{"read only", good, contract, strings.Replace(result, "ADMIN", "READ", 1), false, "", "write access"},
		{"missing project", good, contract, strings.Replace(result, "p40", "p41", 1), false, "", "MiguelRodo/40"},
		{"partial result", good, contract, `{"errors":[{"message":"SECRET"}],` + result[1:], false, "", "cannot verify"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("STATUS", tc.status)
			t.Setenv("CONTRACT", tc.dispatcher)
			t.Setenv("RESULT", tc.response)
			t.Setenv("CANCEL", "no")
			if tc.name == "cancel" {
				t.Setenv("CANCEL", "yes")
			}
			checkout := filepath.Join(home, "planning checkout")
			if tc.dispatcher == "" {
				checkout = ""
			}
			if tc.name == "unattended" {
				t.Setenv("PATH", t.TempDir())
				t.Setenv("PROJECTS_BIN", filepath.Join(home, "projects"))
			}
			t.Setenv("CHECKOUT", checkout)
			err := projectsAccess(gh, "MiguelRodo", "MiguelRodo/issues", checkout, tc.interactive)
			if (err == nil) != (tc.wantErr == "") || err != nil && (!strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "SECRET")) {
				t.Fatalf("got %v, want %q", err, tc.wantErr)
			}
			log, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "log"))
			if err != nil {
				t.Fatal(err)
			}
			for _, action := range []string{"login", "refresh"} {
				if strings.Contains(string(log), "auth "+action) != (action == tc.action) {
					t.Fatalf("unexpected authentication calls: %s", log)
				}
			}
		})
	}
}
