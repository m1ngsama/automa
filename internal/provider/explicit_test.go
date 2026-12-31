//go:build darwin || linux

package provider

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func explicitManager(t *testing.T, name, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+body+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func wantExplicit(t *testing.T, source string, want ...string) {
	t.Helper()
	got, err := Explicit(t.Context(), source)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Explicit(%q) returned %q, %v, want %q", source, got, err, want)
	}
}

func TestExplicitBrewPreservesTap(t *testing.T) {
	explicitManager(t, "brew", `
[ "$HOMEBREW_NO_AUTO_UPDATE" = 1 ]
[ "$*" = "list --formula --installed-on-request --full-name" ]
printf 'vendor/tap/editor\npython@3.13\n'
`)
	wantExplicit(t, "brew", "python@3.13", "vendor/tap/editor")
}

func TestExplicitAPTNativeOnly(t *testing.T) {
	t.Setenv("ARCH", runtime.GOARCH)
	explicitManager(t, "apt-mark", `
[ "$*" = showmanual ]
printf 'fonts:all\neditor:foreign\neditor:%s\nother:foreign\ng++\n' "$ARCH"
`)
	wantExplicit(t, "apt", "editor", "fonts", "g++")
}

func TestExplicitDNFDeduplicatesNames(t *testing.T) {
	explicitManager(t, "dnf", `
[ "$1 $2 $3 $4 $5" = "--cacheonly --quiet repoquery --userinstalled --queryformat" ]
[ "$6" = "%{name}
" ]
printf 'kernel\n\neditor\nkernel\n'
`)
	wantExplicit(t, "dnf", "editor", "kernel")
}

func TestExplicitPacmanEmpty(t *testing.T) {
	explicitManager(t, "pacman", `
[ "$*" = "-Qqe --color never" ] || exit 2
exit 1
`)
	wantExplicit(t, "pacman")
}

func TestExplicitPacmanFailure(t *testing.T) {
	explicitManager(t, "pacman", "echo 'database error' >&2\nexit 1")
	if ids, err := Explicit(t.Context(), "pacman"); ids != nil || err == nil || !strings.Contains(err.Error(), "database error") {
		t.Fatalf("pacman failure returned %q, %v, want only the diagnostic", ids, err)
	}
}

func TestExplicitCasks(t *testing.T) {
	explicitManager(t, "brew", `
[ "$*" = "list --cask --versions" ]
printf 'editor 1.2 1.3\n'
`)
	wantExplicit(t, "cask", "editor")
}

func TestExplicitFlatpakScope(t *testing.T) {
	explicitManager(t, "flatpak", `
printf 'org.test.Editor\tstable\tflathub\t1\tabc\tx86_64\norg.test.Other\tstable\tother\t2\tdef\tx86_64\n'
`)
	wantExplicit(t, "flatpak", "org.test.Editor")
}

func TestExplicitWinGetScope(t *testing.T) {
	explicitManager(t, "winget", `
[ "$1" = export ]
printf '%s' '{"Sources":[{"SourceDetails":{"Name":"winget"},"Packages":[{"PackageIdentifier":"Vendor,Inc.Editor","Version":"2.0"}]},{"SourceDetails":{"Name":"other"},"Packages":[{"PackageIdentifier":"Vendor.Other","Version":"1"}]}]}' > "$7"
`)
	wantExplicit(t, "winget", "Vendor,Inc.Editor")
}

func TestExplicitRejectsMalformedRows(t *testing.T) {
	explicitManager(t, "apt-mark", "printf 'editor\\ninvalid|injected\\n'")
	if ids, err := Explicit(t.Context(), "apt"); ids != nil || err == nil {
		t.Fatalf("malformed apt-mark output returned %q, %v, want only an error", ids, err)
	}
}
