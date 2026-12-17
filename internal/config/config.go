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
	secure := !strings.EqualFold(strings.TrimSpace(os.Getenv("LUXURY_COOKIE_SECURE")), "false")
	return Config{ListenAddress: net.JoinHostPort(host, strconv.Itoa(port)), DatabaseURL: strings.TrimSpace(os.Getenv("LUXURY_DATABASE_URL")), SetupToken: strings.TrimSpace(os.Getenv("LUXURY_SETUP_TOKEN")), SecureCookies: secure}, nil
}
