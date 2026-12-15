package netutil

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

type GitHubRelease struct {
	ownerRepo                    string
	Tag                          string `json:"tag_name"`
	Draft, Prerelease, Immutable bool
	Assets                       []struct{ Name, Digest, State string }
}

func LatestRelease(ownerRepo string) (GitHubRelease, error) {
	release := GitHubRelease{ownerRepo: ownerRepo}
	resp, err := Get("https://api.github.com/repos/" + ownerRepo + "/releases/latest")
	if err != nil {
		return release, err
	}
	defer resp.Body.Close()
	err = json.NewDecoder(resp.Body).Decode(&release)
	return release, err
}

func LatestStableRelease(ownerRepo string) (GitHubRelease, error) {
	release, err := LatestRelease(ownerRepo)
	if err != nil {
		return release, err
	}
	if release.Draft || release.Prerelease || !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(release.Tag) {
		return release, fmt.Errorf("invalid release tag %q", release.Tag)
	}
	return release, nil
}

func (release GitHubRelease) VerifiedArchive(name, archive, dir string) ([]byte, error) {
	var digest string
	for _, asset := range release.Assets {
		if asset.Name == archive {
			if digest != "" || asset.State != "uploaded" || asset.Digest == "" {
				return nil, fmt.Errorf("ambiguous or incomplete release archive %s", archive)
			}
			digest = asset.Digest
		}
	}
	if digest == "" {
		return nil, fmt.Errorf("missing release asset or SHA-256 digest for %s", archive)
	}
	path := filepath.Join(dir, archive)
	url := "https://github.com/" + release.ownerRepo + "/releases/download/" + release.Tag + "/" + archive
	fmt.Printf("%s: downloading %s\n", name, url)
	if err := DownloadFileWithProgress(url, path, ProgressPrinter(os.Stdout, name)); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != digest {
		return nil, fmt.Errorf("SHA-256 mismatch for %s", archive)
	}
	if release.Immutable {
		if gh, err := exec.LookPath("gh"); err == nil {
			verify := exec.Command(gh, "release", "verify-asset", release.Tag, path, "--repo", "github.com/"+release.ownerRepo)
			verify.Stderr = os.Stderr
			if err := verify.Run(); err != nil {
				return nil, fmt.Errorf("verify release attestation for %s: %w", archive, err)
			}
		} else if !errors.Is(err, exec.ErrNotFound) {
			return nil, err
		} else {
			fmt.Fprintln(os.Stderr, "GitHub CLI unavailable. Verified the release API digest only.")
		}
	}
	return data, nil
}
