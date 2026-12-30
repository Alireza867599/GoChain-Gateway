package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Alireza867599/gochain-gateway/internal/api"
	"github.com/Alireza867599/gochain-gateway/internal/config"
	"github.com/Alireza867599/gochain-gateway/internal/evm"
	"github.com/Alireza867599/gochain-gateway/internal/service"
	"github.com/Alireza867599/gochain-gateway/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	token := os.Getenv("API_TOKEN")
	if (cfg.ExpectedChainID == 11155111 || token != "") && len(token) < 24 {
		logger.Error("invalid API_TOKEN (minimum 24 characters, required on Sepolia)")
		os.Exit(1)
	}
	start, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	db, err := store.Open(start, cfg.DatabaseURL, cfg.DatabaseMaxConns, cfg.ExpectedChainID)
	if err != nil {
		logger.Error("database startup failed")
		os.Exit(1)
	}
	defer db.Close()

	chain, err := evm.Dial(start, cfg.EVMRPCURL, cfg.ExpectedChainID)
	if err != nil {
		logger.Error("connect EVM RPC", "error", err)
		os.Exit(1)
	}
	defer chain.Close()

	txService := &service.Service{Chain: chain, DB: db, Depth: cfg.Confirmations, Interval: cfg.PollInterval}
	wake := make(chan struct{}, 1)
	if url := os.Getenv("EVM_WS_URL"); url != "" {
		go chain.Watch(ctx, url, wake)
	}
	stopped := make(chan struct{})
	go func() { defer close(stopped); txService.Run(ctx, wake) }()
	handler := api.Handler(txService, token)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("HTTP server listening", "addr", cfg.HTTPAddr, "chain_id", cfg.ExpectedChainID)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP shutdown", "error", err)
	}
	<-stopped
}
