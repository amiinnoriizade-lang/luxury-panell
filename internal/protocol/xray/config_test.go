package xray

import (
	"encoding/json"
	"strings"
	"testing"
)

func validTLS() Inbound {
	return Inbound{Tag: "in-vless-443", Listen: "0.0.0.0", Port: 443, Security: SecurityTLS, Certificate: "/etc/ssl/cert.pem", PrivateKey: "/etc/ssl/key.pem", Clients: []Client{{ID: "2f9b4c9d-4c7a-4f4a-9b6f-6e8d4a0f1c22", Email: "customer-1"}}}
}

func TestValidateRejectsDuplicateClientEmailsCaseInsensitively(t *testing.T) {
	in := validTLS()
	in.Clients[0].Email = "client@example.test"
	in.Clients = append(in.Clients, Client{ID: "123e4567-e89b-42d3-a456-426614174001", Email: "CLIENT@example.test"})
	if err := Validate(in); err == nil || !strings.Contains(err.Error(), "duplicate VLESS client email") {
		t.Fatalf("Validate() error = %v, want duplicate VLESS client email", err)
	}
}

func TestBuildVLESSWithTLS(t *testing.T) {
	data, err := BuildConfig(validTLS())
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	in := got["inbounds"].([]any)[0].(map[string]any)
	if in["protocol"] != "vless" || in["port"] != float64(443) {
		t.Fatalf("unexpected inbound: %#v", in)
	}
	if in["settings"].(map[string]any)["decryption"] != "none" {
		t.Fatal("VLESS decryption must be none")
	}
}

func TestBuildVLESSWithReality(t *testing.T) {
	in := validTLS()
	in.Security = SecurityReality
	in.Certificate = ""
	in.PrivateKey = ""
	in.RealityDest = "www.example.com:443"
	in.ServerNames = []string{"www.example.com"}
	in.RealityKey = "test-private-key"
	in.ShortIDs = []string{"a1b2c3d4"}
	data, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "realitySettings") {
		t.Fatal("REALITY settings missing")
	}
}

func TestBuildVLESSWebSocketTransport(t *testing.T) {
	in := validTLS()
	in.Transport = TransportWS
	in.Path = "/edge"
	in.Host = "cdn.example.com"
	data, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	stream := got["inbounds"].([]any)[0].(map[string]any)["streamSettings"].(map[string]any)
	if stream["network"] != "ws" {
		t.Fatalf("unexpected network: %#v", stream["network"])
	}
	ws := stream["wsSettings"].(map[string]any)
	if ws["path"] != "/edge" || ws["headers"].(map[string]any)["Host"] != "cdn.example.com" {
		t.Fatalf("unexpected WebSocket settings: %#v", ws)
	}
}

func TestBuildVLESSGRPCTransport(t *testing.T) {
	in := validTLS()
	in.Transport = TransportGRPC
	in.ServiceName = "edge-service"
	data, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	stream := got["inbounds"].([]any)[0].(map[string]any)["streamSettings"].(map[string]any)
	if stream["network"] != "grpc" || stream["grpcSettings"].(map[string]any)["serviceName"] != "edge-service" {
		t.Fatalf("unexpected gRPC settings: %#v", stream)
	}
}

func TestRejectTransportOptionMismatchAndControlCharacters(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Inbound)
	}{
		{"raw with path", func(in *Inbound) { in.Path = "/edge" }},
		{"websocket with gRPC service", func(in *Inbound) { in.Transport = TransportWS; in.ServiceName = "svc" }},
		{"websocket path without slash", func(in *Inbound) { in.Transport = TransportWS; in.Path = "edge" }},
		{"websocket path newline", func(in *Inbound) { in.Transport = TransportWS; in.Path = "/edge\nInjected: yes" }},
		{"websocket host with space", func(in *Inbound) { in.Transport = TransportWS; in.Host = "bad host" }},
		{"websocket path with backslash", func(in *Inbound) { in.Transport = TransportWS; in.Path = "/edge\\admin" }},
		{"websocket with REALITY", func(in *Inbound) {
			in.Transport = TransportWS
			in.Security = SecurityReality
			in.Certificate = ""
			in.PrivateKey = ""
			in.RealityDest = "example.com:443"
			in.ServerNames = []string{"example.com"}
			in.RealityKey = "private"
			in.ShortIDs = []string{"abcd"}
		}},
		{"grpc with host", func(in *Inbound) { in.Transport = TransportGRPC; in.Host = "cdn.example.com" }},
		{"grpc service slash", func(in *Inbound) { in.Transport = TransportGRPC; in.ServiceName = "bad/service" }},
		{"unknown transport", func(in *Inbound) { in.Transport = "quic" }},
		{"vision flow over websocket", func(in *Inbound) { in.Transport = TransportWS; in.Clients[0].Flow = "xtls-rprx-vision" }},
		{"vision flow over grpc", func(in *Inbound) { in.Transport = TransportGRPC; in.Clients[0].Flow = "xtls-rprx-vision" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validTLS()
			tc.mutate(&in)
			if err := Validate(in); err == nil {
				t.Fatal("expected transport validation error")
			}
		})
	}
}

func TestRejectInvalidInbound(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Inbound)
	}{
		{"bad uuid", func(i *Inbound) { i.Clients[0].ID = "not-a-uuid" }},
		{"bad port", func(i *Inbound) { i.Port = 70000 }},
		{"management API port is reserved", func(i *Inbound) { i.Port = ManagementAPIPort }},
		{"management API tag is reserved", func(i *Inbound) { i.Tag = ManagementAPITag }},
		{"missing cert", func(i *Inbound) { i.Certificate = "" }},
		{"duplicate clients", func(i *Inbound) { i.Clients = append(i.Clients, i.Clients[0]) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validTLS()
			tc.mutate(&in)
			if _, err := BuildConfig(in); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestRejectInvalidRealityShortID(t *testing.T) {
	in := validTLS()
	in.Security = SecurityReality
	in.Certificate = ""
	in.PrivateKey = ""
	in.RealityDest = "www.example.com:443"
	in.ServerNames = []string{"www.example.com"}
	in.RealityKey = "private"
	in.ShortIDs = []string{"xyz"}
	if err := Validate(in); err == nil {
		t.Fatal("expected invalid short ID error")
	}
}

func TestRealityServerNameAllowsLetterR(t *testing.T) {
	in := validTLS()
	in.Security = SecurityReality
	in.Certificate = ""
	in.PrivateKey = ""
	in.RealityDest = "server.example.com:443"
	in.ServerNames = []string{"server.example.com"}
	in.RealityKey = "private"
	in.ShortIDs = []string{"a1b2c3d4"}
	if err := Validate(in); err != nil {
		t.Fatalf("valid server name rejected: %v", err)
	}
}
