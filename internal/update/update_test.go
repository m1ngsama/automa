package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type releaseServer struct {
	version string
	archive []byte
}

func (s *releaseServer) RoundTrip(req *http.Request) (*http.Response, error) {
	name := fmt.Sprintf("automa-%s-%s.zip", runtime.GOOS, runtime.GOARCH)
	var data []byte
	switch req.URL.String() {
	case "https://api.github.com/repos/m1ngsama/automa/releases/latest":
		data = fmt.Appendf(nil, `{"tag_name":"v%s","assets":[{"name":"%s","state":"uploaded","digest":"sha256:%x"}]}`,
			s.version, name, sha256.Sum256(s.archive))
	case "https://github.com/m1ngsama/automa/releases/download/v" + s.version + "/" + name:
		data = s.archive
	default:
		return nil, fmt.Errorf("unexpected request: %s", req.URL)
	}
	return &http.Response{StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(bytes.NewReader(data))}, nil
}

func installation(t *testing.T) (string, *releaseServer, *http.Client) {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	entry, err := w.Create("automa")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(entry, "new binary"); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	server := &releaseServer{version: "0.10.0", archive: buf.Bytes()}
	path := filepath.Join(t.TempDir(), "automa")
	if err := os.WriteFile(path, []byte("old binary"), 0755); err != nil {
		t.Fatal(err)
	}
	return path, server, &http.Client{Transport: server}
}

func TestInstallVerifiedUpgrade(t *testing.T) {
	path, _, client := installation(t)
	release, err := Latest(t.Context(), client, "0.9.9")
	if err != nil {
		t.Fatal(err)
	}
	if err := release.Install(t.Context(), client, path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new binary" {
		t.Fatalf("after update: %q, %v", data, err)
	}
}

func TestDamagedDownloadLeavesInstallationIntact(t *testing.T) {
	path, server, client := installation(t)
	release, err := Latest(t.Context(), client, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	server.archive = []byte("truncated")
	err = release.Install(t.Context(), client, path)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected a digest mismatch, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "old binary" {
		t.Fatalf("after rejected update: %q, %v", data, err)
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Fatalf("left temporary files: %v, %v", files, err)
	}
}

func TestRefuseDowngrade(t *testing.T) {
	path, _, client := installation(t)
	release, err := Latest(t.Context(), client, "1.0.0")
	if err != nil || release.Newer {
		t.Fatal(release, err)
	}
	if err := release.Install(t.Context(), client, path); err == nil {
		t.Fatal("installed an older version")
	}
}

func TestRejectInvalidReleaseTag(t *testing.T) {
	_, server, client := installation(t)
	server.version = "0.11.0/../other"
	if _, err := Latest(t.Context(), client, "0.1.0"); err == nil {
		t.Fatal("accepted a release tag with path components")
	}
}
