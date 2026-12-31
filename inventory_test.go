//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryWithoutSync(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("AUTOMA_CACHE_DIR", filepath.Join(dir, "unused"))
	const brew = `#!/bin/sh
set -eu
case "$*" in
	"list --formula --versions") printf 'zlib 1.0\nalpha 3.1\n' ;;
	*) echo 'unexpected brew command' >&2; exit 9 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte(brew), 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := inventory(t.Context(), []string{"brew", "brew"}, false)
	if err != nil || len(entries) != 2 || entries[0].ID != "alpha" || entries[1].Version != "1.0" {
		t.Fatalf("installed returned %+v, %v", entries, err)
	}
	if err := run(t.Context(), []string{"--json", "installed", "brew"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(os.Getenv("AUTOMA_CACHE_DIR")); !os.IsNotExist(err) {
		t.Fatal("installed opened the package cache")
	}
}

func TestInventoryRejectsUnavailableSources(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := inventory(t.Context(), nil, true); err == nil {
		t.Fatal("reported an empty inventory without a manager")
	}
	packageFixture(t)
	if _, err := inventory(t.Context(), []string{"winget"}, false); err == nil || !strings.Contains(err.Error(), "winget") {
		t.Fatalf("expected missing source error, got %v", err)
	}
}

func TestInventoryFailureIsNotAnEmptyResult(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\necho disconnected >&2\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := inventory(t.Context(), []string{"brew"}, true)
	if got != nil || err == nil || !strings.Contains(err.Error(), "disconnected") {
		t.Fatalf("query failure returned %+v, %v", got, err)
	}
}
