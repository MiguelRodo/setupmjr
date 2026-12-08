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
	return DownloadFileWithProgress(url, dest, nil)
}

// ProgressInterval limits how often DownloadFileWithProgress reports.
var ProgressInterval = 2 * time.Second

// DownloadFileWithProgress downloads like DownloadFile and, when progress is
// non-nil, reports bytes copied and the expected total (-1 when unknown) at
// most once per ProgressInterval and once more after the copy completes.
func DownloadFileWithProgress(url, dest string, progress func(done, total int64)) error {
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

	var body io.Reader = resp.Body
	var counter *progressReader
	if progress != nil {
		counter = &progressReader{r: resp.Body, total: resp.ContentLength, report: progress}
		body = counter
	}
	if _, err := io.Copy(tmp, body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("download %s: %w", url, err)
	}
	if counter != nil {
		progress(counter.done, counter.total)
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

type progressReader struct {
	r           io.Reader
	done, total int64
	last        time.Time
	report      func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if n > 0 && time.Since(p.last) >= ProgressInterval {
		p.last = time.Now()
		p.report(p.done, p.total)
	}
	return n, err
}

// ProgressPrinter returns a DownloadFileWithProgress callback that writes one
// line per report, so redirected output stays readable.
func ProgressPrinter(w io.Writer, label string) func(done, total int64) {
	return func(done, total int64) {
		if total > 0 {
			fmt.Fprintf(w, "%s: downloaded %s of %s (%d%%)\n", label, formatBytes(done), formatBytes(total), done*100/total)
			return
		}
		fmt.Fprintf(w, "%s: downloaded %s\n", label, formatBytes(done))
	}
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
