package netutil

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const RequestTimeout = 60 * time.Second

var Client = &http.Client{Timeout: RequestTimeout}

func Get(url string) (*http.Response, error) {
	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		resp, err := Client.Get(url)
		if err != nil {
			lastErr = fmt.Errorf("GET %s: %w", url, err)
		} else if resp.StatusCode == http.StatusOK {
			return resp, nil
		} else {
			status := resp.Status
			code := resp.StatusCode
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("GET %s: %s", url, status)
			if code != http.StatusTooManyRequests && code < 500 {
				return nil, lastErr
			}
		}
		if attempt < maxAttempts {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
	}
	return nil, lastErr
}

func DownloadFile(url, dest string) error {
	resp, err := Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return fmt.Errorf("create parent directory for %s: %w", dest, err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary download for %s: %w", dest, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, resp.Body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("download %s: %w", url, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary download for %s: %w", dest, err)
	}
	if err := os.Chmod(tmpPath, 0644); err != nil {
		return fmt.Errorf("set download permissions for %s: %w", dest, err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return fmt.Errorf("replace %s after download: %w", dest, err)
	}
	return nil
}
