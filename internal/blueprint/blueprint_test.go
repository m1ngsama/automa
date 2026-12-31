package blueprint_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/blueprint"
	"github.com/m1ngsama/automa/internal/project"
)

func TestCatalogProjects(t *testing.T) {
	root := t.TempDir()
	services := blueprint.Search("")
	if len(services) == 0 {
		t.Fatal("no built-in services")
	}
	for _, s := range services {
		t.Run(s.Name, func(t *testing.T) {
			if err := s.Create(root, s.Name); err != nil {
				t.Fatal(err)
			}
			var output, diagnostics strings.Builder
			err := project.Run(t.Context(), root, s.Name, []string{"config", "--images"}, nil, &output, &diagnostics)
			if err != nil {
				t.Fatalf("docker compose config failed: %v\n%s", err, diagnostics.String())
			}
			if got := strings.TrimSpace(output.String()); got != s.Image || !strings.Contains(got, "@sha256:") {
				t.Fatalf("Compose image = %q, want pinned image %q", got, s.Image)
			}
			if !strings.Contains(s.Compose, "127.0.0.1:") {
				t.Fatalf("no loopback binding in %q", s.Compose)
			}
		})
	}
}

func TestCreateOnlyNewProjects(t *testing.T) {
	root := t.TempDir()
	s := blueprint.Search("nginx")[0]
	if err := s.Create(root, "test-site_1"); err != nil {
		t.Fatal(err)
	}
	if names, err := project.List(root); err != nil || !slices.Equal(names, []string{"test-site_1"}) {
		t.Fatalf("list = %q, %v", names, err)
	}
	if err := blueprint.Search("memcached")[0].Create(root, "test-site_1"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("reusing an existing project returned %v", err)
	}
	b, err := os.ReadFile(filepath.Join(root, "test-site_1", "compose.yaml"))
	if err != nil || string(b) != s.Compose {
		t.Fatalf("initial project changed: %q, %v", b, err)
	}
}

func TestCreateRejectsUnsafeNames(t *testing.T) {
	root := filepath.Join(t.TempDir(), "projects")
	for _, name := range []string{"", ".", "..", "../escape", `..\escape`, "/absolute", "nested/path", "-flag", "_private", "Upper", "not valid"} {
		t.Run(name, func(t *testing.T) {
			if err := blueprint.Search("nginx")[0].Create(root, name); err == nil {
				t.Fatalf("accepted project name %q", name)
			}
		})
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid inputs touched the project root: %v", err)
	}
}
