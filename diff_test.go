//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

func TestDiffReportsEveryRequirement(t *testing.T) {
	state := packageFixture(t)
	if err := os.WriteFile(state, []byte("1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := writeProfile(t, "# selected tools\nwinget:Foreign.App\n\nbrew:demo\nbrew:noop\nbrew:noop\nbrew:missing\n")
	text, err := commandOutput(t, "--json", "diff", path)
	if err != errDifferences {
		t.Fatalf("want a difference, got %q, %v", text, err)
	}
	var rows []difference
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 || rows[0].Line != 2 || rows[0].Status != "unavailable" || rows[0].Reason == "" ||
		rows[1].Line != 4 || rows[1].Status != "installed" || rows[1].Installed != "1" ||
		rows[2].Status != "missing" || rows[2].Package != "brew:noop" || rows[3].Status != "missing" ||
		rows[4].Status != "unavailable" || !strings.Contains(rows[4].Reason, "sync") {
		t.Fatalf("unexpected diff: %s", text)
	}
	missing, err := commandOutput(t, "diff", "--missing", path)
	if err != nil || missing != "brew:noop\n" {
		t.Fatalf("want only brew:noop, got %q, %v", missing, err)
	}
	if body, err := os.ReadFile(state); err != nil || string(body) != "1\n" {
		t.Fatalf("diff changed installed software: %q, %v", body, err)
	}
}

func TestMissingListHonorsOverlappingAlternatives(t *testing.T) {
	packageFixture(t)
	path := writeProfile(t, "brew:demo\nbrew:noop | brew:demo\n")
	out, err := commandOutput(t, "--json", "diff", "--missing", path)
	if err != nil || out != `["brew:demo"]`+"\n" {
		t.Fatalf("both requirements can use brew:demo, got %q, %v", out, err)
	}
}

func TestDiffWorksWithoutCatalog(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("AUTOMA_CACHE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\ncase \"$*\" in *--formula*) echo 'demo 1' ;; esac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	path := writeProfile(t, "demo\nwinget:Vendor.App | brew:demo\n")
	out, err := commandOutput(t, "diff", path)
	if err != nil || !strings.Contains(out, "2 installed, 0 missing") {
		t.Fatalf("expected two satisfied lines, got %q, %v", out, err)
	}
	out, err = commandOutput(t, "--json", "diff", "--missing", path)
	if err != nil || out != "[]\n" {
		t.Fatalf("expected no missing IDs, got %q, %v", out, err)
	}
}

func TestDiffDoesNotMaskManagerFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("AUTOMA_CACHE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\necho disconnected >&2\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	out, err := commandOutput(t, "diff", "--missing", writeProfile(t, "brew:demo\n"))
	if err == nil || err == errDifferences || !strings.Contains(err.Error(), "disconnected") || out != "" {
		t.Fatalf("manager failure returned %q, %v", out, err)
	}
}

func TestDiffWithoutLocalManagers(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("AUTOMA_CACHE_DIR", t.TempDir())
	out, err := commandOutput(t, "diff", writeProfile(t, "git\napt:git\n"))
	if err != errDifferences || !strings.Contains(out, "2 unavailable") {
		t.Fatalf("want two unavailable lines, got %q, %v", out, err)
	}
}

func TestDiffDoesNotInstallDisabledOrAmbiguousIDs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("AUTOMA_CACHE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := catalog.Open(filepath.Join(dir, "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Sync(t.Context(), "brew", func(_ context.Context, emit func(provider.Package) error) error {
		if err := emit(provider.Package{Source: "brew", ID: "old", Disabled: true}); err != nil {
			return err
		}
		if err := emit(provider.Package{Source: "brew", ID: "wrong", Blocked: "requires another platform"}); err != nil {
			return err
		}
		return emit(provider.Package{Source: "brew", ID: "git"})
	})
	if err = errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	out, err := commandOutput(t, "diff", writeProfile(t, "brew:old\nbrew:wrong\n"))
	if err != errDifferences || !strings.Contains(out, "disabled") || !strings.Contains(out, "requires another platform") {
		t.Fatalf("expected two reasons, got %q, %v", out, err)
	}
	out, err = commandOutput(t, "diff", "--missing", writeProfile(t, "brew:old | brew:git\nbrew:wrong\n"))
	if err != nil || !slices.Equal(strings.Fields(out), []string{"brew:git"}) {
		t.Fatalf("expected only brew:git, got %q, %v", out, err)
	}
}
