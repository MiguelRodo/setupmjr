package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCodingAgentInstallPlans(t *testing.T) {
	tests := []struct {
		agent, goos string
		want        codingAgentInstallPlan
	}{
		{"agy", "linux", codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: agyUnixInstaller, ext: ".sh"}},
		{"agy", "darwin", codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: agyUnixInstaller, ext: ".sh"}},
		{"agy", "windows", codingAgentInstallPlan{command: "powershell.exe", args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}, url: agyWinInstaller, ext: ".ps1"}},
		{"claude", "linux", codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: claudeUnixInstaller, ext: ".sh"}},
		{"claude", "darwin", codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: claudeUnixInstaller, ext: ".sh"}},
		{"codex", "linux", codingAgentInstallPlan{command: "sh", url: codexUnixInstaller, ext: ".sh"}},
		{"codex", "darwin", codingAgentInstallPlan{command: "sh", url: codexUnixInstaller, ext: ".sh"}},
		{"copilot", "linux", codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: copilotInstaller, ext: ".sh"}},
		{"copilot", "darwin", codingAgentInstallPlan{command: "bash", args: []string{"--noprofile", "--norc"}, url: copilotInstaller, ext: ".sh"}},
		{"claude", "windows", codingAgentInstallPlan{command: "winget", args: []string{"install", "--id", "Anthropic.ClaudeCode", "--exact", "--source", "winget", "--disable-interactivity"}}},
		{"codex", "windows", codingAgentInstallPlan{command: "powershell.exe", args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}, url: codexWinInstaller, ext: ".ps1"}},
		{"copilot", "windows", codingAgentInstallPlan{command: "winget", args: []string{"install", "--id", "GitHub.Copilot", "--exact", "--source", "winget", "--disable-interactivity"}}},
	}
	for _, tt := range tests {
		t.Run(tt.agent+"-"+tt.goos, func(t *testing.T) {
			got, err := codingAgentInstallPlanFor(tt.agent, tt.goos)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("plan = %#v; want %#v", got, tt.want)
			}
		})
	}
	for _, tt := range []struct{ agent, goos string }{{"unknown", "linux"}, {"claude", "freebsd"}, {"other", "windows"}} {
		if _, err := codingAgentInstallPlanFor(tt.agent, tt.goos); err == nil {
			t.Fatalf("expected an error for %s on %s", tt.agent, tt.goos)
		}
	}
}

func TestCodingAgentInstallerStagesCompleteScript(t *testing.T) {
	oldLook, oldDownload, oldRun := codingAgentLookPath, codingAgentDownload, codingAgentRun
	t.Cleanup(func() { codingAgentLookPath, codingAgentDownload, codingAgentRun = oldLook, oldDownload, oldRun })
	codingAgentLookPath = func(name string) (string, error) { return name, nil }
	var stagedPath, executedCommand string
	codingAgentDownload = func(url, path string, _ func(int64, int64)) error {
		if url != codexUnixInstaller {
			t.Fatalf("unexpected installer URL %q", url)
		}
		return os.WriteFile(path, []byte("echo installed\n"), 0600)
	}
	codingAgentRun = func(name string, args ...string) error {
		executedCommand = name
		stagedPath = args[len(args)-1]
		data, err := os.ReadFile(stagedPath)
		if err != nil || string(data) != "echo installed\n" {
			t.Fatalf("script not fully downloaded at invocation: %q, %v", data, err)
		}
		if !strings.HasSuffix(stagedPath, ".sh") {
			t.Fatalf("unexpected script name %q", stagedPath)
		}
		return nil
	}
	if err := installCodingAgentForOS("codex", "linux", io.Discard); err != nil {
		t.Fatal(err)
	}
	if executedCommand != "sh" {
		t.Fatalf("ran %q, expected sh", executedCommand)
	}
	if _, err := os.Stat(filepath.Dir(stagedPath)); !os.IsNotExist(err) {
		t.Fatalf("temporary installer directory was not removed: %v", err)
	}
}

type heartbeatWriter struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	heartbeat chan struct{}
}

func (w *heartbeatWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if bytes.Contains(p, []byte(": still ")) {
		select {
		case w.heartbeat <- struct{}{}:
		default:
		}
	}
	return w.buf.Write(p)
}

func (w *heartbeatWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestCodingAgentInstallerReportsProgress(t *testing.T) {
	oldLook, oldDownload, oldRun, oldBeat := codingAgentLookPath, codingAgentDownload, codingAgentRun, installHeartbeat
	t.Cleanup(func() {
		codingAgentLookPath, codingAgentDownload, codingAgentRun, installHeartbeat = oldLook, oldDownload, oldRun, oldBeat
	})
	codingAgentLookPath = func(name string) (string, error) { return name, nil }
	codingAgentDownload = func(url, path string, progress func(int64, int64)) error {
		progress(512, 1024)
		return os.WriteFile(path, nil, 0600)
	}
	installHeartbeat = 5 * time.Millisecond
	installErr := errors.New("installer failed")
	for _, result := range []struct {
		name string
		err  error
	}{{"success", nil}, {"failure", installErr}} {
		t.Run(result.name, func(t *testing.T) {
			out := &heartbeatWriter{heartbeat: make(chan struct{}, 1)}
			codingAgentRun = func(string, ...string) error {
				select {
				case <-out.heartbeat:
					return result.err
				case <-time.After(5 * time.Second):
					return errors.New("timed out waiting for heartbeat")
				}
			}
			err := installCodingAgentForOS("claude", "linux", out)
			if result.err == nil && err != nil || result.err != nil && !errors.Is(err, result.err) {
				t.Fatalf("install error = %v; want %v", err, result.err)
			}
			for _, want := range []string{
				"claude: downloading installer from " + claudeUnixInstaller,
				"claude: downloaded 512 B of 1.0 KiB (50%)",
				"claude: running vendor installer...",
				"claude: still running vendor installer (",
			} {
				if !strings.Contains(out.String(), want) {
					t.Fatalf("output missing %q:\n%s", want, out.String())
				}
			}
			// Discard any heartbeat delivered while the installer was stopping.
			select {
			case <-out.heartbeat:
			default:
			}
			select {
			case <-out.heartbeat:
				t.Fatal("heartbeat after installer returned")
			case <-time.After(30 * time.Millisecond):
			}
		})
	}
}

func TestCodingAgentInstallerRefusesFailedDownload(t *testing.T) {
	oldLook, oldDownload, oldRun := codingAgentLookPath, codingAgentDownload, codingAgentRun
	t.Cleanup(func() { codingAgentLookPath, codingAgentDownload, codingAgentRun = oldLook, oldDownload, oldRun })
	codingAgentLookPath = func(name string) (string, error) { return name, nil }
	codingAgentDownload = func(string, string, func(int64, int64)) error { return errors.New("network unavailable") }
	codingAgentRun = func(string, ...string) error { t.Fatal("installer ran after download failed"); return nil }
	err := installCodingAgentForOS("claude", "linux", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "download claude installer") {
		t.Fatalf("expected download error, got %v", err)
	}
}

func TestCodingAgentInstallerRequiresCommandBeforeDownload(t *testing.T) {
	oldLook, oldDownload := codingAgentLookPath, codingAgentDownload
	t.Cleanup(func() { codingAgentLookPath, codingAgentDownload = oldLook, oldDownload })
	codingAgentLookPath = func(name string) (string, error) { return "", os.ErrNotExist }
	codingAgentDownload = func(string, string, func(int64, int64)) error {
		t.Fatal("downloaded without required command")
		return nil
	}
	err := installCodingAgentForOS("copilot", "windows", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "winget is required") {
		t.Fatalf("unexpected prerequisite error: %v", err)
	}
}

func TestCodingAgentPackageManagerInstallation(t *testing.T) {
	oldLook, oldRun := codingAgentLookPath, codingAgentRun
	t.Cleanup(func() { codingAgentLookPath, codingAgentRun = oldLook, oldRun })
	codingAgentLookPath = func(name string) (string, error) { return name, nil }
	codingAgentRun = func(name string, args ...string) error {
		if name != "winget" || !reflect.DeepEqual(args, []string{"install", "--id", "GitHub.Copilot", "--exact", "--source", "winget", "--disable-interactivity"}) {
			t.Fatalf("unexpected package-manager command %s %v", name, args)
		}
		return nil
	}
	if err := installCodingAgentForOS("copilot", "windows", io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestInstallSubcommandValidationAndLegacyFlags(t *testing.T) {
	for _, args := range [][]string{{"unknown"}, {"claude", "--pj"}, {"copilot", "other"}, {"--unknown"}} {
		if err := handleInstall(args); err == nil {
			t.Fatalf("expected error for install %v", args)
		}
	}
	oldRepos := installRepos
	t.Cleanup(func() { installRepos = oldRepos })
	calls := 0
	installRepos = func() error { calls++; return nil }
	if err := handleInstall([]string{"--repos"}); err != nil {
		t.Fatalf("existing --repos flag failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("legacy installer invoked %d times", calls)
	}
	if err := handleInstall([]string{"--help"}); err != nil {
		t.Fatalf("help failed: %v", err)
	}
}

func TestInstallerDoesNotPrompt(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Unix vendor scripts")
	}
	t.Setenv("CODEX_NON_INTERACTIVE", "0")
	input, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	writer.Close()
	old := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = old }()
	oldDownload := codingAgentDownload
	defer func() { codingAgentDownload = oldDownload }()
	codingAgentDownload = func(_, path string, _ func(int64, int64)) error {
		return os.WriteFile(path, []byte(`
			test "$CODEX_NON_INTERACTIVE" = 1 &&
			test -c /dev/stdin &&
			! ( : </dev/tty ) 2>/dev/null
		`), 0600)
	}
	for _, agent := range []string{"agy", "claude", "codex", "copilot"} {
		if err := installCodingAgentForOS(agent, runtime.GOOS, io.Discard); err != nil {
			t.Errorf("%s: %v", agent, err)
		}
	}
}
