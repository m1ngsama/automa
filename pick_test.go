//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func fakePicker(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "fzf"), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestMultiSelectionPreservesListOrder(t *testing.T) {
	t.Setenv("FZF_DEFAULT_OPTS", "--print-query")
	fakePicker(t, `
[ -z "$FZF_DEFAULT_OPTS" ]
case "$*" in *--multi*) ;; *) exit 9 ;; esac
printf 'brew:git\r\nbrew:fd | apt:fd-find\r\n'
`)
	choices := []string{"brew:fd | apt:fd-find", "brew:fzf", "brew:git"}
	got, err := pick(t.Context(), "Export", choices, true)
	if err != nil || !slices.Equal(got, []string{choices[0], choices[2]}) {
		t.Fatalf("unexpected selected lines: %q, %v", got, err)
	}
}

func TestMultiSelectionRejectsUnexpectedPackages(t *testing.T) {
	fakePicker(t, "printf 'brew:git\\napt:extra\\n'")
	got, err := pick(t.Context(), "Export", []string{"brew:git"}, true)
	if err == nil || got != nil {
		t.Fatalf("expected no packages, got %q, %v", got, err)
	}
}

func TestSingleSelectionRejectsMultipleLines(t *testing.T) {
	fakePicker(t, "printf 'Search packages\\nSync catalogs\\n'")
	got, err := choose(t.Context(), "automa", "Search packages", "Sync catalogs")
	if err == nil || got != "" {
		t.Fatalf("expected one menu item or an error, got %q, %v", got, err)
	}
}

func TestSelectionCancelWithholdsOutput(t *testing.T) {
	fakePicker(t, "echo brew:git\nexit 130")
	got, err := pick(t.Context(), "Export", []string{"brew:git"}, true)
	if got != nil || err == nil {
		t.Fatalf("cancel returned %q, %v", got, err)
	}
}
