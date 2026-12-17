package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("LUXURY_LISTEN_HOST", "")
	t.Setenv("LUXURY_LISTEN_PORT", "")
	t.Setenv("LUXURY_DATABASE_URL", "")
	t.Setenv("LUXURY_SETUP_TOKEN", "")
	t.Setenv("LUXURY_COOKIE_SECURE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddress != "127.0.0.1:8787" {
		t.Fatalf("ListenAddress = %q", cfg.ListenAddress)
	}
	if cfg.DatabaseURL != "" || cfg.SetupToken != "" || !cfg.SecureCookies {
		t.Fatal("unexpected optional defaults")
	}
}
func TestLoadRejectsInvalidPort(t *testing.T) {
	t.Setenv("LUXURY_LISTEN_PORT", "70000")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid port error")
	}
}
func TestLoadDatabaseAndCookieSettings(t *testing.T) {
	t.Setenv("LUXURY_DATABASE_URL", "postgres://localhost/luxury")
	t.Setenv("LUXURY_SETUP_TOKEN", "secret")
	t.Setenv("LUXURY_COOKIE_SECURE", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL == "" || cfg.SetupToken != "secret" || !cfg.SecureCookies {
		t.Fatal("environment settings were not loaded")
	}
}
