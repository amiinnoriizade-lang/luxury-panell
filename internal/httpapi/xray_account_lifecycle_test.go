package httpapi

import (
	"encoding/json"
	"testing"
)

func TestXrayClientRawDisableAndRestorePreservesMetadata(t *testing.T) {
	original := []byte(`{"log":{"loglevel":"warning"},"inbounds":[{"tag":"vless-in","settings":{"clients":[{"id":"123e4567-e89b-12d3-a456-426614174000","email":"account@test","flow":"xtls-rprx-vision","level":7,"metadata":{"source":"external-manager","flags":["keep","all"]}}]}}]}`)
	raw, err := extractXrayClientRaw(original, "vless-in", "123e4567-e89b-12d3-a456-426614174000")
	if err != nil {
		t.Fatalf("extract client: %v", err)
	}

	disabled, err := changeXrayClientRaw(original, "vless-in", nil, "123e4567-e89b-12d3-a456-426614174000")
	if err != nil {
		t.Fatalf("disable client: %v", err)
	}
	clients, err := extractXrayClients(disabled, "vless-in")
	if err != nil {
		t.Fatalf("read disabled clients: %v", err)
	}
	if len(clients) != 0 {
		t.Fatalf("expected no active clients, got %d", len(clients))
	}

	restored, err := changeXrayClientRaw(disabled, "vless-in", raw, "")
	if err != nil {
		t.Fatalf("restore client: %v", err)
	}
	var want, got any
	if err := json.Unmarshal(original, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(restored, &got); err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if string(wantJSON) != string(gotJSON) {
		t.Fatalf("restored Xray config differs from original\\nwant: %s\\ngot:  %s", wantJSON, gotJSON)
	}
}

func TestChangeXrayClientRawRejectsDuplicateAndMissingClient(t *testing.T) {
	config := []byte(`{"inbounds":[{"tag":"in","settings":{"clients":[{"id":"uuid-1","email":"one@test"}]}}]}`)
	duplicate := []byte(`{"id":"uuid-1","email":"one@test"}`)
	if _, err := changeXrayClientRaw(config, "in", duplicate, ""); err == nil {
		t.Fatal("expected duplicate client rejection")
	}
	if _, err := changeXrayClientRaw(config, "in", nil, "missing"); err == nil {
		t.Fatal("expected missing client rejection")
	}
}
