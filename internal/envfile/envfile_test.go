package envfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAndSavePreservesCommentsAndMode0600(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")

	initial := strings.Join([]string{
		"# Tempo Chess Config",
		"TEMPO_AI_PROVIDER=openai",
		"",
		"# Secrets",
		`TEMPO_AI_API_KEY="sk-old-secret"`,
		"DELETE_ME=bye",
		"",
	}, "\n")

	if err := os.WriteFile(envPath, []byte(initial), 0o644); err != nil {
		t.Fatalf("write initial .env: %v", err)
	}

	entries, err := Read(envPath)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if !entries[1].Secret || entries[0].Secret {
		t.Fatalf("unexpected secret flags: %+v", entries)
	}

	err = Save(envPath, []Entry{
		{Key: "TEMPO_AI_PROVIDER", Value: "gemini"},
		{Key: "TEMPO_AI_API_KEY", Value: "sk-new-secret"},
		{Key: "TEMPO_AI_MODEL", Value: "gemini-2.5-flash"},
	})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 permissions, got %04o", perm)
	}

	gotBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	got := string(gotBytes)

	for _, want := range []string{
		"# Tempo Chess Config",
		"TEMPO_AI_PROVIDER=gemini",
		"# Secrets",
		`TEMPO_AI_API_KEY="sk-new-secret"`,
		"TEMPO_AI_MODEL=gemini-2.5-flash",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in saved .env, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "DELETE_ME") {
		t.Fatalf("expected deleted key to be removed, got:\n%s", got)
	}
}

func TestIsSecretKey(t *testing.T) {
	cases := map[string]bool{
		"TEMPO_AI_API_KEY": true,
		"SESSION_SECRET":   true,
		"AUTH_TOKEN":       true,
		"HASH_PEPPER":      true,
		"DB_PASSWORD":      true,
		"TEMPO_AI_MODEL":   false,
		"PORT":             false,
	}
	for k, want := range cases {
		if got := IsSecretKey(k); got != want {
			t.Errorf("IsSecretKey(%q) = %v, want %v", k, got, want)
		}
	}
}
