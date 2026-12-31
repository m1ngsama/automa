package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func validatePortableIDs() error {
	owners := make(map[string]string)
	for name, ids := range portable {
		if !validShortName(name) || strings.ToLower(name) != name || len(ids) < 2 {
			return fmt.Errorf("invalid portable group %q: %v", name, ids)
		}
		sources := make(map[string]string)
		for _, target := range ids {
			source, id := splitTarget(target)
			if err := provider.ValidateID(source, id); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if other := sources[source]; other != "" {
				return fmt.Errorf("%s maps to both %s and %s", name, other, target)
			}
			if other := owners[strings.ToLower(target)]; other != "" {
				return fmt.Errorf("%s belongs to both %s and %s", target, other, name)
			}
			sources[source] = target
			owners[strings.ToLower(target)] = name
		}
	}
	return nil
}

func TestPortableIDs(t *testing.T) {
	if err := validatePortableIDs(); err != nil {
		t.Fatal(err)
	}
}

func TestPortableNamesAcrossDistributions(t *testing.T) {
	fd := portable["fd"]
	if !slices.Contains(fd, "brew:fd") || !slices.Contains(fd, "apt:fd-find") || !slices.Contains(fd, "dnf:fd-find") ||
		!slices.Contains(fd, "pacman:fd") || !slices.Contains(fd, "winget:sharkdp.fd") {
		t.Fatalf("fd lacks one of its native package IDs: %v", fd)
	}
	if !slices.Contains(portable["gh"], "pacman:github-cli") {
		t.Fatalf("gh lacks the Arch package ID: %v", portable["gh"])
	}
}

func TestPortableVariantsStayDistinct(t *testing.T) {
	firefox := portable["firefox"]
	if slices.Contains(firefox, "apt:firefox-esr") || !slices.Contains(firefox, "flatpak:org.mozilla.firefox") {
		t.Fatalf("expected regular Firefox without ESR: %v", firefox)
	}
	ripgrep := portable["ripgrep"]
	if !slices.Contains(ripgrep, "winget:BurntSushi.ripgrep.MSVC") || slices.Contains(ripgrep, "winget:BurntSushi.ripgrep.GNU") {
		t.Fatalf("expected only the MSVC build of ripgrep on Windows: %v", ripgrep)
	}
}
