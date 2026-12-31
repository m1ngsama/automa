//go:build darwin || linux

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogPreviewAndInit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "my projects")
	t.Setenv("AUTOMA_ROOT", root)
	t.Setenv("PATH", t.TempDir())
	text, err := commandOutput(t, "catalog", "WEB", "server")
	if err != nil || !strings.Contains(text, "nginx") || strings.Contains(text, "memcached") {
		t.Fatalf("web server search returned %q, %v", text, err)
	}
	preview, err := commandOutput(t, "catalog", "nginx")
	if err != nil || !strings.Contains(preview, "127.0.0.1:8080:80") {
		t.Fatalf("nginx preview returned %q, %v", preview, err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preview touched project root: %v", err)
	}
	if err := run(t.Context(), []string{"init", "nginx", "site"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "site", "compose.yaml"))
	if err != nil || string(got) != preview {
		t.Fatalf("generated file = %q, %v, want preview %q", got, err, preview)
	}
}

func TestCatalogJSON(t *testing.T) {
	data, err := commandOutput(t, "--json", "catalog", "cache")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Name, Image, Compose string }
	if err := json.Unmarshal([]byte(data), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "memcached" || rows[0].Image == "" || !strings.Contains(rows[0].Compose, rows[0].Image) {
		t.Fatalf("unexpected cache results: %s", data)
	}
	got, err := commandOutput(t, "--json", "catalog", "unknown-service")
	if err != nil || got != "[]\n" {
		t.Fatalf("empty result = %q, %v, want []", got, err)
	}
}

func TestInitRequiresExactServiceAndNewDirectory(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	t.Setenv("AUTOMA_ROOT", root)
	if err := run(t.Context(), []string{"init", "cache"}); err == nil {
		t.Fatal("created a project from a partial match")
	}
	if err := os.Symlink(outside, filepath.Join(root, "nats")); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"init", "nats"}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("initializing over a symlink returned %v", err)
	}
	if files, err := os.ReadDir(outside); err != nil || len(files) != 0 {
		t.Fatalf("symlink target has files %v, %v", files, err)
	}
}
