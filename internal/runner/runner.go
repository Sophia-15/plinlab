package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/plinlab/plinlab/internal/config"
)

var ErrAppBusy = errors.New("another action is already running for this app")

type HealthStatus struct {
	Status     string `json:"status"` // "UP", "DOWN", "UNKNOWN"
	HTTPCode   int    `json:"httpCode,omitempty"`
	LatencyMs  int64  `json:"latencyMs,omitempty"`
	Error      string `json:"error,omitempty"`
	CheckedAt  string `json:"checkedAt"`
}

type GitStatus struct {
	Branch          string `json:"branch"`
	Commit          string `json:"commit"`
	CommitMessage   string `json:"commitMessage,omitempty"`
	BehindCount     int    `json:"behindCount"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Dirty           bool   `json:"dirty"`
	Error           string `json:"error,omitempty"`
}

type Runner struct {
	httpClient *http.Client

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func New() *Runner {
	return &Runner{
		httpClient: &http.Client{Timeout: 2500 * time.Millisecond},
		locks:      make(map[string]*sync.Mutex),
	}
}

func (r *Runner) appMutex(appID string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.locks[appID]
	if !ok {
		m = &sync.Mutex{}
		r.locks[appID] = m
	}
	return m
}

// IsBusy reports whether an action is currently running for appID.
func (r *Runner) IsBusy(appID string) bool {
	m := r.appMutex(appID)
	if m.TryLock() {
		m.Unlock()
		return false
	}
	return true
}

// RunAction executes a whitelisted action for app in app.Dir, holding a
// per-app mutex so actions cannot overlap, and streams combined stdout/stderr
// lines to onLine.
func (r *Runner) RunAction(
	ctx context.Context,
	app config.AppConfig,
	action config.ActionConfig,
	onLine func(line string),
) (int, error) {
	m := r.appMutex(app.ID)
	if !m.TryLock() {
		return -1, ErrAppBusy
	}
	defer m.Unlock()

	runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "sh", "-c", action.Cmd)
	if app.Dir != "" {
		cmd.Dir = app.Dir
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return -1, fmt.Errorf("start action %q: %w", action.ID, err)
	}

	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			if onLine != nil {
				onLine(scanner.Text())
			}
		}
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-scanDone
	_ = pr.Close()

	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return -1, waitErr
	}
	return 0, nil
}

// CheckHealth probes an app's configured healthUrl.
func (r *Runner) CheckHealth(ctx context.Context, healthURL string) HealthStatus {
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(healthURL) == "" {
		return HealthStatus{Status: "UNKNOWN", CheckedAt: checkedAt}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return HealthStatus{Status: "DOWN", Error: err.Error(), CheckedAt: checkedAt}
	}

	start := time.Now()
	resp, err := r.httpClient.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return HealthStatus{
			Status:    "DOWN",
			LatencyMs: latency,
			Error:     err.Error(),
			CheckedAt: checkedAt,
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	status := "DOWN"
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		status = "UP"
	}
	return HealthStatus{
		Status:    status,
		HTTPCode:  resp.StatusCode,
		LatencyMs: latency,
		CheckedAt: checkedAt,
	}
}

// CheckGit inspects the git repository at app.Dir. If fetchRemote is true, it
// runs `git fetch --quiet` first to check for newer commits on origin/<branch>.
func (r *Runner) CheckGit(ctx context.Context, app config.AppConfig, fetchRemote bool) GitStatus {
	if app.Dir == "" {
		return GitStatus{Error: "app directory not configured"}
	}

	gitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	branch, err := gitOut(gitCtx, app.Dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return GitStatus{Error: "not a git repository or directory unavailable"}
	}

	commit, _ := gitOut(gitCtx, app.Dir, "rev-parse", "--short", "HEAD")
	msg, _ := gitOut(gitCtx, app.Dir, "log", "-1", "--pretty=%s")
	porcelain, _ := gitOut(gitCtx, app.Dir, "status", "--porcelain")

	if fetchRemote {
		_, _ = gitOut(gitCtx, app.Dir, "fetch", "--quiet", "origin")
	}

	targetBranch := app.Branch
	if targetBranch == "" {
		targetBranch = branch
	}

	behind := 0
	if countStr, err := gitOut(gitCtx, app.Dir, "rev-list", "--count", "HEAD..origin/"+targetBranch); err == nil {
		if n, parseErr := strconv.Atoi(strings.TrimSpace(countStr)); parseErr == nil && n > 0 {
			behind = n
		}
	}

	return GitStatus{
		Branch:          branch,
		Commit:          commit,
		CommitMessage:   msg,
		BehindCount:     behind,
		UpdateAvailable: behind > 0,
		Dirty:           strings.TrimSpace(porcelain) != "",
	}
}

func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
