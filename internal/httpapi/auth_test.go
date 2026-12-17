package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword("a deliberately long password with spaces and symbols !@#$%^&*()")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(hash, "a deliberately long password with spaces and symbols !@#$%^&*()") {
		t.Fatal("valid password rejected")
	}
	if verifyPassword(hash, "wrong password") {
		t.Fatal("wrong password accepted")
	}
}

func TestPasswordHashRejectsMalformedHash(t *testing.T) {
	if verifyPassword("not-a-hash", "anything") {
		t.Fatal("malformed hash accepted")
	}
}

func TestRandomTokenIsUnique(t *testing.T) {
	a, err := randomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	b, err := randomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("random tokens collided")
	}
}

func TestLoginThrottleKeyUsesNormalizedUsernameAndRemoteIP(t *testing.T) {
	a := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	a.RemoteAddr = "192.0.2.10:1234"
	b := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	b.RemoteAddr = "192.0.2.10:5678"
	if loginThrottleKey(a, "Admin") != loginThrottleKey(b, " admin ") {
		t.Fatal("same username and IP should share a throttle bucket")
	}
	b.RemoteAddr = "192.0.2.11:5678"
	if loginThrottleKey(a, "Admin") == loginThrottleKey(b, "Admin") {
		t.Fatal("different client IPs must have separate throttle buckets")
	}
}

func TestAPIScopeValidation(t *testing.T) {
	for _, scope := range []string{"panel:read", "nodes:read", "nodes:write", "accounts:read", "accounts:write", "protocols:read", "protocols:write"} {
		if !validAPIScope(scope) {
			t.Errorf("expected supported scope %q", scope)
		}
	}
	for _, scope := range []string{"*", "admin", "nodes:delete", "accounts:*", ""} {
		if validAPIScope(scope) {
			t.Errorf("unexpectedly accepted scope %q", scope)
		}
	}
	if !hasAPIScope([]string{"nodes:read", "accounts:read"}, "nodes:read") {
		t.Fatal("expected exact scope match")
	}
	if hasAPIScope([]string{"nodes:read"}, "nodes:write") {
		t.Fatal("read scope must not grant write permission")
	}
}

func TestLoginThrottleKeyTrustsXRealIPOnlyFromLoopbackProxy(t *testing.T) {
	proxyA := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	proxyA.RemoteAddr = "127.0.0.1:10001"
	proxyA.Header.Set("X-Real-IP", "203.0.113.10")

	proxyB := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	proxyB.RemoteAddr = "127.0.0.1:10002"
	proxyB.Header.Set("X-Real-IP", "203.0.113.11")

	if loginThrottleKey(proxyA, "admin") == loginThrottleKey(proxyB, "admin") {
		t.Fatal("different clients behind the local reverse proxy must have separate throttle buckets")
	}

	direct := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	direct.RemoteAddr = "198.51.100.20:1234"
	direct.Header.Set("X-Real-IP", "203.0.113.10")
	if loginThrottleKey(proxyA, "admin") == loginThrottleKey(direct, "admin") {
		t.Fatal("untrusted X-Real-IP header from a non-loopback peer must be ignored")
	}
}
