package repo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
	"github.com/MiguelRodo/setupmjr/internal/sysutil"
)

func getLatestGitHubReleaseTag(ownerRepo string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", ownerRepo)
	resp, err := netutil.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}

	return release.TagName, nil
}

func extractDevcontainer(archive io.Reader, repoDirName, stage string) error {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name, ok := strings.CutPrefix(h.Name, repoDirName+"/")
		if !ok || (name != ".devcontainer" && !strings.HasPrefix(name, ".devcontainer/")) {
			continue
		}
		path, err := filepath.Localize(strings.TrimSuffix(name, "/"))
		if err != nil {
			return fmt.Errorf("invalid archive path %q: %w", name, err)
		}
		dest := filepath.Join(stage, path)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if path == ".devcontainer" {
				return fmt.Errorf(".devcontainer must be a directory")
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644|h.FileInfo().Mode()&0111)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return err
			}
			found = true
		default:
			return fmt.Errorf("unsupported archive entry %q", name)
		}
	}
	if !found {
		return fmt.Errorf("no .devcontainer files in archive")
	}
	// Read through the gzip trailer to verify its checksum.
	_, err = io.Copy(io.Discard, gz)
	return err
}

// Walk parents first so no existing symlink is followed during preflight.
func installScaffold(stage string) error {
	err := fs.WalkDir(os.DirFS(stage), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		path := filepath.FromSlash(name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.IsDir() && entry.IsDir() {
			return nil
		}
		if info.Mode().IsRegular() && !entry.IsDir() {
			want, err := os.ReadFile(filepath.Join(stage, path))
			if err != nil {
				return err
			}
			if info.Size() != int64(len(want)) {
				return fmt.Errorf("refusing to replace existing %s", path)
			}
			have, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if bytes.Equal(have, want) {
				return os.Remove(filepath.Join(stage, path))
			}
		}
		return fmt.Errorf("refusing to replace existing %s", path)
	})
	if err != nil {
		return err
	}
	// CopyFS creates files exclusively, even if one appeared after preflight.
	return os.CopyFS(".", os.DirFS(stage))
}

func SetupRepoDevcontainer(repo, branch string, build bool) error {
	if repo == "" {
		repo = "MiguelRodo/comp"
	}
	if branch == "" {
		branch = "main"
	}

	tarURL := fmt.Sprintf("https://github.com/%s/archive/refs/heads/%s.tar.gz", repo, branch)
	repoNameParts := strings.Split(repo, "/")
	if len(repoNameParts) != 2 {
		return fmt.Errorf("invalid repo format, expected owner/name")
	}
	repoDirName := repoNameParts[1] + "-" + strings.ReplaceAll(branch, "/", "-")

	tmpDir, err := os.MkdirTemp("", "setupmjr-devcontainer-*")
	if err != nil {
		return fmt.Errorf("create temporary devcontainer download directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	resp, err := netutil.Get(tarURL)
	if err != nil {
		return fmt.Errorf("failed to download .devcontainer from %s: %w", repo, err)
	}
	defer resp.Body.Close()
	if err := extractDevcontainer(resp.Body, repoDirName, tmpDir); err != nil {
		return fmt.Errorf("failed to extract .devcontainer from %s: %w", repo, err)
	}
	if build {
		if _, err := stageAction(tmpDir, "prebuild-devcontainer"); err != nil {
			return err
		}
	}
	if err := installScaffold(tmpDir); err != nil {
		return err
	}
	if build {
		fmt.Println("Successfully downloaded prebuild-devcontainer.yml")
	}
	fmt.Println("Successfully copied .devcontainer")
	return nil
}

func stageAction(stage, actionName string) (string, error) {
	tag, err := getLatestGitHubReleaseTag("MiguelRodo/actions")
	if err != nil {
		return "", fmt.Errorf("failed to fetch latest actions release: %w", err)
	}
	url := fmt.Sprintf("https://raw.githubusercontent.com/MiguelRodo/actions/%s/examples/%s.yml", tag, actionName)
	dest := filepath.Join(stage, ".github", "workflows", actionName+".yml")
	if err := netutil.DownloadFile(url, dest); err != nil {
		return "", fmt.Errorf("failed to download action %s from MiguelRodo/actions@%s: %w", actionName, tag, err)
	}
	return tag, nil
}

func SetupRepoAction(actionName string) error {
	if actionName == "" || strings.Contains(actionName, "..") || strings.ContainsAny(actionName, `/\ `) || !filepath.IsLocal(actionName+".yml") {
		return fmt.Errorf("invalid action name %q", actionName)
	}
	stage, err := os.MkdirTemp("", "setupmjr-action-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	tag, err := stageAction(stage, actionName)
	if err != nil {
		return err
	}
	if err := installScaffold(stage); err != nil {
		return err
	}
	fmt.Printf("Successfully added %s from MiguelRodo/actions@%s to .github/workflows\n", actionName, tag)
	return nil
}

func SetupRepoInstallRepos() error {
	tag, err := getLatestGitHubReleaseTag("MiguelRodo/repos")
	if err != nil {
		return fmt.Errorf("failed to fetch latest repos release: %w", err)
	}
	version := strings.TrimPrefix(tag, "v")

	goos := runtime.GOOS
	goarch := runtime.GOARCH

	var ext string
	if goos == "windows" {
		ext = "zip"
	} else if goos == "linux" {
		ext = "tar.gz"
	} else {
		ext = "tar.gz"
	}

	assetName := fmt.Sprintf("repos_%s_%s_%s.%s", version, goos, goarch, ext)
	url := fmt.Sprintf("https://github.com/MiguelRodo/repos/releases/download/v%s/%s", version, assetName)

	tmpDir, err := os.MkdirTemp("", "setupmjr-repos-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	tmpFile := filepath.Join(tmpDir, assetName)
	fmt.Printf("repos: downloading %s\n", url)
	if err := netutil.DownloadFileWithProgress(url, tmpFile, netutil.ProgressPrinter(os.Stdout, "repos")); err != nil {
		return fmt.Errorf("failed to download %s: %w", url, err)
	}

	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}

	binDir := filepath.Join(home, ".local", "bin")
	if err := sysutil.EnsureDirExists(binDir, 0755); err != nil {
		return err
	}

	destPath := filepath.Join(binDir, "repos")
	if goos == "windows" {
		destPath += ".exe"
	}

	if ext == "tar.gz" {
		cmd := exec.Command("tar", "xzf", tmpFile, "-C", tmpDir)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("tar extraction failed: %w", err)
		}

		extractedBin := filepath.Join(tmpDir, "repos")
		if err := moveBinary(extractedBin, destPath, 0755); err != nil {
			return fmt.Errorf("failed to move binary to %s: %w", destPath, err)
		}
	} else if ext == "zip" {
		cmd := exec.Command("unzip", "-o", tmpFile, "-d", tmpDir)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("unzip failed: %w", err)
		}
		extractedBin := filepath.Join(tmpDir, "repos.exe")
		if err := moveBinary(extractedBin, destPath, 0755); err != nil {
			return fmt.Errorf("failed to move binary to %s: %w", destPath, err)
		}
	}

	fmt.Printf("Successfully installed repos to %s\n", destPath)
	return nil
}

// moveBinary moves src to dst atomically when on the same filesystem, falling
// back to a temp-copy + rename in dst's directory across filesystems (EXDEV).
func moveBinary(src, dst string, mode os.FileMode) error {
	if err := os.Chmod(src, mode); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	return os.Rename(tmpPath, dst)
}
