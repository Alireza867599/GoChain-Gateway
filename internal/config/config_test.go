package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	keys := []string{"APP_ENV", "HTTP_ADDR", "EVM_RPC_URL", "EVM_EXPECTED_CHAIN_ID", "EVM_CONFIRMATIONS", "EVM_POLL_INTERVAL", "DATABASE_URL", "DATABASE_MAX_CONNS", "LOG_LEVEL"}
	for _, k := range keys {
		old, ok := os.LookupEnv(k)
		_ = os.Unsetenv(k)
		defer func(k, old string, ok bool) {
			if ok {
				_ = os.Setenv(k, old)
			} else {
				_ = os.Unsetenv(k)
			}
		}(k, old, ok)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.ExpectedChainID != 31337 {
		t.Fatalf("expected local chain id 31337, got %d", c.ExpectedChainID)
	}
	if c.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("unexpected HTTP addr %s", c.HTTPAddr)
	}
}
