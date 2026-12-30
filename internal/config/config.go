package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppEnv           string
	HTTPAddr         string
	LogLevel         slog.Level
	EVMRPCURL        string
	ExpectedChainID  uint64
	Confirmations    uint64
	PollInterval     time.Duration
	DatabaseURL      string
	DatabaseMaxConns int32
}

func Load() (Config, error) {
	var c Config
	c.AppEnv = env("APP_ENV", "development")
	c.HTTPAddr = env("HTTP_ADDR", "127.0.0.1:8080")
	c.EVMRPCURL = env("EVM_RPC_URL", "http://127.0.0.1:8545")
	c.DatabaseURL = env("DATABASE_URL", "postgres://gochain:gochain_dev_password@localhost:5432/gochain?sslmode=disable")

	chainID, err := strconv.ParseUint(env("EVM_EXPECTED_CHAIN_ID", "31337"), 10, 64)
	if err != nil || (chainID != 31337 && chainID != 11155111) {
		return c, fmt.Errorf("expected Anvil or Sepolia chain ID")
	}
	c.ExpectedChainID = chainID

	conf, err := strconv.ParseUint(env("EVM_CONFIRMATIONS", "2"), 10, 64)
	if err != nil || conf < 1 {
		return c, fmt.Errorf("invalid confirmation depth")
	}
	c.Confirmations = conf

	c.PollInterval, err = time.ParseDuration(env("EVM_POLL_INTERVAL", "5s"))
	if err != nil || c.PollInterval <= 0 {
		return c, fmt.Errorf("invalid EVM_POLL_INTERVAL")
	}

	maxConns, err := strconv.ParseInt(env("DATABASE_MAX_CONNS", "10"), 10, 32)
	if err != nil || maxConns < 1 {
		return c, fmt.Errorf("invalid DATABASE_MAX_CONNS")
	}
	c.DatabaseMaxConns = int32(maxConns)

	switch env("LOG_LEVEL", "info") {
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "warn":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		c.LogLevel = slog.LevelInfo
	}
	return c, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
