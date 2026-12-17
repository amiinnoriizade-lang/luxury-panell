package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("LUXURY_LISTEN_HOST", "")
	t.Setenv("LUXURY_LISTEN_PORT", "")
	t.Setenv("LUXURY_DATABASE_URL", "")
	t.Setenv("LUXURY_SETUP_TOKEN", "")
	t.Setenv("LUXURY_MASTER_KEY", "")
	t.Setenv("LUXURY_COOKIE_SECURE", "")
	t.Setenv("LUXURY_WEB_PATH", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddress != "127.0.0.1:8787" {
		t.Fatalf("ListenAddress = %q", cfg.ListenAddress)
	}
	if cfg.WebPath != "/" {
		t.Fatalf("WebPath = %q, want /", cfg.WebPath)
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

func TestLoadDatabaseCookieAndWebPathSettings(t *testing.T) {
	t.Setenv("LUXURY_DATABASE_URL", "postgres://localhost/luxury")
	t.Setenv("LUXURY_MASTER_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	t.Setenv("LUXURY_SETUP_TOKEN", "secret")
	t.Setenv("LUXURY_COOKIE_SECURE", "true")
	t.Setenv("LUXURY_WEB_PATH", "/admin/panel")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL == "" || cfg.SetupToken != "secret" || !cfg.SecureCookies {
		t.Fatal("environment settings were not loaded")
	}
	if cfg.WebPath != "/admin/panel/" {
		t.Fatalf("WebPath = %q", cfg.WebPath)
	}
}

func TestNormalizeWebPathRejectsUnsafePaths(t *testing.T) {
	for _, path := range []string{
		"admin", "/admin//panel", "/../admin", "/admin/..", "/admin%2fother",
		"/admin?next=/", "/admin\\other", "/admin/with space",
	} {
		if _, err := normalizeWebPath(path); err == nil {
			t.Errorf("normalizeWebPath(%q) unexpectedly succeeded", path)
		}
	}
}

func TestNormalizeWebPathRootAndTrailingSlash(t *testing.T) {
	for input, want := range map[string]string{
		"":                  "/",
		"/":                 "/",
		"/amin":             "/amin/",
		"/amin/":            "/amin/",
		"/admin_1/panel.v2": "/admin_1/panel.v2/",
	} {
		got, err := normalizeWebPath(input)
		if err != nil {
			t.Fatalf("normalizeWebPath(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("normalizeWebPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLoadRequiresValidMasterKeyWithDatabase(t *testing.T) {
	t.Setenv("LUXURY_DATABASE_URL", "postgres://localhost/luxury")
	t.Setenv("LUXURY_MASTER_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("database configuration without a master key must fail")
	}
	t.Setenv("LUXURY_MASTER_KEY", "not-hex")
	if _, err := Load(); err == nil {
		t.Fatal("malformed master key must fail")
	}
	t.Setenv("LUXURY_MASTER_KEY", "0123456789abcdef")
	if _, err := Load(); err == nil {
		t.Fatal("short master key must fail")
	}
	t.Setenv("LUXURY_MASTER_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if _, err := Load(); err != nil {
		t.Fatalf("valid 32-byte master key rejected: %v", err)
	}
}
