package main

import (
	"context"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

func TestSelectRequiresSource(t *testing.T) {
	packages := []provider.Package{{Source: "apt", ID: "alfred"}, {Source: "cask", ID: "alfred"}}
	if _, err := selectPackage(packages); err == nil {
		t.Fatal("auto-selected an ambiguous ID")
	}
	if _, err := selectPackage(nil); err == nil {
		t.Fatal("selected a nonexistent package")
	}
}

func TestActionsRequireLocalSource(t *testing.T) {
	if _, err := prepare(t.Context(), "install", provider.Package{ID: "example", Source: "winget"}, []string{"brew"}); err == nil {
		t.Fatal("accepted an unavailable manager")
	}
	if _, err := prepare(t.Context(), "install", provider.Package{ID: "example", Source: "brew", Disabled: true}, []string{"brew"}); err == nil {
		t.Fatal("accepted a disabled package")
	}
}

func TestExactAliases(t *testing.T) {
	c, err := catalog.Open(t.TempDir() + "/packages.db")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, err = c.Sync(t.Context(), "apt", func(_ context.Context, emit func(provider.Package) error) error {
		return emit(provider.Package{Source: "apt", ID: "fd-find"})
	})
	if err != nil {
		t.Fatal(err)
	}
	found, err := lookup(t.Context(), c, "fd")
	if err != nil || len(found) != 1 || found[0].ID != "fd-find" {
		t.Fatal(found, err)
	}
	if got, err := lookup(t.Context(), c, "apt:fd"); err != nil || len(got) != 0 {
		t.Fatal("explicit source must require an exact native ID", got, err)
	}
}

func TestNoImplicitConfirmation(t *testing.T) {
	if err := confirm("Remove foo?", false); err == nil {
		t.Fatal("confirmed without a terminal")
	}
}

func TestPlatformMismatchStopsInstall(t *testing.T) {
	p := provider.Package{Source: "brew", ID: "example", Blocked: "requires Linux"}
	if _, err := prepare(t.Context(), "install", p, []string{"brew"}); err == nil || !strings.Contains(err.Error(), p.Blocked) {
		t.Fatalf("expected platform mismatch, got %v", err)
	}
}
