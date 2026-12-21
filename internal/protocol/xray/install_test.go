package xray

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func makeXrayArchive(t *testing.T, name string, mode os.FileMode, contents []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(mode)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(contents); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func serveXrayArchive(t *testing.T, archive []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestInstallerDownloadsVerifiesAndInstallsOnlyXray(t *testing.T) {
	binary := []byte("verified-xray-executable")
	archive := makeXrayArchive(t, "xray", 0755, binary)
	sum := sha256.Sum256(archive)
	server := serveXrayArchive(t, archive)
	dir := t.TempDir()
	target := filepath.Join(dir, "xray")
	installer := Installer{URL: server.URL, SHA256: hex.EncodeToString(sum[:]), Client: server.Client()}
	if err := installer.Install(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, binary) {
		t.Fatalf("installed executable mismatch: %q, %v", got, err)
	}
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatalf("unexpected executable permissions: %v, %v", info, err)
	}
}

func TestInstallerRejectsHTTPSDowngradeRedirect(t *testing.T) {
	var reachedHTTP bool
	insecure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reachedHTTP = true
		_, _ = w.Write([]byte("unexpected"))
	}))
	defer insecure.Close()

	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, insecure.URL, http.StatusFound)
	}))
	defer secure.Close()

	target := filepath.Join(t.TempDir(), "xray")
	err := (Installer{URL: secure.URL, SHA256: string(bytes.Repeat([]byte("0"), 64)), Client: secure.Client()}).Install(context.Background(), target)
	if err == nil {
		t.Fatal("expected HTTPS downgrade redirect refusal")
	}
	if reachedHTTP {
		t.Fatal("installer followed redirect to an insecure HTTP endpoint")
	}
	if _, statErr := os.Lstat(target); !os.IsNotExist(statErr) {
		t.Fatalf("target unexpectedly created: %v", statErr)
	}
}

func TestInstallerRejectsWrongDigestWithoutWritingTarget(t *testing.T) {
	server := serveXrayArchive(t, makeXrayArchive(t, "xray", 0755, []byte("binary")))
	target := filepath.Join(t.TempDir(), "xray")
	err := (Installer{URL: server.URL, SHA256: string(bytes.Repeat([]byte("0"), 64)), Client: server.Client()}).Install(context.Background(), target)
	if err == nil {
		t.Fatal("expected digest verification failure")
	}
	if _, statErr := os.Lstat(target); !os.IsNotExist(statErr) {
		t.Fatalf("target unexpectedly created: %v", statErr)
	}
}

func TestInstallerRejectsArchiveWithoutXray(t *testing.T) {
	archive := makeXrayArchive(t, "README", 0644, []byte("not the executable"))
	sum := sha256.Sum256(archive)
	server := serveXrayArchive(t, archive)
	target := filepath.Join(t.TempDir(), "xray")
	err := (Installer{URL: server.URL, SHA256: hex.EncodeToString(sum[:]), Client: server.Client()}).Install(context.Background(), target)
	if err == nil {
		t.Fatal("expected missing executable error")
	}
}

func TestInstallerRefusesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "xray")
	if err := os.WriteFile(target, []byte("do not replace"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := (Installer{}).Install(context.Background(), target); err == nil {
		t.Fatal("expected existing target refusal")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "do not replace" {
		t.Fatalf("existing target was changed: %q, %v", got, err)
	}
}

func TestInstallerRejectsNonHTTPSAndSymlinkDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := (Installer{URL: "http://example.invalid/xray"}).Install(context.Background(), filepath.Join(dir, "xray")); err == nil {
		t.Fatal("expected non-HTTPS URL refusal")
	}
	realDir := t.TempDir()
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	if err := (Installer{}).Install(context.Background(), filepath.Join(link, "xray")); err == nil {
		t.Fatal("expected symlink directory refusal")
	}
}

func TestInstallerRejectsSymlinkArchiveEntry(t *testing.T) {
	archive := makeXrayArchive(t, "xray", os.ModeSymlink|0777, []byte("target"))
	sum := sha256.Sum256(archive)
	server := serveXrayArchive(t, archive)
	target := filepath.Join(t.TempDir(), "xray")
	err := (Installer{URL: server.URL, SHA256: hex.EncodeToString(sum[:]), Client: server.Client()}).Install(context.Background(), target)
	if err == nil {
		t.Fatal("expected symlink archive entry refusal")
	}
}
