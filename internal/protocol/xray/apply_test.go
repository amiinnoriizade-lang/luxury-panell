package xray

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	calls       []string
	failRestart bool
	failActive  bool
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	call := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, call)
	if name == "systemctl" && len(args) > 0 {
		if args[0] == "restart" && f.failRestart {
			f.failRestart = false
			return errors.New("restart failed")
		}
		if args[0] == "is-active" && f.failActive {
			return errors.New("inactive")
		}
	}
	return nil
}

func newApplyFixture(t *testing.T, runner *fakeRunner) Manager {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "xray")
	if err := os.WriteFile(binary, []byte("fake executable"), 0700); err != nil {
		t.Fatal(err)
	}
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	return Manager{BinaryPath: binary, ConfigPath: filepath.Join(configDir, "config.json"), Runner: runner}
}

func TestApplyValidatesBeforeChangingExistingConfig(t *testing.T) {
	runner := &fakeRunner{}
	manager := newApplyFixture(t, runner)
	old := []byte("{\"old\":true}")
	if err := os.WriteFile(manager.ConfigPath, old, 0600); err != nil {
		t.Fatal(err)
	}
	runner.calls = nil
	if err := manager.Apply(context.Background(), []byte("{invalid")); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	got, err := os.ReadFile(manager.ConfigPath)
	if err != nil || string(got) != string(old) {
		t.Fatalf("existing config changed: %q, %v", got, err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("runner called for invalid JSON: %#v", runner.calls)
	}
}

func TestApplyUsesXrayTestThenRestartsDedicatedService(t *testing.T) {
	runner := &fakeRunner{}
	manager := newApplyFixture(t, runner)
	if err := manager.Apply(context.Background(), []byte("{\"log\":{}}")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(manager.ConfigPath)
	if err != nil || string(got) != "{\"log\":{}}" {
		t.Fatalf("new config missing: %q, %v", got, err)
	}
	if len(runner.calls) != 3 || !strings.Contains(runner.calls[0], " run -test -config ") ||
		runner.calls[1] != "systemctl restart "+ServiceName ||
		runner.calls[2] != "systemctl is-active --quiet "+ServiceName {
		t.Fatalf("unexpected command sequence: %#v", runner.calls)
	}
}

func TestApplyRollsBackWhenRestartFails(t *testing.T) {
	runner := &fakeRunner{failRestart: true}
	manager := newApplyFixture(t, runner)
	old := []byte("{\"old\":true}")
	if err := os.WriteFile(manager.ConfigPath, old, 0600); err != nil {
		t.Fatal(err)
	}
	err := manager.Apply(context.Background(), []byte("{\"new\":true}"))
	if err == nil || !strings.Contains(err.Error(), "restart Xray service") {
		t.Fatalf("expected restart error, got %v", err)
	}
	got, readErr := os.ReadFile(manager.ConfigPath)
	if readErr != nil || string(got) != string(old) {
		t.Fatalf("previous config was not restored: %q, %v", got, readErr)
	}
	if runner.calls[len(runner.calls)-1] != "systemctl restart "+ServiceName {
		t.Fatalf("rollback did not restart service: %#v", runner.calls)
	}
}

func TestApplyRollsBackWhenServiceNeverBecomesActive(t *testing.T) {
	runner := &fakeRunner{failActive: true}
	manager := newApplyFixture(t, runner)
	old := []byte("{\"old\":true}")
	if err := os.WriteFile(manager.ConfigPath, old, 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.Apply(context.Background(), []byte("{\"new\":true}")); err == nil {
		t.Fatal("expected health check failure")
	}
	got, err := os.ReadFile(manager.ConfigPath)
	if err != nil || string(got) != string(old) {
		t.Fatalf("previous config was not restored: %q, %v", got, err)
	}
}

func TestApplyRefusesSymlinkConfig(t *testing.T) {
	runner := &fakeRunner{}
	manager := newApplyFixture(t, runner)
	target := filepath.Join(filepath.Dir(manager.ConfigPath), "outside.json")
	if err := os.WriteFile(target, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, manager.ConfigPath); err != nil {
		t.Fatal(err)
	}
	if err := manager.Apply(context.Background(), []byte("{}")); err == nil {
		t.Fatal("expected symlink refusal")
	}
	if len(runner.calls) != 0 {
		t.Fatalf("runner called before path validation: %#v", runner.calls)
	}
}

func TestAllowedXraySystemctlCommands(t *testing.T) {
	allowed := [][]string{
		{"restart", ServiceName},
		{"is-active", "--quiet", ServiceName},
	}
	for _, args := range allowed {
		if !allowedXraySystemctl(args) {
			t.Errorf("expected command to be allowed: %#v", args)
		}
	}
	rejected := [][]string{
		{"restart", "sshd.service"},
		{"stop", ServiceName},
		{"disable", ServiceName},
		{"restart", ServiceName, "unexpected"},
		{"is-active", ServiceName},
		{"daemon-reload"},
	}
	for _, args := range rejected {
		if allowedXraySystemctl(args) {
			t.Errorf("unexpectedly allowed command: %#v", args)
		}
	}
}

func TestTrafficInstanceKeySeparatesIndependentXrayInstances(t *testing.T) {
	base := Manager{
		BinaryPath: "/usr/local/bin/xray",
		ConfigPath: "/var/lib/luxury-panel/xray/config.json",
		APIAddress: "127.0.0.1:10085",
	}
	same := base
	if base.trafficInstanceKey() != same.trafficInstanceKey() {
		t.Fatal("identical Xray instances must share a traffic key")
	}
	differentConfig := base
	differentConfig.ConfigPath = "/var/lib/other-panel/xray/config.json"
	if base.trafficInstanceKey() == differentConfig.trafficInstanceKey() {
		t.Fatal("different Xray config files must not share traffic snapshots")
	}
	differentAPI := base
	differentAPI.APIAddress = "127.0.0.1:10086"
	if base.trafficInstanceKey() == differentAPI.trafficInstanceKey() {
		t.Fatal("different Xray API endpoints must not share traffic snapshots")
	}
}
