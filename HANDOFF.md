# plinlab — Project Handoff

## Goal
Build **plinlab**, a lightweight personal homelab control console (mini AWS Console / Coolify) for managing self-hosted apps running on **Termux (Android ARM64)** and **Linux**, starting with **Tempo Chess** (`~/tempo`) and easily extensible to future apps via a single config file.

## Deployment & Access Model
- **Single Go binary** (`./plinlab`) that embeds the built web UI via `//go:embed` — zero runtime dependencies (`node_modules` / `venv`) on Termux, ~5–10 MB RAM idle.
- **Private network only** (never exposed via Cloudflare Tunnel):
  - Accessible over **home Wi-Fi** and **Tailscale** (e.g., `http://<tailscale-ip>:8081`), or locked to `127.0.0.1:8081` for **SSH tunnel** (`ssh -p 8022 -L 8081:127.0.0.1:8081 ...`).
- **Authentication**:
  - Simple token/password login (`PLINLAB_TOKEN` in `.env` or env var) using constant-time comparison (`crypto/subtle`) and an `HttpOnly`, `SameSite=Strict` signed session cookie.
  - Rate-limited login endpoint to prevent brute force on local Wi-Fi.

## Stack
- **Backend**: Go (`net/http` or `chi`), standard library where possible, `//go:embed` for static UI assets.
- **Frontend**: React + TypeScript + Tailwind (Vite) built into `dist/` and embedded into the Go binary (or clean minimal web UI — confirm preference before coding if needed).

## Multi-App Configuration (`apps.json`)
Each managed app is declared in a single config file (e.g., `apps.json`), so adding new apps in the future requires zero code changes:

```json
{
  "apps": [
    {
      "id": "tempo",
      "name": "Tempo Chess",
      "description": "Personal chess training backend (Go + SQLite)",
      "dir": "~/tempo",
      "envFile": "~/tempo/backend/.env",
      "logFile": "~/tempo/backend/tempo-api.log",
      "healthUrl": "http://127.0.0.1:8080/healthz",
      "branch": "main",
      "actions": [
        { "id": "deploy", "label": "Deploy / Update", "cmd": "./backend/scripts/update-backend.sh" },
        { "id": "restart", "label": "Restart", "cmd": "./backend/scripts/update-backend.sh --force" },
        { "id": "seed", "label": "Re-seed DB", "cmd": "./backend/scripts/update-backend.sh --seed" },
        { "id": "backup", "label": "Backup DB", "cmd": "./backend/bin/tempo-backup -db ./backend/data/tempo.db" }
      ]
    }
  ]
}
```

## Core Features (MVP)
1. **App Cards Dashboard**:
   - Live health status (`UP` / `DOWN` via `healthUrl`)
   - Current git commit SHA + branch + check if `origin/<branch>` has newer commits (update available badge)
   - Quick one-click action buttons defined in `apps.json` (`Deploy`, `Restart`, `Backup`, etc.)
2. **Live Action Runner (Streaming Output)**:
   - Clicking an action runs the configured command in the app's `dir` (with a per-app mutex so two deploys can't overlap) and streams stdout/stderr live to the browser (SSE / Server-Sent Events).
   - Never runs arbitrary shell commands from the client — ONLY whitelisted action IDs defined in `apps.json`.
3. **`.env` Editor**:
   - Reads and displays key/value pairs from the app's `envFile`, preserving comments and ordering when saving.
   - Masks secret keys (`*KEY*`, `*SECRET*`, `*TOKEN*`, `*PEPPER*`, `*PASSWORD*`) by default with a reveal toggle.
   - Always enforces `0600` file permissions on save and offers a **Save & Restart** button (ideal for quickly changing `TEMPO_AI_PROVIDER`, `TEMPO_AI_MODEL`, `TEMPO_AI_API_KEY`, etc.).
4. **Log Viewer**:
   - Shows the last N lines of `logFile` (e.g., `tempo-api.log`) with refresh / auto-refresh toggle and simple level filtering.

## Security Guardrails
- No arbitrary command execution endpoint — only predefined action IDs from `apps.json`.
- Path validation so `envFile` and `logFile` are only read/written from paths configured in `apps.json`.
- `.env` writes use atomic temp-file + `chmod 0600` + rename so a crash never corrupts `.env`.
- Never log secret values from `.env` or `PLINLAB_TOKEN`.
- Default bind configurable via `PLINLAB_ADDR` (e.g., `0.0.0.0:8081` for Wi-Fi/Tailscale or `127.0.0.1:8081` for SSH tunnel only).

## Build & Run Targets (`Makefile`)
- `make build` — builds frontend (`npm run build`) + embeds into Go binary (`bin/plinlab`).
- `make build-termux` — cross-compiles `GOOS=linux GOARCH=arm64 CGO_ENABLED=0` for Android/Termux.
- `make dev` — runs Go backend + Vite dev server with proxy for fast local development.
