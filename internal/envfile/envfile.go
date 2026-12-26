package envfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	validKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	secretSubs = []string{"KEY", "SECRET", "TOKEN", "PEPPER", "PASSWORD"}
)

type Entry struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

type lineKind int

const (
	lineRaw lineKind = iota
	lineKV
)

type parsedLine struct {
	kind      lineKind
	raw       string
	hasExport bool
	key       string
	quote     byte // 0, '"', or '\''
}

// IsSecretKey returns true if key matches common secret naming conventions.
func IsSecretKey(key string) bool {
	upper := strings.ToUpper(key)
	for _, sub := range secretSubs {
		if strings.Contains(upper, sub) {
			return true
		}
	}
	return false
}

// Read parses an env file into ordered entries. Missing files return an empty slice.
func Read(path string) ([]Entry, error) {
	if path == "" {
		return nil, errors.New("env file path is not configured")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil
		}
		return nil, fmt.Errorf("read env file: %w", err)
	}

	_, entries := parseLines(string(data))
	return entries, nil
}

// Save updates an env file in-place while preserving existing comments, blank
// lines, and key ordering. Writes atomically via temp file + 0600 + rename.
func Save(path string, updates []Entry) error {
	if path == "" {
		return errors.New("env file path is not configured")
	}

	seen := make(map[string]struct{}, len(updates))
	updateMap := make(map[string]string, len(updates))
	order := make([]string, 0, len(updates))

	for _, e := range updates {
		key := strings.TrimSpace(e.Key)
		if !validKeyRe.MatchString(key) {
			return fmt.Errorf("invalid env key %q", e.Key)
		}
		if strings.ContainsAny(e.Value, "\r\n") {
			return fmt.Errorf("env value for %q must not contain newlines", key)
		}
		if _, dup := seen[key]; dup {
			return fmt.Errorf("duplicate env key %q", key)
		}
		seen[key] = struct{}{}
		updateMap[key] = e.Value
		order = append(order, key)
	}

	var existing string
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read existing env file: %w", err)
	}

	lines, _ := parseLines(existing)
	written := make(map[string]struct{}, len(updates))
	outLines := make([]string, 0, len(lines)+len(updates))

	for _, l := range lines {
		if l.kind == lineRaw {
			outLines = append(outLines, l.raw)
			continue
		}
		val, ok := updateMap[l.key]
		if !ok {
			// Key was deleted by user.
			continue
		}
		if _, already := written[l.key]; already {
			continue
		}
		written[l.key] = struct{}{}
		outLines = append(outLines, formatLine(l.hasExport, l.key, val, l.quote))
	}

	// Append newly added keys in the order supplied.
	for _, key := range order {
		if _, already := written[key]; already {
			continue
		}
		outLines = append(outLines, formatLine(false, key, updateMap[key], 0))
	}

	content := strings.Join(outLines, "\n")
	if len(outLines) > 0 && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	return atomicWrite0600(path, []byte(content))
}

func parseLines(content string) ([]parsedLine, []Entry) {
	if content == "" {
		return nil, []Entry{}
	}
	// Strip a single trailing newline so Split doesn't create a spurious trailing empty line.
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.TrimSuffix(content, "\n")

	rawLines := strings.Split(content, "\n")
	parsed := make([]parsedLine, 0, len(rawLines))
	entries := make([]Entry, 0, len(rawLines))
	entryIdx := make(map[string]int)

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			parsed = append(parsed, parsedLine{kind: lineRaw, raw: raw})
			continue
		}

		work := trimmed
		hasExport := false
		if strings.HasPrefix(work, "export ") {
			hasExport = true
			work = strings.TrimSpace(strings.TrimPrefix(work, "export "))
		}

		eq := strings.IndexByte(work, '=')
		if eq <= 0 {
			parsed = append(parsed, parsedLine{kind: lineRaw, raw: raw})
			continue
		}

		key := strings.TrimSpace(work[:eq])
		if !validKeyRe.MatchString(key) {
			parsed = append(parsed, parsedLine{kind: lineRaw, raw: raw})
			continue
		}

		valRaw := strings.TrimSpace(work[eq+1:])
		val, quote := unquoteValue(valRaw)

		parsed = append(parsed, parsedLine{
			kind:      lineKV,
			raw:       raw,
			hasExport: hasExport,
			key:       key,
			quote:     quote,
		})

		entry := Entry{
			Key:    key,
			Value:  val,
			Secret: IsSecretKey(key),
		}
		if idx, exists := entryIdx[key]; exists {
			entries[idx] = entry
		} else {
			entryIdx[key] = len(entries)
			entries = append(entries, entry)
		}
	}

	return parsed, entries
}

func unquoteValue(v string) (string, byte) {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		inner := v[1 : len(v)-1]
		inner = strings.ReplaceAll(inner, `\"`, `"`)
		inner = strings.ReplaceAll(inner, `\\`, `\`)
		return inner, '"'
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return v[1 : len(v)-1], '\''
	}
	return v, 0
}

func formatLine(hasExport bool, key, value string, quote byte) string {
	prefix := ""
	if hasExport {
		prefix = "export "
	}

	needsQuotes := quote != 0 ||
		strings.ContainsAny(value, " \t#\"'") ||
		strings.HasPrefix(value, " ") ||
		strings.HasSuffix(value, " ")

	if !needsQuotes {
		return prefix + key + "=" + value
	}

	if quote == '\'' && !strings.ContainsRune(value, '\'') {
		return prefix + key + "='" + value + "'"
	}

	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return prefix + key + `="` + escaped + `"`
}

func atomicWrite0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("ensure parent directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".plinlab-env-*")
	if err != nil {
		return fmt.Errorf("create temp env file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp env file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp env file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp env file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp env file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temp env file: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("enforce 0600 on env file: %w", err)
	}

	cleanup = false
	return nil
}
