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

func TestProfileScoopOriginConflict(t *testing.T) {
	other := provider.Entry{Source: "scoop", ID: "extras/FD", Version: "1"}
	fd := provider.Package{Source: "scoop", ID: "main/fd"}
	records := map[string]provider.Package{key(fd): fd}
	r := requirement{line: 1, names: []string{key(fd)}}
	installed := map[string]provider.Entry{"scoop:extras/fd": other}
	if _, err := r.resolve(records, installed, nil); err == nil || !strings.Contains(err.Error(), "extras") {
		t.Fatalf("expected an origin conflict before installing main/fd, got %v", err)
	}
}

func TestProfileScoopConflictUsesExplicitAlternative(t *testing.T) {
	fd := provider.Package{Source: "scoop", ID: "main/fd"}
	other := provider.Package{Source: "scoop", ID: "extras/fd"}
	winget := provider.Package{Source: "winget", ID: "sharkdp.fd"}
	records := map[string]provider.Package{key(fd): fd, key(winget): winget}
	planned := newSelection(nil)
	planned.add(other)
	r := requirement{line: 2, ordered: true, names: []string{key(fd), key(winget)}}
	s, err := r.resolve(records, nil, planned)
	if err != nil || s.Package != winget || len(s.alternatives) != 1 {
		t.Fatalf("wanted only WinGet after selecting extras/fd, got %+v, %v", s, err)
	}
}
