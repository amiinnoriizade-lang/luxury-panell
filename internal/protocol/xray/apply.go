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
	"time"
)

const ServiceName = "luxury-panel-xray.service"
const APIAddress = "127.0.0.1:10085"

// Online reports whether Xray has observed activity for this VLESS email.
func (m Manager) Online(ctx context.Context, email string) (bool, error) {
	if strings.TrimSpace(email) == "" || strings.ContainsAny(email, "\\r\\n\\x00") {
		return false, errors.New("invalid Xray client email")
	}
	if m.BinaryPath == "" || !filepath.IsAbs(m.BinaryPath) {
		return false, errors.New("absolute Xray binary path is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.BinaryPath, "api", "statsonline", "--server="+APIAddress, "-email", email)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil { return false, ctx.Err() }
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && strings.Contains(strings.ToLower(string(exitErr.Stderr)), "not found") {
			return false, nil
		}
		return false, fmt.Errorf("query Xray online session: %w", err)
	}
	var response struct {
		Stat *struct {
			Name string `json:"name"`
			Value int64 `json:"value"`
		} `json:"stat"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return false, fmt.Errorf("decode Xray online response: %w", err)
	}
	return response.Stat != nil && response.Stat.Value > 0, nil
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
	Runner     CommandRunner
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
