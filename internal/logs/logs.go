package logs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	DefaultLines = 200
	MaxLines     = 2000
	maxReadBytes = 2 * 1024 * 1024 // Read at most last 2 MB for tailing
)

type TailResult struct {
	Lines      []string `json:"lines"`
	TotalRead  int      `json:"totalRead"`
	Truncated  bool     `json:"truncated"`
	FileExists bool     `json:"fileExists"`
}

// Tail reads the last n lines from path and applies optional level and text filters.
func Tail(path string, n int, level, query string) (TailResult, error) {
	if path == "" {
		return TailResult{}, errors.New("log file path is not configured")
	}
	if n <= 0 {
		n = DefaultLines
	}
	if n > MaxLines {
		n = MaxLines
	}

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return TailResult{Lines: []string{}, FileExists: false}, nil
		}
		return TailResult{}, fmt.Errorf("open log file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return TailResult{}, fmt.Errorf("stat log file: %w", err)
	}

	size := info.Size()
	if size == 0 {
		return TailResult{Lines: []string{}, FileExists: true}, nil
	}

	var offset int64
	truncated := false
	if size > maxReadBytes {
		offset = size - maxReadBytes
		truncated = true
	}

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return TailResult{}, fmt.Errorf("seek log file: %w", err)
	}

	buf, err := io.ReadAll(f)
	if err != nil {
		return TailResult{}, fmt.Errorf("read log file: %w", err)
	}

	text := strings.ReplaceAll(string(buf), "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	rawLines := strings.Split(text, "\n")

	// Drop the first partial line if we seeked into the middle of the file.
	if truncated && len(rawLines) > 1 {
		rawLines = rawLines[1:]
	}

	level = strings.ToLower(strings.TrimSpace(level))
	query = strings.ToLower(strings.TrimSpace(query))

	filtered := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		if level != "" && level != "all" && !matchesLevel(line, level) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(line), query) {
			continue
		}
		filtered = append(filtered, line)
	}

	totalRead := len(filtered)
	if len(filtered) > n {
		filtered = filtered[len(filtered)-n:]
	}

	return TailResult{
		Lines:      filtered,
		TotalRead:  totalRead,
		Truncated:  truncated,
		FileExists: true,
	}, nil
}

func matchesLevel(line, level string) bool {
	lower := strings.ToLower(line)
	switch level {
	case "error":
		return strings.Contains(lower, "error") ||
			strings.Contains(lower, "err=") ||
			strings.Contains(lower, "fatal") ||
			strings.Contains(lower, "panic")
	case "warn":
		return strings.Contains(lower, "warn")
	case "info":
		return strings.Contains(lower, "info")
	case "debug":
		return strings.Contains(lower, "debug")
	default:
		return true
	}
}
