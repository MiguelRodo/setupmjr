package hpc

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/MiguelRodo/setupmjr/internal/netutil"
	"github.com/MiguelRodo/setupmjr/internal/shell"
)

// Only replace byte-identical scripts from the last embedded distribution.
var legacy = map[string]string{
	"apptainer-exists":  "af1b10e269edbd37c563021a233f7088842445235180ae51ac603cb8dfa99724",
	"apptainer-path":    "6a51a9da589d397ba870316953e377762ddd5141030f6b3f88b5bf778fa5419e",
	"apptainer-pull":    "91b6b127f78f376e4340b26da2da478e2284ebabc5f5f09f8c98b06b3a2bc62e",
	"apptainer-rscript": "fccd011bcb7f08306cc47472a44d50aa373f58c8b65e81b4904e5f1edf2da9b7",
	"apptainer-run":     "022cf94051b8567cd2d184114b7481c3b674ebd0e00019a79e2dda72fad171b4",
	"slurm-sbatch":      "f83444f1d22a0555d6f6b466987896f3952196914de6c91703de912d482681f7",
	"slurm-sintx":       "d11563dfb48cc9e2f31301b6b69dfd6b40ae048e49e44ebc735232d767bcd5d8",
	"slurm-squeue":      "218ccb0df55e6c485421ca2f74454fe209056573122679c56e0b43e17cc94ff7",
}

func installUtility(name string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("%s requires Linux", name)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	bin := filepath.Join(home, ".local", "bin")
	fmt.Printf("%s: resolving latest release...\n", name)
	tag, digest, err := utilityRelease(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(bin, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(bin, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	target := "." + name + "-" + strings.TrimPrefix(digest, "sha256:")
	download := filepath.Join(stage, target)
	url := "https://github.com/MiguelRodo/" + name + "/releases/download/" + tag + "/" + name
	fmt.Printf("%s: downloading and verifying %s...\n", name, tag)
	if err := netutil.DownloadFile(url, download); err != nil {
		return err
	}
	data, err := os.ReadFile(download)
	if err != nil {
		return err
	}
	if len(data) == 0 || fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != digest {
		return fmt.Errorf("%s: SHA-256 mismatch", name)
	}
	if err := os.Chmod(download, 0755); err != nil {
		return err
	}

	// Prepare every link before changing any command. A single rename switches
	// all existing aliases on subsequent upgrades.
	commands := []string{name}
	for alias := range legacy {
		if strings.HasPrefix(alias, strings.TrimSuffix(name, "mjr")+"-") {
			commands = append(commands, alias)
		}
	}
	for _, cmd := range commands {
		path := filepath.Join(bin, cmd)
		if err := checkDestination(path, name); err != nil {
			return err
		}
		link := name
		if cmd == name {
			link = target
		}
		if err := os.Symlink(link, filepath.Join(stage, cmd)); err != nil {
			return err
		}
	}
	if err := shell.SetupShellPath("bash"); err != nil {
		return err
	}
	if err := publishExecutable(download, filepath.Join(bin, target), data); err != nil {
		return err
	}
	for _, cmd := range commands {
		if err := os.Rename(filepath.Join(stage, cmd), filepath.Join(bin, cmd)); err != nil {
			return err
		}
	}
	fmt.Printf("Installed %s %s in %s\n", name, tag, bin)
	return nil
}

func checkDestination(path, name string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	cmd := filepath.Base(path)
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(path)
		if err != nil {
			return err
		}
		if cmd != name && link == name {
			return nil
		}
		// Only migrate v0.1.0 aliases when the old command still points
		// at a managed release. An unrelated tool can have the same name.
		if cmd != name && link == strings.TrimSuffix(name, "mjr")+"-utils" {
			old, err := os.Readlink(filepath.Join(filepath.Dir(path), link))
			if err == nil && regexp.MustCompile(`^\.`+link+`-[a-f0-9]{64}$`).MatchString(old) {
				return nil
			}
		}
		if cmd == name && regexp.MustCompile(`^\.`+name+`-[a-f0-9]{64}$`).MatchString(link) {
			return nil
		}
	} else if info.Mode().IsRegular() && legacy[cmd] != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) == legacy[cmd] {
			return nil
		}
	}
	return fmt.Errorf("refusing to replace %s: review and move the existing file first", path)
}

func utilityRelease(name string) (tag, digest string, err error) {
	resp, err := netutil.Get("https://api.github.com/repos/MiguelRodo/" + name + "/releases/latest")
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var release struct {
		Tag    string `json:"tag_name"`
		Assets []struct{ Name, Digest string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", "", err
	}
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(release.Tag) {
		return "", "", fmt.Errorf("invalid release tag %q", release.Tag)
	}
	for _, asset := range release.Assets {
		if asset.Name == name && regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(asset.Digest) {
			return release.Tag, asset.Digest, nil
		}
	}
	return "", "", fmt.Errorf("%s %s: missing asset or invalid SHA-256 digest", name, release.Tag)
}

func publishExecutable(download, dest string, data []byte) error {
	// Never overwrite a locally edited copy of a previously verified release.
	if err := os.Link(download, dest); err != nil {
		if !os.IsExist(err) {
			return err
		}
		info, err := os.Lstat(dest)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
			return fmt.Errorf("invalid existing executable %s", dest)
		}
		current, err := os.ReadFile(dest)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, data) {
			return fmt.Errorf("refusing to replace modified executable %s", dest)
		}
	}
	return nil
}
