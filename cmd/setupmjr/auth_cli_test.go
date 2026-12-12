package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExactCredentialNames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Bash startup integration")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AZURE_CLIENT_SECRET", "fake-azure")
	t.Setenv("LAB_ACCESS_ID", "fake-access")
	t.Setenv("LAB_SECRET_KEY", "fake-secret")
	t.Setenv("AWS_SESSION_TOKEN", "unrelated-session")
	credentials := filepath.Join(home, ".aws", "credentials")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credentials)
	if err := handleAuth([]string{"--token", "AZURE_CLIENT_SECRET", "--non-interactive"}); err != nil {
		t.Fatal(err)
	}
	if err := handleAuth([]string{"--s3", "--profile", "research", "--access-key-env", "LAB_ACCESS_ID", "--secret-key-env", "LAB_SECRET_KEY", "--non-interactive"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(credentials)
	if err != nil || !strings.Contains(string(data), "[research]") || !strings.Contains(string(data), "fake-secret") || strings.Contains(string(data), "unrelated-session") {
		t.Fatalf("unexpected S3 profile, read error %v", err)
	}
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", `set -eux
. "$HOME/.bashrc"
set +x
test "$AZURE_CLIENT_SECRET" = fake-azure
test -z "${LAB_SECRET_KEY:-}"`)
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	if out, err := cmd.CombinedOutput(); err != nil || strings.Contains(string(out), "fake-") {
		t.Fatalf("shell startup failed or traced credentials, exit error %v", err)
	}
}
