package sysutil

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Check every PATH entry. Looking up only the first result can hide a managed
// installation behind an older standalone copy.
func CheckInstallPath(name, allowedDir string) error {
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = []string{name + ".exe", name + ".cmd", name + ".bat", name}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, candidate := range names {
			path := filepath.Join(dir, candidate)
			info, err := os.Lstat(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return err
			}
			normalized := strings.ToLower(filepath.ToSlash(resolved))
			switch {
			case strings.Contains(normalized, "/cellar/") || strings.Contains(normalized, "/homebrew/"):
				return fmt.Errorf("found %s, use brew upgrade %s", path, name)
			case strings.Contains(normalized, "/scoop/") || strings.Contains(normalized, "/shims/"):
				return fmt.Errorf("found %s, use scoop update %s", path, name)
			case runtime.GOOS == "linux" && (filepath.Dir(resolved) == "/usr/bin" || filepath.Dir(resolved) == "/bin"):
				return fmt.Errorf("found %s, use apt-get install --only-upgrade %s", path, name)
			}
			if allowedDir == "" || filepath.Clean(dir) != filepath.Clean(allowedDir) || !info.Mode().IsRegular() ||
				(runtime.GOOS == "windows" && candidate != name+".exe") {
				return fmt.Errorf("refusing to shadow %s, use its package manager or original installer", path)
			}
		}
	}
	return nil
}
