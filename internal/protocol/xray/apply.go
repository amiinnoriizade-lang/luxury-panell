package xray

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	statsService "github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const ServiceName = "luxury-panel-xray.service"
const APIAddress = "127.0.0.1:10085"

// statsClient opens the loopback-only Xray StatsService. Each call owns its
// connection so the manager remains safe to copy in tests and dependency wiring.
func statsClient(address string) (*grpc.ClientConn, statsService.StatsServiceClient, error) {
	if address == "" {
		address = APIAddress
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, fmt.Errorf("create Xray StatsService connection: %w", err)
	}
	client := statsService.NewStatsServiceClient(conn)
	return conn, client, nil
}

// OnlineUsers returns the users Xray currently considers active. It uses the
// same StatsService RPC as Sanaei rather than parsing CLI output.
func (m Manager) OnlineUsers(ctx context.Context) ([]string, error) {
	conn, client, err := statsClient(m.apiAddress())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	response, err := client.GetAllOnlineUsers(callCtx, &statsService.GetAllOnlineUsersRequest{})
	if err != nil {
		return nil, fmt.Errorf("query Xray online users: %w", err)
	}
	return response.GetUsers(), nil
}

type UserTrafficRate struct {
	UploadBytesPerSecond   int64
	DownloadBytesPerSecond int64
}

type trafficCounterSnapshot struct {
	at     time.Time
	values map[string]trafficCounters
}

type trafficCounters struct {
	upload, download       int64
	hasUpload, hasDownload bool
}

var trafficSnapshots = struct {
	sync.Mutex
	byBinary map[string]trafficCounterSnapshot
}{byBinary: make(map[string]trafficCounterSnapshot)}

var trafficRateCache = struct {
	sync.RWMutex
	byBinary map[string]cachedTrafficRates
}{byBinary: make(map[string]cachedTrafficRates)}

type cachedTrafficRates struct {
	at    time.Time
	rates map[string]UserTrafficRate
	ready bool
}

// trafficInstanceKey isolates rate snapshots for independent Xray instances,
// including tests or deployments that share a binary but use different
// config files or loopback API endpoints.
func (m Manager) trafficInstanceKey() string {
	return m.BinaryPath + "\x00" + m.ConfigPath + "\x00" + m.apiAddress()
}

// UserTrafficRates samples cumulative per-user counters through StatsService.
// It never resets Xray counters, so quota accounting remains independent.
func (m Manager) UserTrafficRates(ctx context.Context) (map[string]UserTrafficRate, bool, error) {
	conn, client, err := statsClient(m.apiAddress())
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	response, err := client.QueryStats(callCtx, &statsService.QueryStatsRequest{Pattern: "user>>>"})
	if err != nil {
		return nil, false, fmt.Errorf("query Xray user traffic: %w", err)
	}

	current := make(map[string]trafficCounters)
	for _, stat := range response.GetStat() {
		parts := strings.Split(stat.GetName(), ">>>")
		if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" || stat.GetValue() < 0 {
			continue
		}
		counters := current[parts[1]]
		switch parts[3] {
		case "uplink":
			counters.upload, counters.hasUpload = stat.GetValue(), true
		case "downlink":
			counters.download, counters.hasDownload = stat.GetValue(), true
		}
		current[parts[1]] = counters
	}
	// Xray creates user counters lazily per direction. Once either direction
	// exists, the absent direction is a real zero counter, not a missing user.
	for email, counters := range current {
		if !counters.hasUpload && !counters.hasDownload {
			delete(current, email)
			continue
		}
		counters.hasUpload = true
		counters.hasDownload = true
		current[email] = counters
	}

	now := time.Now()
	trafficSnapshots.Lock()
	key := m.trafficInstanceKey()
	previous, exists := trafficSnapshots.byBinary[key]
	trafficSnapshots.byBinary[key] = trafficCounterSnapshot{at: now, values: current}
	trafficSnapshots.Unlock()
	if !exists || !now.After(previous.at) {
		return nil, false, nil
	}
	elapsed := now.Sub(previous.at).Seconds()
	if elapsed <= 0 || elapsed > 60 {
		return nil, false, nil
	}

	rates := make(map[string]UserTrafficRate, len(current))
	for email, counters := range current {
		if !counters.hasUpload || !counters.hasDownload {
			continue
		}
		old := previous.values[email]
		if !old.hasUpload || !old.hasDownload || counters.upload < old.upload || counters.download < old.download {
			continue
		}
		rates[email] = UserTrafficRate{
			UploadBytesPerSecond:   int64(float64(counters.upload-old.upload) / elapsed),
			DownloadBytesPerSecond: int64(float64(counters.download-old.download) / elapsed),
		}
	}
	trafficRateCache.Lock()
	trafficRateCache.byBinary[key] = cachedTrafficRates{at: now, rates: rates, ready: true}
	trafficRateCache.Unlock()
	return rates, true, nil
}

// CachedUserTrafficRates returns the most recent background sample. A stale
// sample is deliberately unavailable rather than displayed as live traffic.
func (m Manager) CachedUserTrafficRates() (map[string]UserTrafficRate, bool) {
	trafficRateCache.RLock()
	cached, ok := trafficRateCache.byBinary[m.trafficInstanceKey()]
	trafficRateCache.RUnlock()
	if !ok || !cached.ready || time.Since(cached.at) > 15*time.Second {
		return nil, false
	}
	copyRates := make(map[string]UserTrafficRate, len(cached.rates))
	for email, rate := range cached.rates {
		copyRates[email] = rate
	}
	return copyRates, true
}

// RunTrafficSampler polls Xray independently of dashboard/API requests.
func (m Manager) RunTrafficSampler(ctx context.Context, interval time.Duration, logger interface {
	Warn(string, ...any)
}) {
	if interval < time.Second {
		interval = 3 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if _, _, err := m.UserTrafficRates(ctx); err != nil && logger != nil {
			logger.Warn("sample Xray per-user traffic", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type UserTrafficTotal struct {
	UploadBytes   int64
	DownloadBytes int64
	UploadKnown   bool
	DownloadKnown bool
}

// UserTrafficTotals reads cumulative per-user counters without resetting them.
func (m Manager) UserTrafficTotals(ctx context.Context) (map[string]UserTrafficTotal, error) {
	conn, client, err := statsClient(m.apiAddress())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	response, err := client.QueryStats(callCtx, &statsService.QueryStatsRequest{Pattern: "user>>>"})
	if err != nil {
		return nil, fmt.Errorf("query Xray user traffic totals: %w", err)
	}
	type counters struct {
		total    UserTrafficTotal
		up, down bool
	}
	current := make(map[string]counters)
	for _, stat := range response.GetStat() {
		parts := strings.Split(stat.GetName(), ">>>")
		if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" || stat.GetValue() < 0 {
			continue
		}
		entry := current[parts[1]]
		switch parts[3] {
		case "uplink":
			entry.total.UploadBytes, entry.total.UploadKnown, entry.up = stat.GetValue(), true, true
		case "downlink":
			entry.total.DownloadBytes, entry.total.DownloadKnown, entry.down = stat.GetValue(), true, true
		}
		current[parts[1]] = entry
	}
	result := make(map[string]UserTrafficTotal, len(current))
	for email, entry := range current {
		if entry.up || entry.down {
			result[email] = entry.total
		}
	}
	return result, nil
}

// CommandRunner executes a binary without a shell.
type CommandRunner interface {
	Run(context.Context, string, ...string) error
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) error {
	if name == "systemctl" {
		if !allowedXraySystemctl(args) {
			return errors.New("systemctl command is not permitted")
		}
		if os.Geteuid() != 0 {
			sudo, err := exec.LookPath("sudo")
			if err != nil {
				return fmt.Errorf("sudo is required to manage the Xray service: %w", err)
			}
			return exec.CommandContext(ctx, sudo, append([]string{"-n", "/usr/bin/systemctl"}, args...)...).Run()
		}
		name = "/usr/bin/systemctl"
	}
	return exec.CommandContext(ctx, name, args...).Run()
}

func allowedXraySystemctl(args []string) bool {
	if len(args) == 2 && args[0] == "restart" && args[1] == ServiceName {
		return true
	}
	return len(args) == 3 && args[0] == "is-active" && args[1] == "--quiet" && args[2] == ServiceName
}

// Manager validates candidate configurations with Xray itself and applies them
// atomically. It only manages the dedicated LUXURY PANEL config and service.
type Manager struct {
	BinaryPath string
	ConfigPath string
	APIAddress string
	Runner     CommandRunner
}

func (m Manager) apiAddress() string {
	if m.APIAddress != "" {
		return m.APIAddress
	}
	return APIAddress
}

func (m Manager) Apply(ctx context.Context, config []byte) error {
	if !json.Valid(config) {
		return errors.New("Xray configuration must be valid JSON")
	}
	if m.BinaryPath == "" || m.ConfigPath == "" || !filepath.IsAbs(m.BinaryPath) || !filepath.IsAbs(m.ConfigPath) {
		return errors.New("absolute Xray binary and configuration paths are required")
	}
	runner := m.Runner
	if runner == nil {
		runner = ExecRunner{}
	}
	binary, err := os.Stat(m.BinaryPath)
	if err != nil {
		return fmt.Errorf("inspect Xray binary: %w", err)
	}
	if !binary.Mode().IsRegular() || binary.Mode().Perm()&0111 == 0 {
		return errors.New("Xray binary must be a regular executable file")
	}
	dir := filepath.Dir(m.ConfigPath)
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect Xray configuration directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("Xray configuration directory must be a real directory")
	}
	if existing, err := os.Lstat(m.ConfigPath); err == nil {
		if !existing.Mode().IsRegular() || existing.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing to replace a non-regular Xray configuration")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect existing Xray configuration: %w", err)
	}

	candidate, err := writeTemp(dir, ".xray-candidate-", config, 0600)
	if err != nil {
		return fmt.Errorf("stage Xray configuration: %w", err)
	}
	defer os.Remove(candidate)
	if err := runner.Run(ctx, m.BinaryPath, "run", "-test", "-config", candidate); err != nil {
		return fmt.Errorf("Xray rejected candidate configuration: %w", err)
	}

	var backup string
	preserveBackup := false
	defer func() {
		if backup != "" && !preserveBackup {
			_ = os.Remove(backup)
		}
	}()
	_, statErr := os.Lstat(m.ConfigPath)
	hadConfig := statErr == nil
	if hadConfig {
		old, readErr := os.ReadFile(m.ConfigPath)
		if readErr != nil {
			return fmt.Errorf("read previous Xray configuration: %w", readErr)
		}
		oldInfo, infoErr := os.Lstat(m.ConfigPath)
		if infoErr != nil {
			return fmt.Errorf("stat previous Xray configuration: %w", infoErr)
		}
		backup, err = writeTemp(dir, ".xray-rollback-", old, oldInfo.Mode().Perm())
		if err != nil {
			return fmt.Errorf("backup previous Xray configuration: %w", err)
		}
	}
	if err := os.Rename(candidate, m.ConfigPath); err != nil {
		return fmt.Errorf("atomically install Xray configuration: %w", err)
	}
	if err := syncDirectory(dir); err != nil {
		return m.rollback(ctx, runner, backup, hadConfig, &preserveBackup,
			fmt.Errorf("persist Xray configuration directory entry: %w", err))
	}
	if err := runner.Run(ctx, "systemctl", "restart", ServiceName); err != nil {
		return m.rollback(ctx, runner, backup, hadConfig, &preserveBackup, fmt.Errorf("restart Xray service: %w", err))
	}
	if err := runner.Run(ctx, "systemctl", "is-active", "--quiet", ServiceName); err != nil {
		return m.rollback(ctx, runner, backup, hadConfig, &preserveBackup, fmt.Errorf("Xray service did not become active: %w", err))
	}
	return nil
}

func (m Manager) rollback(ctx context.Context, runner CommandRunner, backup string, hadConfig bool, preserveBackup *bool, cause error) error {
	var restoreErr error
	dir := filepath.Dir(m.ConfigPath)
	if hadConfig {
		if err := os.Rename(backup, m.ConfigPath); err != nil {
			*preserveBackup = true
			restoreErr = fmt.Errorf("restore previous Xray configuration (backup preserved at %s): %w", backup, err)
		}
	} else if err := os.Remove(m.ConfigPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		restoreErr = fmt.Errorf("remove failed Xray configuration: %w", err)
	}
	if restoreErr == nil {
		if err := syncDirectory(dir); err != nil {
			restoreErr = fmt.Errorf("persist Xray rollback directory entry: %w", err)
		}
	}
	rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	restartErr := runner.Run(rollbackCtx, "systemctl", "restart", ServiceName)
	if restartErr != nil {
		restartErr = fmt.Errorf("restart Xray after rollback: %w", restartErr)
	}
	return errors.Join(cause, restoreErr, restartErr)
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func writeTemp(dir, pattern string, data []byte, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := file.Name()
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if err := file.Chmod(mode); err != nil {
		return "", err
	}
	if _, err := file.Write(data); err != nil {
		return "", err
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	ok = true
	return name, nil
}
