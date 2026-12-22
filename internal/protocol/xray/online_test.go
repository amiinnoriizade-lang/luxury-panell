package xray

import (
	"context"
	"os"
	"path/filepath"
	"testing"\n\t"time"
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

func TestUserTrafficRatesCalculatesPerUserByteRates(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "xray")
	counterFile := filepath.Join(dir, "counters.json")
	if err := os.WriteFile(counterFile, []byte(`{"stat":[{"name":"user>>>alice>>>traffic>>>uplink","value":"1000"},{"name":"user>>>alice>>>traffic>>>downlink","value":"2000"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncat " + counterFile + "\n"
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	manager := Manager{BinaryPath: binary}
	if rates, ready, err := manager.UserTrafficRates(context.Background()); err != nil || ready || len(rates) != 0 {
		t.Fatalf("first sample = %#v, ready=%v, err=%v", rates, ready, err)
	}
	if err := os.WriteFile(counterFile, []byte(`{"stat":[{"name":"user>>>alice>>>traffic>>>uplink","value":"3000"},{"name":"user>>>alice>>>traffic>>>downlink","value":"6000"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	// The interval is deliberately long enough to make rate assertions stable.
	trafficSnapshots.Lock()
	previous := trafficSnapshots.byBinary[binary]
	previous.at = previous.at.Add(-2 * time.Second)
	trafficSnapshots.byBinary[binary] = previous
	trafficSnapshots.Unlock()
	rates, ready, err := manager.UserTrafficRates(context.Background())
	if err != nil || !ready {
		t.Fatalf("second sample ready=%v err=%v", ready, err)
	}
	got, ok := rates["alice"]
	if !ok || got.UploadBytesPerSecond < 900 || got.DownloadBytesPerSecond < 1900 {
		t.Fatalf("unexpected Alice rates: %#v (present=%v)", got, ok)
	}
}
