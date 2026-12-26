package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
)

func TestChangeXrayClientsPreservesUnknownClientFields(t *testing.T) {
	const originalID = "123e4567-e89b-12d3-a456-426614174000"
	const addedID = "123e4567-e89b-12d3-a456-426614174001"
	config := []byte(`{
		"log":{"loglevel":"warning"},
		"inbounds":[{
			"tag":"vless-main",
			"settings":{"clients":[{
				"id":"` + originalID + `",
				"email":"original@example.test",
				"flow":"xtls-rprx-vision",
				"level":7,
				"metadata":{"source":"external-manager","flags":["keep","all"]}
			}]}
		}]
	}`)

	updated, clients, err := changeXrayClients(config, "vless-main", &xrayClientDTO{
		ID: addedID, Email: "added@example.test",
	}, "")
	if err != nil {
		t.Fatalf("add client: %v", err)
	}
	if len(clients) != 2 {
		t.Fatalf("got %d clients after add, want 2", len(clients))
	}
	assertXrayClientMetadata(t, updated, originalID)

	updated, clients, err = changeXrayClients(updated, "vless-main", nil, addedID)
	if err != nil {
		t.Fatalf("delete client: %v", err)
	}
	if len(clients) != 1 || clients[0].ID != originalID {
		t.Fatalf("unexpected clients after delete: %+v", clients)
	}
	assertXrayClientMetadata(t, updated, originalID)
}

func assertXrayClientMetadata(t *testing.T, config []byte, clientID string) {
	t.Helper()
	var root struct {
		Inbounds []struct {
			Settings struct {
				Clients []map[string]json.RawMessage `json:"clients"`
			} `json:"settings"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(config, &root); err != nil {
		t.Fatalf("decode updated config: %v", err)
	}
	for _, client := range root.Inbounds[0].Settings.Clients {
		var id string
		if err := json.Unmarshal(client["id"], &id); err != nil {
			t.Fatalf("decode client id: %v", err)
		}
		if id != clientID {
			continue
		}
		var level int
		if err := json.Unmarshal(client["level"], &level); err != nil || level != 7 {
			t.Fatalf("client level was not preserved: value=%d error=%v", level, err)
		}
		var metadata struct {
			Source string   `json:"source"`
			Flags  []string `json:"flags"`
		}
		if err := json.Unmarshal(client["metadata"], &metadata); err != nil {
			t.Fatalf("decode client metadata: %v", err)
		}
		if metadata.Source != "external-manager" || len(metadata.Flags) != 2 || metadata.Flags[0] != "keep" || metadata.Flags[1] != "all" {
			t.Fatalf("client metadata changed: %+v", metadata)
		}
		return
	}
	t.Fatalf("client %s not found in updated config", clientID)
}

func TestXrayManagementAPIOutboundUsesReservedTagAndFreedomProtocol(t *testing.T) {
	var outbound struct {
		Tag      string         `json:"tag"`
		Protocol string         `json:"protocol"`
		Settings map[string]any `json:"settings"`
	}
	if err := json.Unmarshal(xrayManagementAPIOutbound(), &outbound); err != nil {
		t.Fatalf("decode management API outbound: %v", err)
	}
	if outbound.Tag != xray.ManagementAPITag || outbound.Protocol != "freedom" {
		t.Fatalf("unexpected management API outbound: %+v", outbound)
	}
	if outbound.Settings == nil {
		t.Fatal("management API outbound settings must be an object")
	}
}
