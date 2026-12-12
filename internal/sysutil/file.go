package sysutil

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CopyEmbedFile installs a managed snippet without replacing local edits.
// A known previous version can be upgraded in place.
func CopyEmbedFile(vfs fs.FS, src, dst string, mode os.FileMode, previousSHA256 ...string) error {
	data, err := fs.ReadFile(vfs, src)
	if err != nil {
		return err
	}
	info, err := os.Lstat(dst)
	if os.IsNotExist(err) {
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing non-regular file %s", dst)
	}
	old, err := os.ReadFile(dst)
	if err != nil || bytes.Equal(old, data) {
		return err
	}
	for _, sum := range previousSHA256 {
		if fmt.Sprintf("%x", sha256.Sum256(old)) == sum {
			return WriteFileAtomic(dst, data, info.Mode().Perm())
		}
	}
	return fmt.Errorf("preserving modified %s, move it aside and rerun to install the new version", dst)
}

// WriteFileAtomic replaces a checked file without truncating it on failure.
func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".setupmjr-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode.Perm())
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// AppendToFile appends text to a file, creating it if it doesn't exist.
// It also ensures the file has the specified text; if not, it appends it.
func AppendToFileIfNotExists(dst string, content string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return fmt.Errorf("create parent directory for %s: %w", dst, err)
	}

	existingContent, err := os.ReadFile(dst)
	if err == nil {
		if strings.Contains(string(existingContent), content) {
			return nil
		}
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_APPEND|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("open destination file %s: %w", dst, err)
	}
	defer dstFile.Close()

	// If file exists and doesn't end with a newline, add one before appending
	if len(existingContent) > 0 && existingContent[len(existingContent)-1] != '\n' {
		if _, err := dstFile.WriteString("\n"); err != nil {
			return fmt.Errorf("write newline to %s: %w", dst, err)
		}
	}

	if _, err := dstFile.WriteString(content); err != nil {
		return fmt.Errorf("append to %s: %w", dst, err)
	}

	return nil
}

// EnsureDirExists ensures that a directory exists, creating it if necessary.
func EnsureDirExists(dir string, mode os.FileMode) error {
	if err := os.MkdirAll(dir, mode); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	return nil
}

// HomeDir returns the user's home directory.
func HomeDir() (string, error) {
	return os.UserHomeDir()
}
