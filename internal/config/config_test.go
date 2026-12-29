package config

import (
	"testing"
	"time"
)

func TestLoadRejectsInvalidTrustedProxy(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "not-an-ip")

	if _, err := Load(); err == nil {
		t.Fatal("Load must reject an invalid TRUSTED_PROXIES entry")
	}
}

func TestLoadOrderHold(t *testing.T) {
	t.Setenv("ORDER_HOLD_MINUTES", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OrderHold != 15*time.Minute {
		t.Fatalf("default OrderHold = %v, want 15m", cfg.OrderHold)
	}

	t.Setenv("ORDER_HOLD_MINUTES", "0")
	if _, err := Load(); err == nil {
		t.Fatal("Load must reject a non-positive ORDER_HOLD_MINUTES")
	}
}

func TestLoadParsesTrustedProxies(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8, 192.168.1.10")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Fatalf("got %v, want 2 trusted proxies", cfg.TrustedProxies)
	}
}
