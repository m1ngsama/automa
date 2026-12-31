package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExportDoesNotSubstituteThirdPartyCasks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	const brew = `#!/bin/sh
case "$*" in
	"list --cask --versions") printf 'example 1\nfirefox 2\n' ;;
	"list --cask --full-name -1") printf 'example\nvendor/tap/firefox\n' ;;
	*) exit 3 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte(brew), 0700); err != nil {
		t.Fatal(err)
	}
	body, err := commandOutput(t, "export", "--portable", "cask")
	if err != nil || body != "cask:example\n" {
		t.Fatalf("want only the official cask, got %q, %v", body, err)
	}
}
