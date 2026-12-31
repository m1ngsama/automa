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

func packageFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	state := filepath.Join(dir, "installed")
	t.Setenv("AUTOMA_CACHE_DIR", dir)
	t.Setenv("PATH", dir)
	t.Setenv("STATE", state)
	const manager = `#!/bin/sh
set -eu
case "$*" in
    "list --formula --versions")
        if [ -s "$STATE" ]; then read -r version < "$STATE"; echo "demo $version"; fi ;;
    "install --formula demo") echo 1 > "$STATE" ;;
    "upgrade --formula demo") echo 2 > "$STATE" ;;
    "uninstall --formula demo") : > "$STATE" ;;
    "install --formula noop") exit 0 ;;
    "install --formula broken") exit 42 ;;
    *) echo "unexpected arguments: $*" >&2; exit 3 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte(manager), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := catalog.Open(filepath.Join(dir, "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Sync(t.Context(), "brew", func(_ context.Context, emit func(provider.Package) error) error {
		for _, name := range []string{"demo", "noop", "broken"} {
			if err := emit(provider.Package{Source: "brew", ID: name, Version: "2"}); err != nil {
				return err
			}
		}
		return nil
	})
	if err = errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestPackageLifecycle(t *testing.T) {
	state := packageFixture(t)
	if err := run(t.Context(), []string{"plan", "brew:demo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("plan touched the installed state")
	}
	if err := run(t.Context(), []string{"--yes", "install", "brew:DEMO"}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(state); err != nil || string(got) != "1\n" {
		t.Fatalf("install: %q, %v", got, err)
	}
	if err := run(t.Context(), []string{"--yes", "update", "demo"}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(state); err != nil || string(got) != "2\n" {
		t.Fatalf("upgrade: %q, %v", got, err)
	}
	if err := run(t.Context(), []string{"--yes", "remove", "demo"}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(state); err != nil || len(got) > 0 {
		t.Fatalf("remove: %q, %v", got, err)
	}
}

func TestManagerFailures(t *testing.T) {
	packageFixture(t)
	var exit *exec.ExitError
	if err := run(t.Context(), []string{"--yes", "install", "broken"}); !errors.As(err, &exit) || exit.ExitCode() != 42 {
		t.Fatalf("wrong exit status: %v", err)
	}
	if err := run(t.Context(), []string{"--yes", "install", "noop"}); err == nil || !strings.Contains(err.Error(), "not found after install") {
		t.Fatalf("missing post-install check: %v", err)
	}
}

func TestDeployChecksServicesBeforeStarting(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("AUTOMA_ROOT", root)
	projectDir := filepath.Join(root, "status")
	if err := os.Mkdir(projectDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "compose.yaml"), []byte("services: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const docker = `#!/bin/sh
set -eu
case "$*" in
    "compose config --services") echo "$SERVICES" ;;
    "compose up --wait") echo started > state ;;
    *) echo "unexpected arguments: $*" >&2; exit 3 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "docker"), []byte(docker), 0700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(projectDir, "state")
	t.Setenv("SERVICES", "")
	if err := run(t.Context(), []string{"deploy", "status"}); err == nil || !strings.Contains(err.Error(), "no active services") {
		t.Fatalf("empty project returned %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("started an empty project")
	}
	t.Setenv("SERVICES", "web")
	if err := run(t.Context(), []string{"deploy", "status"}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(state); err != nil || string(got) != "started\n" {
		t.Fatalf("deploy: %q, %v", got, err)
	}
}
