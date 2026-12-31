package project

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeProject(t *testing.T, root, name, config string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestList(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "zulu", "")
	writeProject(t, root, ".hidden", "")
	writeProject(t, root, "nested/sub", "")
	writeProject(t, root, "alpha", "")
	if err := os.MkdirAll(filepath.Join(root, "invalid", "compose.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	names, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"alpha", "zulu"}) {
		t.Fatalf("List returned %q, want [alpha zulu]", names)
	}
}

func TestCheckEmpty(t *testing.T) {
	err := Check(t.Context(), t.TempDir(), io.Discard, io.Discard)
	if !errors.Is(err, ErrNoProjects) {
		t.Fatalf("Check returned %v, want ErrNoProjects", err)
	}
}

func TestRunRejectsNestedPath(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "nested/demo", "")
	err := Run(t.Context(), root, "nested/demo", []string{"config"}, nil, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Invalid project name") {
		t.Fatalf("Run accepted a nested project or returned the wrong error: %v", err)
	}
}

func TestRunForwardsInput(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "demo", "invalid")
	t.Setenv("COMPOSE_ENV_FILES", "missing.env")
	input := strings.NewReader("services: {web: {image: nginx}}\n")
	var output, diag strings.Builder
	err := Run(t.Context(), root, "demo", []string{"-f", "-", "config", "--images"}, input, &output, &diag)
	if err != nil {
		t.Fatalf("config --images failed: %v\n%s", err, diag.String())
	}
	if got := strings.TrimSpace(output.String()); got != "nginx" {
		t.Fatalf("config --images returned %q, want nginx", got)
	}
}

func TestCheckOnePreservesComposeError(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "demo", "services: [")
	var diag strings.Builder
	err := CheckOne(t.Context(), root, "demo", &diag)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || diag.Len() == 0 {
		t.Fatalf("invalid Compose file returned %v with stderr %q, want a Compose exit error and diagnostic", err, diag.String())
	}
}
