package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status body = %q, want ok", body["status"])
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security header missing")
	}
}

func TestStatusDoesNotClaimUnimplementedProtocols(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body struct {
		Status       string          `json:"status"`
		Release      string          `json:"release"`
		Database     string          `json:"database"`
		Capabilities map[string]bool `json:"capabilities"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "degraded" {
		t.Errorf("API status = %q, want degraded when database is not configured", body.Status)
	}
	if body.Release != "development" {
		t.Errorf("release = %q, want development", body.Release)
	}
	if body.Database != "not_configured" {
		t.Errorf("database = %q, want not_configured without a database", body.Database)
	}
	for name, enabled := range body.Capabilities {
		if enabled {
			t.Errorf("bootstrap capability %q must not be reported as implemented", name)
		}
	}
}

func TestDashboardRequiresConfiguredDatabase(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("dashboard status=%d, want 503 without database", rec.Code)
	}
}

func TestSetupUnavailableWithoutDatabase(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{SetupToken: "secret"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestEmbeddedDashboardAndUnknownAPI(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	root := httptest.NewRecorder()
	h.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/", nil))
	if root.Code != http.StatusOK {
		t.Fatalf("dashboard status=%d", root.Code)
	}
	if root.Header().Get("Content-Type") != "text/html; charset=utf-8" && root.Header().Get("Content-Type") != "text/html" {
		t.Fatalf("unexpected dashboard content type %q", root.Header().Get("Content-Type"))
	}
	api := httptest.NewRecorder()
	h.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/api/v1/not-implemented", nil))
	if api.Code != http.StatusNotFound {
		t.Fatalf("unknown API status=%d, want 404", api.Code)
	}
}

func TestWebPathMountsDashboardAndAPI(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{WebPath: "/secure/admin/"})

	dashboard := httptest.NewRecorder()
	h.ServeHTTP(dashboard, httptest.NewRequest(http.MethodGet, "/secure/admin/", nil))
	if dashboard.Code != http.StatusOK {
		t.Fatalf("dashboard status=%d, want 200", dashboard.Code)
	}

	status := httptest.NewRecorder()
	h.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/secure/admin/api/v1/status", nil))
	if status.Code != http.StatusOK {
		t.Fatalf("status endpoint=%d, want 200", status.Code)
	}

	outside := httptest.NewRecorder()
	h.ServeHTTP(outside, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if outside.Code != http.StatusNotFound {
		t.Fatalf("unmounted API endpoint=%d, want 404", outside.Code)
	}

	redirect := httptest.NewRecorder()
	h.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, "/secure/admin", nil))
	if redirect.Code != http.StatusPermanentRedirect || redirect.Header().Get("Location") != "/secure/admin/" {
		t.Fatalf("web path redirect status=%d location=%q", redirect.Code, redirect.Header().Get("Location"))
	}
}

func TestHSTSIsEnabledOnlyForSecureCookieDeployment(t *testing.T) {
	secureHandler := New(nil, Dependencies{SecureCookies: true})
	secureResponse := httptest.NewRecorder()
	secureHandler.ServeHTTP(secureResponse, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if got := secureResponse.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Fatalf("secure deployment HSTS=%q", got)
	}

	plainHandler := New(nil, Dependencies{SecureCookies: false})
	plainResponse := httptest.NewRecorder()
	plainHandler.ServeHTTP(plainResponse, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if got := plainResponse.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("non-TLS deployment must not emit HSTS, got %q", got)
	}
}
