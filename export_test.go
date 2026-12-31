//go:build darwin || linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

func commandOutput(t *testing.T, args ...string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdout")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	defer func() { os.Stdout = saved }()
	os.Stdout = f
	runErr := run(t.Context(), args)
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), runErr
}

func TestExportRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("AUTOMA_CACHE_DIR", filepath.Join(dir, "unused"))
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\nprintf 'zlib\\nfd\\nfd\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	exact, err := commandOutput(t, "export", "brew", "brew")
	if err != nil || exact != "brew:fd\nbrew:zlib\n" {
		t.Fatalf("exact export = %q, %v", exact, err)
	}
	text, err := commandOutput(t, "export", "--portable", "brew")
	if err != nil {
		t.Fatal(err)
	}
	reqs, err := readProfile(strings.NewReader(text))
	if err != nil || len(reqs) != 2 || reqs[0].names[0] != "brew:fd" ||
		!slices.Contains(reqs[0].names, "apt:fd-find") || !slices.Equal(reqs[1].names, []string{"brew:zlib"}) {
		t.Fatalf("reimport of %q = %v, %v", text, reqs, err)
	}
	json, err := commandOutput(t, "--json", "export", "brew")
	if err != nil || json != `["brew:fd","brew:zlib"]`+"\n" {
		t.Fatalf("JSON export = %q, %v", json, err)
	}
	if _, err := os.Stat(os.Getenv("AUTOMA_CACHE_DIR")); !os.IsNotExist(err) {
		t.Fatal("export opened the cache")
	}
}

func TestExportKeepsNativeIDFirst(t *testing.T) {
	lines, warnings := exportLines([]string{"winget:sharkdp.fd", "apt:firefox-esr", "winget:BurntSushi.ripgrep.GNU"}, true)
	if len(warnings) != 0 || len(lines) != 3 || lines[0] != "apt:firefox-esr" || lines[1] != "winget:BurntSushi.ripgrep.GNU" ||
		!strings.HasPrefix(lines[2], "winget:sharkdp.fd | brew:fd | apt:fd-find") {
		t.Fatalf("export returned %q, %v", lines, warnings)
	}
}

func TestExportDeduplicatesAndReportsUnsupportedIDs(t *testing.T) {
	lines, warnings := exportLines([]string{"brew:vendor/tap/fd", "apt:g++", "brew:fd", "apt:fd-find"}, true)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "apt:fd-find | brew:fd") || len(warnings) != 2 {
		t.Fatalf("got %q, %v, want one fd group and two warnings", lines, warnings)
	}
}

func TestExportWithholdsIncompleteOutput(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\necho partial\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	out, err := commandOutput(t, "export", "brew")
	if err == nil || out != "" {
		t.Fatalf("export after failure = %q, %v", out, err)
	}
}

func TestAliasesMatchOnlyTheirOwnSource(t *testing.T) {
	db, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Sync(t.Context(), "brew", func(_ context.Context, emit func(provider.Package) error) error {
		if err := emit(provider.Package{Source: "brew", ID: "gh"}); err != nil {
			return err
		}
		return emit(provider.Package{Source: "brew", ID: "github-cli"})
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Sync(t.Context(), "pacman", func(_ context.Context, emit func(provider.Package) error) error {
		return emit(provider.Package{Source: "pacman", ID: "github-cli"})
	})
	if err != nil {
		t.Fatal(err)
	}
	found, err := lookup(t.Context(), db, "GH")
	if err != nil || len(found) != 2 || key(found[0]) != "brew:gh" || key(found[1]) != "pacman:github-cli" {
		t.Fatalf("GH matched %v, %v", found, err)
	}
}
