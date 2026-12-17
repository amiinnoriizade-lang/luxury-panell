package config

import (
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("LUXURY_LISTEN_HOST", "")
	t.Setenv("LUXURY_LISTEN_PORT", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddress != "127.0.0.1:8787" {
		t.Fatalf("ListenAddress = %q", cfg.ListenAddress)
	}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	t.Setenv("LUXURY_LISTEN_PORT", "70000")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid port error")
	}
}
