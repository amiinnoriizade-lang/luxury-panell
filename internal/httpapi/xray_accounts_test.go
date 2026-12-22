package httpapi

import (
	"bytes"
	"testing"
)

func TestXrayClientHashIsStableAndNonReversibleIdentifier(t *testing.T) {
	const clientID = "123e4567-e89b-42d3-a456-426614174000"
	first := xrayClientHash(clientID)
	second := xrayClientHash(clientID)
	if len(first) != 32 {
		t.Fatalf("hash length = %d, want 32", len(first))
	}
	if !bytes.Equal(first, second) {
		t.Fatal("same client ID produced different hashes")
	}
	if bytes.Equal(first, []byte(clientID)) {
		t.Fatal("client ID was stored as its own hash")
	}
}

func TestXrayAccountEmailIsStableAndAccountScoped(t *testing.T) {
	first := xrayAccountEmail("123e4567-e89b-42d3-a456-426614174000")
	if first != "account-123e4567e89b42d3a456426614174000@luxury.local" {
		t.Fatalf("unexpected account email: %q", first)
	}
	second := xrayAccountEmail("123e4567-e89b-42d3-a456-426614174001")
	if first == second {
		t.Fatal("different accounts received the same Xray email")
	}
}
