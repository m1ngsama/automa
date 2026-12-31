package main

import (
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func TestProfileRejectsInvalidInput(t *testing.T) {
	check := func(input string) {
		t.Helper()
		if _, err := readProfile(strings.NewReader(input)); err == nil {
			t.Fatalf("accepted invalid profile (length %d)", len(input))
		}
	}
	check("# no software\n")
	check("brew:hello | ")
	check("brew:hello | apt:--fix-broken")
	check("brew:hello | hello")
	check("apt:hello && touch file")
	check("winget:Company.Name\n--yes")
	check("git\n" + strings.Repeat("#123456\n", 1<<17))
}

func TestProfileAmbiguityAndExplicitPriority(t *testing.T) {
	a := provider.Package{Source: "brew", ID: "demo"}
	b := provider.Package{Source: "cask", ID: "demo"}
	records := map[string]provider.Package{key(a): a, key(b): b}
	r := requirement{line: 1, names: []string{key(b), key(a)}}
	if _, err := r.resolve(records, nil, nil); err == nil || !strings.Contains(err.Error(), "choose a specific package") {
		t.Fatalf("expected ambiguity, got %v", err)
	}
	r.ordered = true
	s, err := r.resolve(records, nil, nil)
	if err != nil || s.Source != "cask" || s.Action != "install" {
		t.Fatalf("expected first explicit choice, got %+v, %v", s, err)
	}
	b.Blocked = "requires macOS"
	records[key(b)] = b
	s, err = r.resolve(records, nil, nil)
	if err != nil || s.Source != "brew" {
		t.Fatalf("expected compatible choice, got %+v, %v", s, err)
	}
}

func TestProfileRejectsControlCharacters(t *testing.T) {
	if _, err := readProfile(strings.NewReader("git\x1b[2J\n")); err == nil {
		t.Fatal("accepted an escape sequence in a short package name")
	}
}
