package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ActionConfig struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Cmd   string `json:"cmd"`
}

type AppConfig struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Dir           string         `json:"dir"`
	EnvFile       string         `json:"envFile"`
	LogFile       string         `json:"logFile"`
	HealthURL     string         `json:"healthUrl"`
	Branch        string         `json:"branch"`
	RestartAction string         `json:"restartAction,omitempty"`
	Actions       []ActionConfig `json:"actions"`
}

type AppsConfig struct {
	Apps []AppConfig `json:"apps"`
}

type RuntimeConfig struct {
	Addr         string
	Token        string
	ConfigPath   string
	SecureCookie bool
	Apps         []AppConfig
}

// LoadDotEnv loads KEY=VALUE pairs from path into the process environment
// without overwriting variables that are already set.
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

// ExpandPath expands leading "~" or "~/" to the current user's home directory
// and cleans the path.
func ExpandPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		if p == "~" {
			return filepath.Clean(home), nil
		}
		return filepath.Clean(filepath.Join(home, p[2:])), nil
	}
	return filepath.Clean(p), nil
}

// LoadApps reads, validates, and normalizes paths in an apps.json file.
func LoadApps(path string) ([]AppConfig, error) {
	expandedPath, err := ExpandPath(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(expandedPath)
	if err != nil {
		return nil, fmt.Errorf("read apps config %q: %w", expandedPath, err)
	}

	var cfg AppsConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse apps config %q: %w", expandedPath, err)
	}

	seenApps := make(map[string]struct{}, len(cfg.Apps))
	for i := range cfg.Apps {
		app := &cfg.Apps[i]
		app.ID = strings.TrimSpace(app.ID)
		app.Name = strings.TrimSpace(app.Name)
		if app.ID == "" {
			return nil, fmt.Errorf("apps[%d]: id is required", i)
		}
		if _, exists := seenApps[app.ID]; exists {
			return nil, fmt.Errorf("apps[%d]: duplicate app id %q", i, app.ID)
		}
		seenApps[app.ID] = struct{}{}

		if app.Name == "" {
			app.Name = app.ID
		}
		if app.Branch == "" {
			app.Branch = "main"
		}

		if app.Dir != "" {
			if app.Dir, err = ExpandPath(app.Dir); err != nil {
				return nil, fmt.Errorf("app %q dir: %w", app.ID, err)
			}
		}
		if app.EnvFile != "" {
			if app.EnvFile, err = ExpandPath(app.EnvFile); err != nil {
				return nil, fmt.Errorf("app %q envFile: %w", app.ID, err)
			}
		}
		if app.LogFile != "" {
			if app.LogFile, err = ExpandPath(app.LogFile); err != nil {
				return nil, fmt.Errorf("app %q logFile: %w", app.ID, err)
			}
		}

		seenActions := make(map[string]struct{}, len(app.Actions))
		for j := range app.Actions {
			act := &app.Actions[j]
			act.ID = strings.TrimSpace(act.ID)
			act.Label = strings.TrimSpace(act.Label)
			act.Cmd = strings.TrimSpace(act.Cmd)
			if act.ID == "" || act.Cmd == "" {
				return nil, fmt.Errorf("app %q actions[%d]: id and cmd are required", app.ID, j)
			}
			if _, exists := seenActions[act.ID]; exists {
				return nil, fmt.Errorf("app %q: duplicate action id %q", app.ID, act.ID)
			}
			seenActions[act.ID] = struct{}{}
			if act.Label == "" {
				act.Label = act.ID
			}
		}

		// Default restartAction to "restart" if an action with that ID exists.
		if app.RestartAction == "" {
			if _, ok := seenActions["restart"]; ok {
				app.RestartAction = "restart"
			}
		} else if _, ok := seenActions[app.RestartAction]; !ok {
			return nil, fmt.Errorf("app %q: restartAction %q not found in actions", app.ID, app.RestartAction)
		}
	}

	return cfg.Apps, nil
}

// LoadRuntime loads .env (if present), reads environment variables, and loads apps.json.
func LoadRuntime() (*RuntimeConfig, error) {
	if err := LoadDotEnv(".env"); err != nil {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	token := strings.TrimSpace(os.Getenv("PLINLAB_TOKEN"))
	if token == "" {
		return nil, errors.New("PLINLAB_TOKEN is required (set in environment or .env)")
	}

	addr := strings.TrimSpace(os.Getenv("PLINLAB_ADDR"))
	if addr == "" {
		addr = "0.0.0.0:8081"
	}

	cfgPath := strings.TrimSpace(os.Getenv("PLINLAB_CONFIG"))
	if cfgPath == "" {
		cfgPath = "./apps.json"
	}

	secureCookie := strings.EqualFold(strings.TrimSpace(os.Getenv("PLINLAB_SECURE_COOKIE")), "true")

	apps, err := LoadApps(cfgPath)
	if err != nil {
		return nil, err
	}

	return &RuntimeConfig{
		Addr:         addr,
		Token:        token,
		ConfigPath:   cfgPath,
		SecureCookie: secureCookie,
		Apps:         apps,
	}, nil
}

// FindAction returns the whitelisted action for an app by ID.
func (a *AppConfig) FindAction(actionID string) (ActionConfig, bool) {
	for _, act := range a.Actions {
		if act.ID == actionID {
			return act, true
		}
	}
	return ActionConfig{}, false
}
