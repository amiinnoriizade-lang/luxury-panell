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

// realCoreServiceRunner lets Manager.Apply exercise its real config validation,
// atomic file replacement and service-restart sequence without touching the
// host systemd manager. The restarted child is the pinned Xray executable.
type realCoreServiceRunner struct {
	binary, config string
	apiPort        int
	cmd            *exec.Cmd
	exited         chan struct{}
	processErr     error
}

func (r *realCoreServiceRunner) stop() error {
	if r.cmd == nil || r.cmd.Process == nil {
		return nil
	}
	_ = r.cmd.Process.Kill()
	if r.exited != nil {
		<-r.exited
	}
	r.cmd, r.exited, r.processErr = nil, nil, nil
	return nil
}

func (r *realCoreServiceRunner) start(ctx context.Context) error {
	if err := r.stop(); err != nil {
		return err
	}
	r.cmd = exec.CommandContext(ctx, r.binary, "run", "-config", r.config)
	if err := r.cmd.Start(); err != nil {
		return err
	}
	r.exited = make(chan struct{})
	r.processErr = nil
	go func() {
		r.processErr = r.cmd.Wait()
		close(r.exited)
	}()
	address := fmt.Sprintf("127.0.0.1:%d", r.apiPort)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-r.exited:
			return fmt.Errorf("Xray exited before API startup: %w", r.processErr)
		default:
		}
		conn, err := net.DialTimeout("tcp", address, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			// A listening socket can precede gRPC service registration.
			// Wait until the actual StatsService responds before declaring
			// the restarted core healthy.
			probe := Manager{APIAddress: address}
			if _, probeErr := probe.OnlineUsers(ctx); probeErr == nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("Xray API did not listen on %s", address)
}

func (r *realCoreServiceRunner) Run(ctx context.Context, name string, args ...string) error {
	if name == r.binary {
		return exec.CommandContext(ctx, name, args...).Run()
	}
	if name != "systemctl" || len(args) == 0 || args[len(args)-1] != ServiceName {
		return fmt.Errorf("unexpected command: %s %v", name, args)
	}
	switch args[0] {
	case "restart":
		return r.start(ctx)
	case "is-active":
		if r.cmd == nil {
			return fmt.Errorf("Xray process is not running")
		}
		select {
		case <-r.exited:
			return fmt.Errorf("Xray process exited: %w", r.processErr)
		default:
			return nil
		}
	default:
		return fmt.Errorf("unexpected systemctl operation: %v", args)
	}
}

// TestRealCoreApplyKeepsManagedClientsAcrossRestart verifies the complete
// durable path: Manager.Apply validates and installs a real Xray config,
// starts the real core, and a client present in that config remains manageable
// after another real-core restart. Runtime-only HandlerService mutations are
// intentionally not treated as durable storage.
func TestRealCoreApplyKeepsManagedClientsAcrossRestart(t *testing.T) {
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
	const tag = "integration-vless"
	const email = "persisted-client@luxury.local"
	const clientID = "123e4567-e89b-42d3-a456-426614174001"
	config := fmt.Sprintf(`{
		"log":{"loglevel":"warning"},
		"api":{"tag":"luxury-api","services":["HandlerService","StatsService"]},
		"stats":{},
		"policy":{"levels":{"0":{"statsUserOnline":true,"statsUserUplink":true,"statsUserDownlink":true}}},
		"routing":{"rules":[{"type":"field","inboundTag":["luxury-api"],"outboundTag":"luxury-api"}]},
		"inbounds":[
			{"tag":"luxury-api","listen":"127.0.0.1","port":%d,"protocol":"dokodemo-door","settings":{"address":"127.0.0.1","port":%d,"network":"tcp"}},
			{"tag":%q,"listen":"127.0.0.1","port":%d,"protocol":"vless","settings":{"clients":[{"id":%q,"email":%q}],"decryption":"none"},"streamSettings":{"network":"tcp"}}
		],
		"outbounds":[{"tag":"luxury-api","protocol":"freedom","settings":{}},{"tag":"direct","protocol":"freedom","settings":{}}]
	}`, apiPort, apiPort, tag, inboundPort, clientID, email)
	runner := &realCoreServiceRunner{binary: binary, config: configPath, apiPort: apiPort}
	manager := Manager{BinaryPath: binary, ConfigPath: configPath, APIAddress: fmt.Sprintf("127.0.0.1:%d", apiPort), Runner: runner}
	t.Cleanup(func() { _ = runner.stop() })

	if err := manager.Apply(context.Background(), []byte(config)); err != nil {
		t.Fatalf("apply real Xray config: %v", err)
	}
	if err := manager.RemoveClient(context.Background(), tag, email); err != nil {
		t.Fatalf("remove configured client through real HandlerService: %v", err)
	}
	// The API removal above changes runtime state only. The canonical file is
	// still the desired state; restart must restore the client from that file.
	if err := runner.Run(context.Background(), "systemctl", "restart", ServiceName); err != nil {
		t.Fatalf("restart real Xray core: %v", err)
	}
	// Adding the same identity must fail if the client was restored from the
	// canonical config. If it succeeds, the restart lost the configured client.
	if err := manager.AddVLESSClient(context.Background(), tag, email, clientID, ""); err == nil {
		_ = manager.RemoveClient(context.Background(), tag, email)
		t.Fatal("client was not restored from durable config after restart")
	}
	if _, err := manager.UserTrafficTotals(context.Background()); err != nil {
		t.Fatalf("query real StatsService after restart: %v", err)
	}
}
