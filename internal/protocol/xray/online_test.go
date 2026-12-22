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

func TestOnlineUsersReturnsAllActiveEmails(t *testing.T) {
	binary := writeFakeXray(t, "printf '%s' '{\"users\":[\"one@example.com\",\"two@example.com\"]}'\n")
	manager := Manager{BinaryPath: binary}
	users, err := manager.OnlineUsers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0] != "one@example.com" || users[1] != "two@example.com" {
		t.Fatalf("OnlineUsers() = %#v", users)
	}
}

func TestOnlineUsersRejectsRelativeBinaryPath(t *testing.T) {
	manager := Manager{BinaryPath: "xray"}
	if _, err := manager.OnlineUsers(context.Background()); err == nil {
		t.Fatal("expected absolute binary path validation")
	}
}
