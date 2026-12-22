package xray

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeFakeXray(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "xray")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOnlineReturnsTrueFromStatsAPI(t *testing.T) {
	binary := writeFakeXray(t, "printf '%s' '{\"stat\":{\"name\":\"user>>>u@example.com>>>online\",\"value\":1}}'\n")
	manager := Manager{BinaryPath: binary}
	online, err := manager.Online(context.Background(), "u@example.com")
	if err != nil || !online {
		t.Fatalf("Online() = %v, %v; want true, nil", online, err)
	}
}

func TestOnlineTreatsMissingOnlineCounterAsOffline(t *testing.T) {
	binary := writeFakeXray(t, "echo 'failed to get stats: user not found' >&2\nexit 1\n")
	manager := Manager{BinaryPath: binary}
	online, err := manager.Online(context.Background(), "u@example.com")
	if err != nil || online {
		t.Fatalf("Online() = %v, %v; want false, nil", online, err)
	}
}

func TestOnlineRejectsUnsafeEmail(t *testing.T) {
	manager := Manager{BinaryPath: "/bin/true"}
	if _, err := manager.Online(context.Background(), "user\n--server=attacker"); err == nil {
		t.Fatal("expected control-character rejection")
	}
}
