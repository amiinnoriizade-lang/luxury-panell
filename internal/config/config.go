package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ListenAddress string
	DatabaseURL   string
	SetupToken    string
	SecureCookies bool
	WebPath       string
}

func Load() (Config, error) {
	host := strings.TrimSpace(os.Getenv("LUXURY_LISTEN_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}
	port := 8787
	if raw := strings.TrimSpace(os.Getenv("LUXURY_LISTEN_PORT")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("LUXURY_LISTEN_PORT must be an integer from 1 to 65535")
		}
		port = parsed
	}
	if strings.Contains(host, ":") && net.ParseIP(host) == nil {
		return Config{}, fmt.Errorf("LUXURY_LISTEN_HOST must be an IP address or hostname without a port")
	}
	webPath, err := normalizeWebPath(os.Getenv("LUXURY_WEB_PATH"))
	if err != nil {
		return Config{}, fmt.Errorf("LUXURY_WEB_PATH: %w", err)
	}
	secure := !strings.EqualFold(strings.TrimSpace(os.Getenv("LUXURY_COOKIE_SECURE")), "false")
	return Config{
		ListenAddress: net.JoinHostPort(host, strconv.Itoa(port)),
		DatabaseURL:   strings.TrimSpace(os.Getenv("LUXURY_DATABASE_URL")),
		SetupToken:    strings.TrimSpace(os.Getenv("LUXURY_SETUP_TOKEN")),
		SecureCookies: secure,
		WebPath:       webPath,
	}, nil
}

func normalizeWebPath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "/" {
		return "/", nil
	}
	if !strings.HasPrefix(value, "/") {
		return "", fmt.Errorf("must begin with /")
	}
	if strings.ContainsAny(value, "?#%\\\r\n\x00") || strings.Contains(value, "//") {
		return "", fmt.Errorf("contains an unsupported character or empty path segment")
	}
	trimmed := strings.Trim(value, "/")
	if trimmed == "" {
		return "/", nil
	}
	segments := strings.Split(trimmed, "/")
	for _, segment := range segments {
		if segment == "." || segment == ".." || segment == "" {
			return "", fmt.Errorf("dot and empty path segments are not allowed")
		}
		for _, r := range segment {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || strings.ContainsRune("-_.~", r)) {
				return "", fmt.Errorf("path segments may contain only letters, numbers, dot, dash, underscore and tilde")
			}
		}
	}
	return "/" + strings.Join(segments, "/") + "/", nil
}
