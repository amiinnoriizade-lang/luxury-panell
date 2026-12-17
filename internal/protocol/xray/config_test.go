package xray

import (
	"encoding/json"
	"strings"
	"testing"
)

func validTLS() Inbound {
	return Inbound{Tag: "in-vless-443", Listen: "0.0.0.0", Port: 443, Security: SecurityTLS, Certificate: "/etc/ssl/cert.pem", PrivateKey: "/etc/ssl/key.pem", Clients: []Client{{ID: "2f9b4c9d-4c7a-4f4a-9b6f-6e8d4a0f1c22", Email: "customer-1"}}}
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

func TestRejectInvalidInbound(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Inbound)
	}{
		{"bad uuid", func(i *Inbound) { i.Clients[0].ID = "not-a-uuid" }},
		{"bad port", func(i *Inbound) { i.Port = 70000 }},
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
