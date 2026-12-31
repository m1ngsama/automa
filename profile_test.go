//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

func TestUnqualifiedPlanIgnoresForeignCatalogs(t *testing.T) {
	state := packageFixture(t)
	db, err := catalog.Open(filepath.Join(filepath.Dir(state), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Sync(t.Context(), "winget", func(_ context.Context, emit func(provider.Package) error) error {
		return emit(provider.Package{Source: "winget", ID: "demo", Version: "3"})
	})
	if err = errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"plan", "demo"}); err != nil {
		t.Fatalf("a foreign catalog prevented planning a local package: %v", err)
	}
	if err := run(t.Context(), []string{"plan", "winget:demo"}); err == nil {
		t.Fatal("a qualified foreign package was selected locally")
	}
}

func writeProfile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tools.txt")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPortableProfile(t *testing.T) {
	state := packageFixture(t)
	path := writeProfile(t, "\ufeff# portable tools\r\n\r\nwinget:Vendor.Demo | brew:dEmo\r\ndemo\r\n")
	if err := run(t.Context(), []string{"--json", "plan", "--file", path}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("plan changed installed software")
	}
	if err := run(t.Context(), []string{"--yes", "apply", path}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(state); err != nil || string(b) != "1\n" {
		t.Fatalf("apply resulted in %q, %v", b, err)
	}
	if err := os.WriteFile(state, []byte("9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	other := writeProfile(t, "brew:broken | brew:demo\ndemo\n")
	if err := run(t.Context(), []string{"apply", other}); err != nil {
		t.Fatalf("satisfied profile requested changes: %v", err)
	}
	if b, err := os.ReadFile(state); err != nil || string(b) != "9\n" {
		t.Fatalf("reapplied profile changed installed software: %q, %v", b, err)
	}
}

func TestPreflightBeforeInstalling(t *testing.T) {
	state := packageFixture(t)
	path := writeProfile(t, "demo\nbrew:missing\n")
	if err := run(t.Context(), []string{"--yes", "apply", path}); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected a failure on line 2, got %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("installed earlier packages before checking the whole file")
	}
}

func TestApplyNeverRetriesAnAlternative(t *testing.T) {
	state := packageFixture(t)
	path := writeProfile(t, "brew:broken | brew:demo\ndemo\n")
	var exit *exec.ExitError
	if err := run(t.Context(), []string{"--yes", "apply", path}); !errors.As(err, &exit) || exit.ExitCode() != 42 {
		t.Fatalf("expected native exit 42, got %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("continued after a failed install")
	}
}

func TestApplyRejectsUnknownManagerEvenAfterLocalChoice(t *testing.T) {
	state := packageFixture(t)
	path := writeProfile(t, "brew:demo | other:demo\n")
	if err := run(t.Context(), []string{"--yes", "apply", path}); err == nil {
		t.Fatal("accepted an unknown source")
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("installed a package from an invalid profile")
	}
}

func TestProfileRechecksDependencies(t *testing.T) {
	state := packageFixture(t)
	dir := filepath.Dir(state)
	const manager = `#!/bin/sh
set -eu
case "$*" in
	"list --formula --versions")
		if [ -e "$STATE" ]; then printf 'demo 2\nnoop 2\n'; fi ;;
	"install --formula demo") echo ok > "$STATE" ;;
	*) echo "unexpected second installation" >&2; exit 27 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte(manager), 0700); err != nil {
		t.Fatal(err)
	}
	path := writeProfile(t, "brew:demo\nbrew:noop\n")
	if err := run(t.Context(), []string{"--yes", "apply", path}); err != nil {
		t.Fatalf("a dependency was installed twice: %v", err)
	}
	if b, err := os.ReadFile(state); err != nil || string(b) != "ok\n" {
		t.Fatalf("expected demo installation, got %q, %v", b, err)
	}
}

func TestProfileSkipsWithoutCatalogWhenExplicitlyInstalled(t *testing.T) {
	state := packageFixture(t)
	if err := os.WriteFile(state, []byte("1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AUTOMA_CACHE_DIR", t.TempDir())
	if err := run(t.Context(), []string{"apply", writeProfile(t, "brew:demo\n")}); err != nil {
		t.Fatalf("installed ID should require no changes: %v", err)
	}
}
