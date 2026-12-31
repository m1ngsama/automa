package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

func TestDiffReportsAmbiguousShortNames(t *testing.T) {
	dir := filepath.Dir(packageFixture(t))
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := catalog.Open(filepath.Join(dir, "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Sync(t.Context(), "cask", func(_ context.Context, emit func(provider.Package) error) error {
		return emit(provider.Package{Source: "cask", ID: "demo"})
	})
	if err = errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	path := writeProfile(t, "demo\ncask:demo | brew:demo\n")
	body, err := commandOutput(t, "--json", "diff", path)
	if err != errDifferences {
		t.Fatal(body, err)
	}
	var rows []difference
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Status != "ambiguous" || !slices.Equal(rows[0].Candidates, []string{"brew:demo", "cask:demo"}) ||
		rows[1].Status != "missing" || rows[1].Package != "cask:demo" {
		t.Fatalf("unexpected resolution: %s", body)
	}
	out, err := commandOutput(t, "diff", "--missing", path)
	if err != nil || out != "cask:demo\n" {
		t.Fatalf("expected only cask:demo, got %q, %v", out, err)
	}
}
