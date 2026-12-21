package xray

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	ReleaseVersion = "v26.11.9"
	ReleaseURL     = "https://github.com/XTLS/Xray-core/releases/download/" + ReleaseVersion + "/Xray-linux-64.zip"
	ReleaseSHA256  = "b651f7e1d9966ee2c1b1ee1bf8b52c72771824d3065dce96bbc8bcc19ed95f82"
	maxArchiveSize = 128 << 20
	maxBinarySize  = 64 << 20
)

// Installer downloads one pinned official release, verifies its digest, and
// installs only the Xray executable. Existing targets are never overwritten.
type Installer struct {
	URL    string
	SHA256 string
	Client *http.Client
}

func (i Installer) Install(ctx context.Context, target string) error {
	if !filepath.IsAbs(target) {
		return errors.New("absolute Xray install path is required")
	}
	dir := filepath.Dir(target)
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect Xray install directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("Xray install directory must be a real directory")
	}
	if _, err := os.Lstat(target); err == nil {
		return errors.New("Xray target already exists; refusing to overwrite it")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect Xray target: %w", err)
	}

	url := i.URL
	if url == "" {
		url = ReleaseURL
	}
	if !strings.HasPrefix(url, "https://") {
		return errors.New("Xray release URL must use HTTPS")
	}
	expected := i.SHA256
	if expected == "" {
		expected = ReleaseSHA256
	}
	if len(expected) != sha256.Size*2 {
		return errors.New("invalid pinned Xray SHA256 digest")
	}
	if _, err := hex.DecodeString(expected); err != nil {
		return errors.New("invalid pinned Xray SHA256 digest")
	}

	client := i.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	// Never allow a release download to downgrade from HTTPS during redirects.
	secureClient := *client
	previousRedirect := secureClient.CheckRedirect
	secureClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("refusing non-HTTPS Xray download redirect")
		}
		if len(via) >= 10 {
			return errors.New("too many Xray download redirects")
		}
		if previousRedirect != nil {
			return previousRedirect(req, via)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create Xray download request: %w", err)
	}
	resp, err := secureClient.Do(req)
	if err != nil {
		return fmt.Errorf("download Xray release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download Xray release: unexpected HTTP status %s", resp.Status)
	}
	archive, err := io.ReadAll(io.LimitReader(resp.Body, maxArchiveSize+1))
	if err != nil {
		return fmt.Errorf("read Xray release: %w", err)
	}
	if len(archive) == 0 || len(archive) > maxArchiveSize {
		return errors.New("Xray release archive is empty or exceeds size limit")
	}
	sum := sha256.Sum256(archive)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), expected) {
		return errors.New("Xray release SHA256 verification failed")
	}

	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("open verified Xray archive: %w", err)
	}
	var executable *zip.File
	for _, file := range reader.File {
		if file.Name != "xray" {
			continue
		}
		if executable != nil {
			return errors.New("Xray archive contains duplicate executable entries")
		}
		if file.FileInfo().IsDir() || file.Mode()&os.ModeSymlink != 0 || !file.Mode().IsRegular() {
			return errors.New("Xray archive executable is not a regular file")
		}
		if file.UncompressedSize64 == 0 || file.UncompressedSize64 > maxBinarySize {
			return errors.New("Xray executable is empty or exceeds size limit")
		}
		executable = file
	}
	if executable == nil {
		return errors.New("verified Xray archive does not contain the expected xray executable")
	}
	source, err := executable.Open()
	if err != nil {
		return fmt.Errorf("open Xray executable: %w", err)
	}
	binary, readErr := io.ReadAll(io.LimitReader(source, maxBinarySize+1))
	closeErr := source.Close()
	if readErr != nil {
		return fmt.Errorf("read Xray executable: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close Xray executable: %w", closeErr)
	}
	if len(binary) == 0 || len(binary) > maxBinarySize || uint64(len(binary)) != executable.UncompressedSize64 {
		return errors.New("Xray executable size does not match archive metadata")
	}

	staged, err := writeTemp(dir, ".luxury-xray-", binary, 0755)
	if err != nil {
		return fmt.Errorf("stage Xray executable: %w", err)
	}
	defer os.Remove(staged)
	// A hard link is atomic and fails if another process creates the target.
	if err := os.Link(staged, target); err != nil {
		return fmt.Errorf("install Xray executable without overwriting existing files: %w", err)
	}
	directory, err := os.Open(dir)
	if err != nil {
		_ = os.Remove(target)
		return fmt.Errorf("open Xray install directory for sync: %w", err)
	}
	syncErr := directory.Sync()
	closeErr = directory.Close()
	if syncErr != nil || closeErr != nil {
		cleanupErr := os.Remove(target)
		var syncFailure error
		if syncErr != nil {
			syncFailure = fmt.Errorf("sync Xray install directory: %w", syncErr)
		}
		return errors.Join(syncFailure, closeErr, cleanupErr)
	}
	return nil
}
