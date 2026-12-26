package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/plinlab/plinlab/internal/auth"
	"github.com/plinlab/plinlab/internal/config"
	"github.com/plinlab/plinlab/internal/envfile"
	"github.com/plinlab/plinlab/internal/logs"
	"github.com/plinlab/plinlab/internal/runner"
)

type Server struct {
	apps    []config.AppConfig
	appMap  map[string]config.AppConfig
	auth    *auth.Manager
	runner  *runner.Runner
	static  fs.FS
	mux     *http.ServeMux
	started time.Time
}

type AppSummary struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Branch        string                `json:"branch"`
	HasEnv        bool                  `json:"hasEnv"`
	HasLog        bool                  `json:"hasLog"`
	RestartAction string                `json:"restartAction,omitempty"`
	Busy          bool                  `json:"busy"`
	Health        runner.HealthStatus   `json:"health"`
	Git           runner.GitStatus      `json:"git"`
	Actions       []config.ActionConfig `json:"actions"`
}

func New(apps []config.AppConfig, authMgr *auth.Manager, r *runner.Runner, staticFS fs.FS) *Server {
	appMap := make(map[string]config.AppConfig, len(apps))
	for _, a := range apps {
		appMap[a.ID] = a
	}

	s := &Server{
		apps:    apps,
		appMap:  appMap,
		auth:    authMgr,
		runner:  r,
		static:  staticFS,
		mux:     http.NewServeMux(),
		started: time.Now(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Security headers for all responses.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/healthz", s.handleSelfHealth)
	s.mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)

	s.mux.HandleFunc("GET /api/apps", s.requireAuth(s.handleListApps))
	s.mux.HandleFunc("GET /api/apps/{id}/status", s.requireAuth(s.handleAppStatus))
	s.mux.HandleFunc("POST /api/apps/{id}/actions/{actionId}/stream", s.requireAuth(s.handleRunActionStream))
	s.mux.HandleFunc("GET /api/apps/{id}/env", s.requireAuth(s.handleGetEnv))
	s.mux.HandleFunc("PUT /api/apps/{id}/env", s.requireAuth(s.handlePutEnv))
	s.mux.HandleFunc("GET /api/apps/{id}/logs", s.requireAuth(s.handleGetLogs))

	if s.static != nil {
		s.mux.Handle("/", s.staticHandler())
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.IsAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleSelfHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"uptimeSec": int64(time.Since(s.started).Seconds()),
	})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": s.auth.IsAuthenticated(r),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body, 8*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ip := auth.ClientIP(r)
	if err := s.auth.VerifyToken(ip, body.Token); err != nil {
		if errors.Is(err, auth.ErrRateLimited) {
			writeError(w, http.StatusTooManyRequests, err.Error())
			return
		}
		log.Printf("auth: failed login attempt from %s", ip)
		writeError(w, http.StatusUnauthorized, "invalid token")
		return
	}

	s.auth.SetSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	fetchRemote := r.URL.Query().Get("fetch") == "1"
	summaries := make([]AppSummary, len(s.apps))

	var wg sync.WaitGroup
	for i, app := range s.apps {
		wg.Add(1)
		go func(idx int, a config.AppConfig) {
			defer wg.Done()
			summaries[idx] = s.buildSummary(r, a, fetchRemote)
		}(i, app)
	}
	wg.Wait()

	writeJSON(w, http.StatusOK, map[string]any{"apps": summaries})
}

func (s *Server) handleAppStatus(w http.ResponseWriter, r *http.Request) {
	app, ok := s.appMap[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	fetchRemote := r.URL.Query().Get("fetch") == "1"
	writeJSON(w, http.StatusOK, s.buildSummary(r, app, fetchRemote))
}

func (s *Server) buildSummary(r *http.Request, app config.AppConfig, fetchRemote bool) AppSummary {
	var health runner.HealthStatus
	var git runner.GitStatus

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		health = s.runner.CheckHealth(r.Context(), app.HealthURL)
	}()
	go func() {
		defer wg.Done()
		git = s.runner.CheckGit(r.Context(), app, fetchRemote)
	}()
	wg.Wait()

	return AppSummary{
		ID:            app.ID,
		Name:          app.Name,
		Description:   app.Description,
		Branch:        app.Branch,
		HasEnv:        app.EnvFile != "",
		HasLog:        app.LogFile != "",
		RestartAction: app.RestartAction,
		Busy:          s.runner.IsBusy(app.ID),
		Health:        health,
		Git:           git,
		Actions:       app.Actions,
	}
}

func (s *Server) handleRunActionStream(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("id")
	actionID := r.PathValue("actionId")

	app, ok := s.appMap[appID]
	if !ok {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	action, ok := app.FindAction(actionID)
	if !ok {
		writeError(w, http.StatusNotFound, "action not found")
		return
	}
	if s.runner.IsBusy(app.ID) {
		writeError(w, http.StatusConflict, runner.ErrAppBusy.Error())
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	var writeMu sync.Mutex
	sendEvent := func(event string, payload any) {
		data, err := json.Marshal(payload)
		if err != nil {
			return
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		flusher.Flush()
	}

	start := time.Now()
	log.Printf("action: start app=%s action=%s", app.ID, action.ID)
	sendEvent("start", map[string]any{
		"appId":     app.ID,
		"actionId":  action.ID,
		"label":     action.Label,
		"startedAt": start.UTC().Format(time.RFC3339),
	})

	exitCode, err := s.runner.RunAction(r.Context(), app, action, func(line string) {
		sendEvent("log", map[string]any{"line": line})
	})

	durationMs := time.Since(start).Milliseconds()
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	log.Printf("action: done app=%s action=%s exit=%d durationMs=%d", app.ID, action.ID, exitCode, durationMs)
	sendEvent("done", map[string]any{
		"exitCode":   exitCode,
		"durationMs": durationMs,
		"error":      errMsg,
	})
}

func (s *Server) handleGetEnv(w http.ResponseWriter, r *http.Request) {
	app, ok := s.appMap[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if app.EnvFile == "" {
		writeError(w, http.StatusBadRequest, "envFile is not configured for this app")
		return
	}

	entries, err := envfile.Read(app.EnvFile)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"appId":   app.ID,
		"entries": entries,
	})
}

func (s *Server) handlePutEnv(w http.ResponseWriter, r *http.Request) {
	app, ok := s.appMap[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if app.EnvFile == "" {
		writeError(w, http.StatusBadRequest, "envFile is not configured for this app")
		return
	}

	var body struct {
		Entries []envfile.Entry `json:"entries"`
	}
	if err := decodeJSON(r, &body, 512*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := envfile.Save(app.EnvFile, body.Entries); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	log.Printf("env: updated app=%s keys=%d", app.ID, len(body.Entries))
	writeJSON(w, http.StatusOK, map[string]any{
		"saved": true,
		"count": len(body.Entries),
	})
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	app, ok := s.appMap[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if app.LogFile == "" {
		writeError(w, http.StatusBadRequest, "logFile is not configured for this app")
		return
	}

	lines := logs.DefaultLines
	if raw := r.URL.Query().Get("lines"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			lines = parsed
		}
	}
	level := r.URL.Query().Get("level")
	query := r.URL.Query().Get("q")

	res, err := logs.Tail(app.LogFile, lines, level, query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) staticHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not found")
			return
		}

		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if f, err := s.static.Open(cleanPath); err == nil {
			stat, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !stat.IsDir() {
				if strings.HasPrefix(cleanPath, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}

		// SPA fallback to index.html.
		data, err := fs.ReadFile(s.static, "index.html")
		if err != nil {
			http.Error(w, "UI not built yet. Run `make build` or `npm run dev` in web/.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(data)
	})
}

func decodeJSON(r *http.Request, dst any, maxBytes int64) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
