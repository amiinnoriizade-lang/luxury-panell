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
	return Config{ListenAddress: net.JoinHostPort(host, strconv.Itoa(port))}, nil
}
