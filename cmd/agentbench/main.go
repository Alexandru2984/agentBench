package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Alexandru2984/agentbench/internal/api"
	"github.com/Alexandru2984/agentbench/internal/config"
	"github.com/Alexandru2984/agentbench/internal/store"
	"github.com/Alexandru2984/agentbench/web"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	startupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	database, err := store.Open(startupCtx, cfg.DatabaseURL, cfg.MaxDBConnections)
	cancel()
	if err != nil {
		logger.Error("database initialization failed", "error", err)
		os.Exit(1)
	}
	defer database.Close()
	var assets fs.FS
	if dist, err := web.Dist(); err == nil {
		assets = dist
	}
	server := api.New(cfg, database, logger, assets)
	defer server.Close(context.Background())
	if cfg.BootstrapEmail != "" && cfg.BootstrapPassword != "" {
		bootstrapCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, created, err := server.BootstrapOwner(bootstrapCtx, cfg.BootstrapEmail, cfg.BootstrapPassword)
		cancel()
		if err != nil {
			logger.Error("owner bootstrap failed", "error", err)
			os.Exit(1)
		}
		if created {
			logger.Info("initial owner account created")
		}
	}
	httpServer := &http.Server{Addr: cfg.Listen, Handler: server, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32 * 1024}
	go func() {
		logger.Info("AgentBench listening", "address", cfg.Listen, "environment", cfg.Environment)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	logger.Info("shutdown requested")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
