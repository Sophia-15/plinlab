package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/plinlab/plinlab/internal/auth"
	"github.com/plinlab/plinlab/internal/config"
	"github.com/plinlab/plinlab/internal/runner"
	"github.com/plinlab/plinlab/internal/server"
	"github.com/plinlab/plinlab/web"
)

func main() {
	cfg, err := config.LoadRuntime()
	if err != nil {
		log.Fatalf("plinlab: config error: %v", err)
	}

	authMgr, err := auth.NewManager(cfg.Token, cfg.SecureCookie)
	if err != nil {
		log.Fatalf("plinlab: auth init error: %v", err)
	}

	distFS, err := web.DistFS()
	if err != nil {
		log.Fatalf("plinlab: embedded UI error: %v", err)
	}

	srv := server.New(cfg.Apps, authMgr, runner.New(), distFS)

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("plinlab listening on http://%s (%d app(s) configured from %s)", cfg.Addr, len(cfg.Apps), cfg.ConfigPath)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("plinlab: server error: %v", err)
	case sig := <-sigCh:
		log.Printf("plinlab: received %s, shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("plinlab: shutdown error: %v", err)
		}
	}
}
