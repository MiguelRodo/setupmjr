package repo

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
	"github.com/MiguelRodo/setupmjr/internal/sysutil"
)

type githubRelease struct {
	Tag                          string `json:"tag_name"`
	Draft, Prerelease, Immutable bool
	Assets                       []struct{ Name, Digest, State string }
}

func latestRelease(ownerRepo string) (githubRelease, error) {
	var release githubRelease
	resp, err := netutil.Get("https://api.github.com/repos/" + ownerRepo + "/releases/latest")
	if err != nil {
		return release, err
	}
	defer resp.Body.Close()
	err = json.NewDecoder(resp.Body).Decode(&release)
	return release, err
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
	release, err := latestRelease("MiguelRodo/actions")
	tag := release.Tag
	if err != nil {
		return "", fmt.Errorf("failed to fetch latest actions release: %w", err)
	}
	// An annotated tag names a tag object. Resolve it to the commit used
	// for both the example and its action, even when the template predates it.
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) {
		return "", fmt.Errorf("invalid actions release tag %q", tag)
	}
	resp, err := netutil.Get("https://api.github.com/repos/MiguelRodo/actions/commits/" + tag)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var commit struct{ SHA string }
	if err := json.NewDecoder(resp.Body).Decode(&commit); err != nil {
		return "", err
	}
	if !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(commit.SHA) {
		return "", fmt.Errorf("invalid actions release commit for %s", tag)
	}
	url := fmt.Sprintf("https://raw.githubusercontent.com/MiguelRodo/actions/%s/examples/%s.yml", commit.SHA, actionName)
	dest := filepath.Join(stage, ".github", "workflows", actionName+".yml")
	if err := netutil.DownloadFile(url, dest); err != nil {
		return "", fmt.Errorf("failed to download action %s from MiguelRodo/actions@%s: %w", actionName, tag, err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		return "", err
	}
	ref := regexp.MustCompile(`(?m)^([ \t]*(?:-[ \t]+)?uses:[ \t]+MiguelRodo/actions/` + regexp.QuoteMeta(actionName) + `@)[^ \t\r\n]+(?:[ \t]+#[^\r\n]*)?\r?$`)
	if !ref.Match(data) {
		return "", fmt.Errorf("expected %s action in released example", actionName)
	}
	data = ref.ReplaceAll(data, []byte("${1}"+commit.SHA+" # "+tag))
	if err := os.WriteFile(dest, data, 0644); err != nil {
		return "", err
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

func SetupRepoInstallRepos() error { return installCLI("MiguelRodo/repos", "repos") }
func InstallProjects() error       { return installCLI("MiguelRodo/github-projects-skill", "projects") }

// Both tools publish the same GoReleaser archives. Only extract the requested
// executable, and verify the archive against GitHub's release metadata first.
func installCLI(ownerRepo, name string) error {
	home, err := sysutil.HomeDir()
	if err != nil {
		return err
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := sysutil.CheckInstallPath(name, bin); err != nil {
		return err
	}
	release, err := latestRelease(ownerRepo)
	if err != nil {
		return err
	}
	if release.Draft || release.Prerelease || !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(release.Tag) {
		return fmt.Errorf("invalid release tag %q", release.Tag)
	}
	ext, binary := "tar.gz", name
	if runtime.GOOS == "windows" {
		ext, binary = "zip", name+".exe"
	}
	archive := fmt.Sprintf("%s_%s_%s_%s.%s", name, release.Tag[1:], runtime.GOOS, runtime.GOARCH, ext)
	var digest string
	for _, asset := range release.Assets {
		if asset.Name == archive {
			if digest != "" || asset.State != "uploaded" || asset.Digest == "" {
				return fmt.Errorf("ambiguous or incomplete release archive %s", archive)
			}
			digest = asset.Digest
		}
	}
	if digest == "" {
		return fmt.Errorf("missing release asset or SHA-256 digest for %s", archive)
	}
	dir, err := os.MkdirTemp("", "setupmjr-"+name+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, archive)
	url := "https://github.com/" + ownerRepo + "/releases/download/" + release.Tag + "/" + archive
	fmt.Printf("%s: downloading %s\n", name, url)
	if err := netutil.DownloadFileWithProgress(url, path, netutil.ProgressPrinter(os.Stdout, name)); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != digest {
		return fmt.Errorf("SHA-256 mismatch for %s", archive)
	}
	if release.Immutable {
		if gh, err := exec.LookPath("gh"); err == nil {
			verify := exec.Command(gh, "release", "verify-asset", release.Tag, path, "--repo", "github.com/"+ownerRepo)
			verify.Stderr = os.Stderr
			if err := verify.Run(); err != nil {
				return fmt.Errorf("verify release attestation for %s: %w", archive, err)
			}
		} else if !errors.Is(err, exec.ErrNotFound) {
			return err
		} else {
			fmt.Fprintln(os.Stderr, "GitHub CLI unavailable. Verified the release API digest only.")
		}
	}
	exe, err := readExecutable(data, binary)
	if err != nil {
		return err
	}
	for _, folder := range []string{filepath.Dir(bin), bin} {
		if err := os.Mkdir(folder, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		fi, err := os.Lstat(folder)
		if err != nil || !fi.IsDir() || !writableByUserOnly(fi) {
			return fmt.Errorf("refusing unsafe installation directory %s", folder)
		}
	}
	dest := filepath.Join(bin, binary)
	if info, err := os.Lstat(dest); err == nil {
		if !info.Mode().IsRegular() || !writableByUserOnly(info) {
			return fmt.Errorf("refusing to replace %s", dest)
		}
		old, err := os.ReadFile(dest)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, exe) {
			existing, err := buildinfo.Read(bytes.NewReader(old))
			if err != nil || !strings.HasPrefix(existing.Path, "github.com/"+ownerRepo+"/") || !strings.HasSuffix(existing.Path, "/cmd/"+name) {
				return fmt.Errorf("refusing to replace unrelated %s; move it aside before installing", dest)
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	backup := filepath.Join(bin, "."+name+"-self-update")
	if _, err := os.Lstat(backup); !os.IsNotExist(err) {
		return fmt.Errorf("existing or inaccessible update data at %s: use self-update or preserve it elsewhere before reinstalling", backup)
	}
	if err := sysutil.WriteFileAtomic(dest, exe, 0755); err != nil {
		return err
	}
	fmt.Printf("Installed %s %s in %s\n", name, release.Tag, dest)
	return nil
}

func readExecutable(data []byte, binary string) ([]byte, error) {
	read := func(r io.Reader) ([]byte, error) {
		const max = 64 << 20
		content, err := io.ReadAll(io.LimitReader(r, max+1))
		if err != nil {
			return nil, err
		}
		if len(content) == 0 || len(content) > max {
			return nil, fmt.Errorf("invalid size for %s", binary)
		}
		return content, nil
	}
	if strings.HasSuffix(binary, ".exe") {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, entry := range zr.File {
			if entry.Name == binary && entry.Mode().IsRegular() {
				r, err := entry.Open()
				if err != nil {
					return nil, err
				}
				defer r.Close()
				return read(r)
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			header, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if header.Name == binary && header.Typeflag == tar.TypeReg {
				return read(tr)
			}
		}
	}
	return nil, fmt.Errorf("archive missing executable %s", binary)
}
