package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/plinlab/plinlab/internal/auth"
	"github.com/plinlab/plinlab/internal/config"
	"github.com/plinlab/plinlab/internal/runner"
)

func TestServerAuthEnvAndWhitelistedActionStream(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	logPath := filepath.Join(dir, "app.log")
	_ = os.WriteFile(envPath, []byte("FOO=bar\nAPI_KEY=secret1\n"), 0o600)
	_ = os.WriteFile(logPath, []byte("INFO boot\nERROR oops\n"), 0o600)

	apps := []config.AppConfig{
		{
			ID:      "demo",
			Name:    "Demo App",
			Dir:     dir,
			EnvFile: envPath,
			LogFile: logPath,
			Branch:  "main",
			Actions: []config.ActionConfig{
				{ID: "echo", Label: "Echo", Cmd: "echo hello-plinlab"},
			},
		},
	}

	authMgr, err := auth.NewManager("test-token", false)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	srv := New(apps, authMgr, runner.New(), nil)

	// Unauthenticated request to /api/apps should return 401.
	req := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Login with valid token.
	loginBody, _ := json.Marshal(map[string]string{"token": "test-token"})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(loginBody))
	loginRec := httptest.NewRecorder()
	srv.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	// Unknown action ID must be rejected (404).
	badActReq := httptest.NewRequest(http.MethodPost, "/api/apps/demo/actions/rm-rf/stream", nil)
	badActReq.AddCookie(cookies[0])
	badActRec := httptest.NewRecorder()
	srv.ServeHTTP(badActRec, badActReq)
	if badActRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown action, got %d", badActRec.Code)
	}

	// Whitelisted action should stream SSE start + log + done.
	actReq := httptest.NewRequest(http.MethodPost, "/api/apps/demo/actions/echo/stream", nil)
	actReq.AddCookie(cookies[0])
	actRec := httptest.NewRecorder()
	srv.ServeHTTP(actRec, actReq)
	if actRec.Code != http.StatusOK {
		t.Fatalf("expected 200 stream, got %d: %s", actRec.Code, actRec.Body.String())
	}
	body := actRec.Body.String()
	if !strings.Contains(body, "event: start") || !strings.Contains(body, "hello-plinlab") || !strings.Contains(body, `"exitCode":0`) {
		t.Fatalf("unexpected SSE output:\n%s", body)
	}

	// Env GET should work.
	envReq := httptest.NewRequest(http.MethodGet, "/api/apps/demo/env", nil)
	envReq.AddCookie(cookies[0])
	envRec := httptest.NewRecorder()
	srv.ServeHTTP(envRec, envReq)
	if envRec.Code != http.StatusOK || !strings.Contains(envRec.Body.String(), "API_KEY") {
		t.Fatalf("unexpected env GET: %d %s", envRec.Code, envRec.Body.String())
	}
}
