package logs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTailAndFilter(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	content := strings.Join([]string{
		"2026-01-01 INFO server started",
		"2026-01-01 WARN cache miss",
		"2026-01-01 ERROR failed to connect db",
		"2026-01-01 INFO request ok",
		"2026-01-01 ERROR timeout on upstream",
	}, "\n") + "\n"

	if err := os.WriteFile(logPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	res, err := Tail(logPath, 2, "all", "")
	if err != nil {
		t.Fatalf("Tail: %v", err)
	}
	if len(res.Lines) != 2 || res.TotalRead != 5 || !res.FileExists {
		t.Fatalf("unexpected tail result: %+v", res)
	}

	errRes, err := Tail(logPath, 50, "error", "timeout")
	if err != nil {
		t.Fatalf("Tail error filter: %v", err)
	}
	if len(errRes.Lines) != 1 || !strings.Contains(errRes.Lines[0], "timeout") {
		t.Fatalf("unexpected filtered result: %+v", errRes)
	}
}
