package xray

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func freeTCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// TestRealCoreHandlerAndStatsServices exercises the generated gRPC clients
// against the pinned Xray executable. CI sets LUXURY_XRAY_BINARY after verifying
// the official release archive checksum; local unit runs may omit the binary.
func TestRealCoreHandlerAndStatsServices(t *testing.T) {
	binary := os.Getenv("LUXURY_XRAY_BINARY")
	if binary == "" {
		t.Skip("LUXURY_XRAY_BINARY is not set")
	}
	apiPort, inboundPort := freeTCPPort(t), freeTCPPort(t)
	for apiPort == inboundPort {
		inboundPort = freeTCPPort(t)
	}
	root := t.TempDir()
	configPath := filepath.Join(root, "config.json")
	config := fmt.Sprintf(`{
		"log":{"loglevel":"warning"},
		"api":{"tag":"luxury-api","services":["HandlerService","StatsService"]},
		"stats":{},
		"policy":{"levels":{"0":{"statsUserOnline":true,"statsUserUplink":true,"statsUserDownlink":true}}},
		"routing":{"rules":[{"type":"field","inboundTag":["luxury-api"],"outboundTag":"luxury-api"}]},
		"inbounds":[
			{"tag":"luxury-api","listen":"127.0.0.1","port":%d,"protocol":"dokodemo-door","settings":{"address":"127.0.0.1","port":%d,"network":"tcp"}},
			{"tag":"integration-vless","listen":"127.0.0.1","port":%d,"protocol":"vless","settings":{"clients":[],"decryption":"none"},"streamSettings":{"network":"tcp"}}
		],
		"outbounds":[{"tag":"direct","protocol":"freedom","settings":{}}]
	}`, apiPort, apiPort, inboundPort)
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "run", "-config", configPath)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start real Xray core: %v", err)
	}
	done := make(chan struct{})
	var processErr error
	go func() {
		processErr = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	})

	manager := Manager{BinaryPath: binary, APIAddress: fmt.Sprintf("127.0.0.1:%d", apiPort)}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := manager.OnlineUsers(context.Background()); err == nil {
			break
		}
		select {
		case <-done:
			t.Fatalf("Xray core exited before API became ready: %v", processErr)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("Xray HandlerService/StatsService did not become ready")
		}
		time.Sleep(100 * time.Millisecond)
	}

	const email = "real-core-integration@luxury.local"
	const clientID = "123e4567-e89b-42d3-a456-426614174000"
	if err := manager.AddVLESSClient(context.Background(), "integration-vless", email, clientID, ""); err != nil {
		t.Fatalf("real Xray HandlerService add client: %v", err)
	}
	if err := manager.RemoveClient(context.Background(), "integration-vless", email); err != nil {
		t.Fatalf("real Xray HandlerService remove client: %v", err)
	}
	if _, err := manager.UserTrafficTotals(context.Background()); err != nil {
		t.Fatalf("real Xray StatsService query: %v", err)
	}
}
