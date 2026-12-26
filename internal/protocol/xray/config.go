package xray

import (
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
)

type Security string

type Transport string

const (
	SecurityTLS     Security = "tls"
	SecurityReality Security = "reality"

	TransportRaw  Transport = "raw"
	TransportWS   Transport = "ws"
	TransportGRPC Transport = "grpc"

	// ManagementAPITag and ManagementAPIPort are reserved for the loopback-only
	// Xray HandlerService/StatsService endpoint managed by LUXURY PANEL.
	ManagementAPITag  = "luxury-api-in"
	ManagementAPIPort = 10085
)

type Client struct {
	ID    string
	Email string
	Flow  string
}

type Inbound struct {
	Tag         string
	Listen      string
	Port        int
	Security    Security
	Transport   Transport
	Path        string
	Host        string
	ServiceName string
	Clients     []Client
	Certificate string
	PrivateKey  string
	RealityDest string
	ServerNames []string
	RealityKey  string
	ShortIDs    []string
}

var uuidPattern = regexp.MustCompile("(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
var shortIDPattern = regexp.MustCompile("(?i)^[0-9a-f]{0,16}$")

func BuildConfig(in Inbound) ([]byte, error) {
	if err := Validate(in); err != nil {
		return nil, err
	}
	listen := strings.TrimSpace(in.Listen)
	if listen == "" {
		listen = "0.0.0.0"
	}
	transport := in.Transport
	if transport == "" {
		transport = TransportRaw
	}
	stream := map[string]any{"network": string(transport), "security": string(in.Security)}
	switch transport {
	case TransportWS:
		ws := map[string]any{}
		if in.Path != "" {
			ws["path"] = in.Path
		}
		if in.Host != "" {
			ws["headers"] = map[string]string{"Host": in.Host}
		}
		stream["wsSettings"] = ws
	case TransportGRPC:
		grpc := map[string]any{"multiMode": false}
		if in.ServiceName != "" {
			grpc["serviceName"] = in.ServiceName
		}
		stream["grpcSettings"] = grpc
	}
	if in.Security == SecurityTLS {
		stream["tlsSettings"] = map[string]any{"certificates": []any{map[string]any{"usage": "encipherment", "certificateFile": []string{in.Certificate}, "keyFile": in.PrivateKey}}}
	} else {
		stream["realitySettings"] = map[string]any{"show": false, "dest": in.RealityDest, "serverNames": in.ServerNames, "privateKey": in.RealityKey, "shortIds": in.ShortIDs}
	}
	clients := make([]map[string]string, 0, len(in.Clients))
	for _, c := range in.Clients {
		item := map[string]string{"id": c.ID, "email": c.Email}
		if c.Flow != "" {
			item["flow"] = c.Flow
		}
		clients = append(clients, item)
	}
	cfg := map[string]any{
		"log": map[string]string{"loglevel": "warning"},
		"inbounds": []any{map[string]any{
			"tag": in.Tag, "listen": listen, "port": in.Port, "protocol": "vless",
			"settings":       map[string]any{"clients": clients, "decryption": "none"},
			"streamSettings": stream,
		}},
		"outbounds": []any{
			map[string]any{"tag": "direct", "protocol": "freedom", "settings": map[string]any{}},
			map[string]any{"tag": "blocked", "protocol": "blackhole", "settings": map[string]any{}},
		},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode Xray config: %w", err)
	}
	return data, nil
}

func Validate(in Inbound) error {
	if strings.TrimSpace(in.Tag) == "" || strings.ContainsAny(in.Tag, "\r\n\x00") {
		return fmt.Errorf("inbound tag is required and must be a single line")
	}
	if in.Port < 1 || in.Port > 65535 {
		return fmt.Errorf("inbound port must be between 1 and 65535")
	}
	if in.Port == ManagementAPIPort {
		return fmt.Errorf("inbound port is reserved for the Xray management API")
	}
	if in.Tag == ManagementAPITag {
		return fmt.Errorf("inbound tag is reserved for the Xray management API")
	}
	if in.Listen != "" && net.ParseIP(strings.TrimSpace(in.Listen)) == nil {
		return fmt.Errorf("listen must be an IP address")
	}
	transport := in.Transport
	if transport == "" {
		transport = TransportRaw
	}
	switch transport {
	case TransportRaw:
		if in.Path != "" || in.Host != "" || in.ServiceName != "" {
			return fmt.Errorf("raw transport does not accept path, host or service name")
		}
	case TransportWS:
		if in.Security == SecurityReality {
			return fmt.Errorf("REALITY is not supported with WebSocket transport")
		}
		if in.ServiceName != "" {
			return fmt.Errorf("WebSocket transport does not accept a gRPC service name")
		}
		if in.Path != "" && (!strings.HasPrefix(in.Path, "/") || strings.ContainsAny(in.Path, " \\\r\n\x00")) {
			return fmt.Errorf("WebSocket path must begin with / and contain no control characters")
		}
		if strings.ContainsAny(in.Host, " /\\\r\n\x00") {
			return fmt.Errorf("invalid WebSocket Host header")
		}
	case TransportGRPC:
		if in.Path != "" || in.Host != "" {
			return fmt.Errorf("gRPC transport does not accept WebSocket path or Host")
		}
		if strings.ContainsAny(in.ServiceName, "/\\\r\n\x00") {
			return fmt.Errorf("invalid gRPC service name")
		}
	default:
		return fmt.Errorf("unsupported Xray transport")
	}
	if len(in.Clients) == 0 {
		return fmt.Errorf("at least one VLESS client is required")
	}
	seen := map[string]bool{}
	seenEmails := map[string]bool{}
	for _, c := range in.Clients {
		if !uuidPattern.MatchString(c.ID) {
			return fmt.Errorf("client ID must be a valid UUID")
		}
		if strings.TrimSpace(c.Email) == "" || strings.ContainsAny(c.Email, "\r\n\x00") {
			return fmt.Errorf("client email identifier is required")
		}
		key := strings.ToLower(c.ID)
		if seen[key] {
			return fmt.Errorf("duplicate VLESS client ID")
		}
		seen[key] = true
		emailKey := strings.ToLower(strings.TrimSpace(c.Email))
		if seenEmails[emailKey] {
			return fmt.Errorf("duplicate VLESS client email")
		}
		seenEmails[emailKey] = true
		if c.Flow != "" && c.Flow != "xtls-rprx-vision" {
			return fmt.Errorf("unsupported VLESS flow")
		}
		if c.Flow == "xtls-rprx-vision" && transport != TransportRaw {
			return fmt.Errorf("xtls-rprx-vision flow requires raw TCP transport")
		}
	}
	switch in.Security {
	case SecurityTLS:
		if strings.TrimSpace(in.Certificate) == "" || strings.TrimSpace(in.PrivateKey) == "" {
			return fmt.Errorf("TLS certificate and private key paths are required")
		}
	case SecurityReality:
		if transport != TransportRaw && transport != TransportGRPC {
			return fmt.Errorf("REALITY requires raw or gRPC transport")
		}
		if host, port, err := net.SplitHostPort(in.RealityDest); err != nil || host == "" || port == "" {
			return fmt.Errorf("REALITY destination must include host and port")
		}
		if len(in.ServerNames) == 0 {
			return fmt.Errorf("at least one REALITY server name is required")
		}
		for _, n := range in.ServerNames {
			if strings.TrimSpace(n) == "" || strings.ContainsAny(n, " /\\\r\n") {
				return fmt.Errorf("invalid REALITY server name")
			}
		}
		if strings.TrimSpace(in.RealityKey) == "" {
			return fmt.Errorf("REALITY private key is required")
		}
		if len(in.ShortIDs) == 0 {
			return fmt.Errorf("at least one REALITY short ID is required")
		}
		for _, id := range in.ShortIDs {
			if !shortIDPattern.MatchString(id) || len(id)%2 != 0 {
				return fmt.Errorf("REALITY short IDs must be even-length hexadecimal strings up to 16 characters")
			}
		}
	default:
		return fmt.Errorf("unsupported Xray security mode")
	}
	return nil
}
