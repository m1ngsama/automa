package project

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestServicesEmpty(t *testing.T) {
	got, err := Services(t.Context(), t.TempDir(), "")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty root returned %#v, %v, want []", got, err)
	}
}

func TestServicesActiveAndOrdered(t *testing.T) {
	t.Setenv("COMPOSE_PROFILES", "")
	t.Setenv("AUTOMA_IMAGE", "nginx:alpine")
	t.Setenv("AUTOMA_TOKEN", "private-value")
	root := t.TempDir()
	writeProject(t, root, "blog", `services:
  web:
    image: ${AUTOMA_IMAGE}
    environment:
      TOKEN: ${AUTOMA_TOKEN}
  debug:
    image: busybox
    profiles: [debug]
  api:
    build: .
`)
	writeProject(t, root, "archive", "services: {db: {image: postgres}}")
	got, err := Services(t.Context(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"project":"archive","name":"db","image":"postgres"},{"project":"blog","name":"api"},{"project":"blog","name":"web","image":"nginx:alpine"}]`
	if string(data) != want {
		t.Fatalf("service metadata = %s, want %s", data, want)
	}
}

func TestServicesLiteralSearch(t *testing.T) {
	t.Setenv("COMPOSE_PROFILES", "jobs")
	root := t.TempDir()
	writeProject(t, root, "demo", "services: {worker: {image: 'alpine:3.22', profiles: [jobs]}, db: {image: redis}}")
	worker := Service{Project: "demo", Name: "worker", Image: "alpine:3.22"}
	db := Service{Project: "demo", Name: "db", Image: "redis"}
	check := func(query string, want ...Service) {
		t.Helper()
		got, err := Services(t.Context(), root, query)
		if err != nil || got == nil || !slices.Equal(got, want) {
			t.Fatalf("query %q returned %#v, %v, want %#v", query, got, err, want)
		}
	}
	check("EMO", db, worker)
	check("WORK", worker)
	check("PINE:3.", worker)
	check(".*")
}

func TestServicesInvalidProject(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "valid", "services: {web: {image: nginx}}")
	t.Setenv("AUTOMA_MISSING", "")
	writeProject(t, root, "broken", "services: {db: {image: '${AUTOMA_MISSING:?private-diagnostic}'}}")
	got, err := Services(t.Context(), root, "")
	var exit *exec.ExitError
	if got != nil || !errors.As(err, &exit) || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("invalid project returned %#v, %v, want an error naming broken", got, err)
	}
	if strings.Contains(err.Error(), "private-diagnostic") || len(exit.Stderr) != 0 {
		t.Fatal("service discovery exposed Compose diagnostics")
	}
}

func TestServicesMissingDocker(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "demo", "services: {web: {image: nginx}}")
	t.Setenv("PATH", t.TempDir())
	_, err := Services(t.Context(), root, "")
	if !errors.Is(err, exec.ErrNotFound) || !strings.Contains(err.Error(), "docker") {
		t.Fatalf("missing Docker returned %v, want a Docker lookup error", err)
	}
}

func TestServicesCanceled(t *testing.T) {
	root := t.TempDir()
	writeProject(t, root, "demo", "services: {web: {image: nginx}}")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Services(ctx, root, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled search returned %v, want context.Canceled", err)
	}
}
