GO ?= $(shell which go 2>/dev/null || echo /usr/local/go/bin/go)
BIN_DIR := bin
BINARY := $(BIN_DIR)/plinlab
TERMUX_BINARY := $(BIN_DIR)/plinlab-linux-arm64

.PHONY: help web-install web-build build build-termux dev test clean

help:
	@echo "plinlab targets:"
	@echo "  make build         Build web UI and embed into $(BINARY)"
	@echo "  make build-termux  Build web UI and cross-compile ARM64 binary for Termux"
	@echo "  make dev           Run Go backend + Vite dev server with proxy"
	@echo "  make test          Run Go unit tests"
	@echo "  make clean         Remove built binaries and web/dist assets"

web-install:
	@if [ ! -d web/node_modules ]; then npm --prefix web install; fi

web-build: web-install
	npm --prefix web run build

build: web-build
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/plinlab
	@echo "Built $(BINARY)"

build-termux: web-build
	@mkdir -p $(BIN_DIR)
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(TERMUX_BINARY) ./cmd/plinlab
	@echo "Built $(TERMUX_BINARY)"

dev: web-install
	@if [ ! -f .env ]; then echo "Error: .env not found. Run: cp .env.example .env"; exit 1; fi
	@if [ ! -f apps.json ]; then echo "Error: apps.json not found. Run: cp apps.example.json apps.json"; exit 1; fi
	@echo "Starting plinlab backend (:8081) + Vite dev server (:5173) (Ctrl+C to stop)..."
	@trap 'kill 0' EXIT; \
		$(GO) run ./cmd/plinlab & \
		npm --prefix web run dev

test:
	$(GO) test -v ./...

clean:
	rm -rf $(BIN_DIR)
	find web/dist -mindepth 1 ! -name '.gitkeep' -delete
