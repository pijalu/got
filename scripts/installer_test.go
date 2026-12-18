// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package scripts_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fixtureVersion = "v1.2.3"

type fixtureRelease struct {
	archiveName string
	archive     []byte
	checksums   []byte
}

type fixtureFile struct {
	name string
	data []byte
	mode int64
}

func TestInstallerDownloadsVerifiesAndInstallsSuite(t *testing.T) {
	release := newFixtureRelease(t)
	baseURL := serveFixtureRelease(t, release, release.archive)
	root := t.TempDir()
	installDir := filepath.Join(root, "install bin")
	dataDir := filepath.Join(root, "share docs")
	output, err := runInstaller(t, baseURL, installDir, dataDir, "")
	if err != nil {
		t.Fatalf("installer failed: %v\n%s", err, output)
	}

	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, name := range []string{"got", "git-remote-got", "got-relay"} {
		path := filepath.Join(installDir, name+suffix)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("installed %s: %v\n%s", name, err, output)
		}
		if !info.Mode().IsRegular() {
			t.Fatalf("installed %s is not a regular file", name)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("installed %s is not executable: %v", name, info.Mode())
		}
	}
	for _, name := range []string{"LICENSE", "README.md", filepath.Join("third_party", "NOTICE.txt")} {
		if _, err := os.Stat(filepath.Join(dataDir, name)); err != nil {
			t.Errorf("installed license data %s: %v", name, err)
		}
	}
	gotVersion, err := exec.Command(filepath.Join(installDir, "got"+suffix), "version").CombinedOutput()
	if err != nil {
		t.Fatalf("installed got version: %v\n%s", err, gotVersion)
	}
	if strings.TrimSpace(string(gotVersion)) != "got "+fixtureVersion {
		t.Fatalf("installed version = %q, want %q", gotVersion, "got "+fixtureVersion)
	}
	if !strings.Contains(output, "got "+fixtureVersion) || !strings.Contains(output, installDir) {
		t.Fatalf("installer omitted version or destination:\n%s", output)
	}
}

func TestInstallerRefusesChecksumMismatch(t *testing.T) {
	release := newFixtureRelease(t)
	corrupted := bytes.Clone(release.archive)
	corrupted[len(corrupted)/2] ^= 0xff
	baseURL := serveFixtureRelease(t, release, corrupted)
	root := t.TempDir()
	installDir := filepath.Join(root, "bin")
	output, err := runInstaller(t, baseURL, installDir, filepath.Join(root, "share"), fixtureVersion)
	if err == nil {
		t.Fatalf("corrupted archive installed successfully:\n%s", output)
	}
	if !strings.Contains(strings.ToLower(output), "checksum") {
		t.Fatalf("checksum failure was not actionable:\n%s", output)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	if _, statErr := os.Stat(filepath.Join(installDir, "got"+suffix)); !os.IsNotExist(statErr) {
		t.Fatalf("checksum failure left an installed executable: %v", statErr)
	}
}

func TestInstallerRejectsInvalidVersion(t *testing.T) {
	release := newFixtureRelease(t)
	baseURL := serveFixtureRelease(t, release, release.archive)
	root := t.TempDir()
	output, err := runInstaller(t, baseURL, filepath.Join(root, "bin"), filepath.Join(root, "share"), "../v1.2.3")
	if err == nil {
		t.Fatalf("invalid version installed successfully:\n%s", output)
	}
	if !strings.Contains(strings.ToLower(output), "version") {
		t.Fatalf("invalid-version failure was not actionable:\n%s", output)
	}
}

func newFixtureRelease(t *testing.T) fixtureRelease {
	t.Helper()
	program := buildFixtureProgram(t)
	data, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	suffix := ""
	extension := ".tar.gz"
	if runtime.GOOS == "windows" {
		suffix = ".exe"
		extension = ".zip"
	}
	bundle := fmt.Sprintf("got-%s-%s-%s", fixtureVersion, runtime.GOOS, runtime.GOARCH)
	files := []fixtureFile{
		{name: "got" + suffix, data: data, mode: 0o755},
		{name: "git-remote-got" + suffix, data: data, mode: 0o755},
		{name: "got-relay" + suffix, data: data, mode: 0o755},
		{name: "LICENSE", data: []byte("fixture license\n"), mode: 0o644},
		{name: "README.md", data: []byte("fixture readme\n"), mode: 0o644},
		{name: "third_party/NOTICE.txt", data: []byte("fixture notices\n"), mode: 0o644},
	}
	var archive []byte
	if runtime.GOOS == "windows" {
		archive = fixtureZip(t, bundle, files)
	} else {
		archive = fixtureTarGz(t, bundle, files)
	}
	digest := sha256.Sum256(archive)
	archiveName := bundle + extension
	return fixtureRelease{
		archiveName: archiveName,
		archive:     archive,
		checksums:   []byte(fmt.Sprintf("%x  %s\n", digest, archiveName)),
	}
}

func buildFixtureProgram(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	program := `package main
import ("fmt"; "os")
func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" { fmt.Println("got ` + fixtureVersion + `"); return }
	os.Exit(2)
}
`
	if err := os.WriteFile(source, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	name := "fixture"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	output := filepath.Join(dir, name)
	command := exec.Command("go", "build", "-o", output, source)
	if data, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build fixture executable: %v\n%s", err, data)
	}
	return output
}

func fixtureTarGz(t *testing.T, bundle string, files []fixtureFile) []byte {
	t.Helper()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(compressed)
	for _, file := range files {
		header := &tar.Header{Name: bundle + "/" + file.name, Mode: file.mode, Size: int64(len(file.data))}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func fixtureZip(t *testing.T, bundle string, files []fixtureFile) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, file := range files {
		header := &zip.FileHeader{Name: bundle + "/" + file.name, Method: zip.Deflate}
		header.SetMode(os.FileMode(file.mode))
		writer, err := archive.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func serveFixtureRelease(t *testing.T, release fixtureRelease, archive []byte) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Logf("fixture request: %s", r.URL.Path)
		http.NotFound(w, r)
	})
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/releases/tag/"+fixtureVersion)
		w.WriteHeader(http.StatusFound)
		_, _ = w.Write([]byte("release\n"))
	})
	mux.HandleFunc("/releases/tag/"+fixtureVersion, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("release\n"))
	})
	mux.HandleFunc("/download/"+fixtureVersion+"/"+release.archiveName, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/download/"+fixtureVersion+"/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(release.checksums)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func runInstaller(t *testing.T, baseURL, installDir, dataDir, version string) (string, error) {
	t.Helper()
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(workingDirectory)
	environment := make([]string, 0, len(os.Environ())+8)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GOT_") {
			environment = append(environment, entry)
		}
	}
	environment = append(environment,
		"GOT_RELEASE_BASE_URL="+baseURL,
		"GOT_INSTALL_DIR="+installDir,
		"GOT_DATA_DIR="+dataDir,
		"GOT_VERSION="+version,
		"GOT_NO_PATH_UPDATE=1",
		"HOME="+t.TempDir(),
		"LOCALAPPDATA="+t.TempDir(),
	)
	var command *exec.Cmd
	if runtime.GOOS == "windows" {
		script := filepath.Join(root, "install.ps1")
		environment = append(environment, "GOT_INSTALLER_SCRIPT="+script)
		command = exec.Command("pwsh", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
			"Get-Content -LiteralPath $env:GOT_INSTALLER_SCRIPT -Raw | Invoke-Expression")
	} else {
		script := filepath.Join(root, "install.sh")
		environment = append(environment, "GOT_INSTALLER_SCRIPT="+script)
		command = exec.Command("bash", "-c", `cat "$GOT_INSTALLER_SCRIPT" | bash`)
	}
	command.Env = environment
	output, err := command.CombinedOutput()
	return string(output), err
}
