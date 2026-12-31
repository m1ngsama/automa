package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

type requirement struct {
	line    int
	names   []string
	ordered bool
}

type step struct {
	Line   int    `json:"line"`
	Action string `json:"action"`
	details
	alternatives []provider.Package
}

func validShortName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return !unicode.IsGraphic(r) || unicode.IsSpace(r) || r == ':'
	})
}

func readProfile(input io.Reader) ([]requirement, error) {
	reader := &io.LimitedReader{R: input, N: (1 << 20) + 1}
	scan := bufio.NewScanner(reader)
	var requirements []requirement
	for line := 1; scan.Scan(); line++ {
		raw := strings.TrimSpace(strings.TrimPrefix(scan.Text(), "\ufeff"))
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		names := strings.Split(raw, "|")
		for i, part := range names {
			name := strings.TrimSpace(part)
			src, id := splitTarget(name)
			if src != "" {
				if err := provider.ValidateID(src, id); err != nil {
					return nil, fmt.Errorf("line %d: %w", line, err)
				}
			} else if len(names) != 1 || !validShortName(name) {
				return nil, fmt.Errorf("line %d: use a single package name or source:id alternatives separated by |", line)
			}
			names[i] = name
		}
		requirements = append(requirements, requirement{line, names, len(names) > 1})
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if reader.N == 0 {
		return nil, errors.New("package list exceeds 1 MiB")
	}
	if len(requirements) == 0 {
		return nil, errors.New("empty package list")
	}
	return requirements, nil
}

func loadProfile(path string) ([]requirement, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	reqs, err := readProfile(file)
	return reqs, errors.Join(err, file.Close())
}

func localRequirements(requirements []requirement, local []string) ([]requirement, []string) {
	var ids []string
	out := make([]requirement, len(requirements))
	for i, r := range requirements {
		var names []string
		targets := r.names
		firstSource, id := splitTarget(r.names[0])
		if firstSource == "" {
			targets = slices.Clone(aliases[strings.ToLower(id)])
			for _, s := range local {
				targets = append(targets, s+":"+id)
			}
		}
		for _, target := range targets {
			src, id := splitTarget(target)
			if !slices.Contains(local, src) {
				continue
			}
			names = append(names, strings.ToLower(target))
			ids = append(ids, id)
		}
		r.names = names
		out[i] = r
	}
	return out, ids
}

type profileState struct {
	local     []requirement
	cached    map[string]provider.Package
	installed map[string]provider.Entry
}

func inspectProfile(ctx context.Context, db *catalog.Catalog, requirements []requirement) (*profileState, error) {
	managers := provider.Available()
	local, ids := localRequirements(requirements, managers)
	state := &profileState{local: local}
	if len(ids) == 0 {
		return state, nil
	}
	records, err := db.Named(ctx, ids)
	if err != nil {
		return nil, err
	}
	state.cached = make(map[string]provider.Package, len(records))
	for _, p := range records {
		state.cached[strings.ToLower(key(p))] = p
	}
	var sources []string
	for i, r := range local {
		if src, id := splitTarget(requirements[i].names[0]); src == "" {
			r.names = state.shortNames(strings.ToLower(id), r.names)
			local[i] = r
		}
		for _, name := range r.names {
			src, _ := splitTarget(name)
			if !slices.Contains(sources, src) {
				sources = append(sources, src)
			}
		}
	}
	entries, err := inventory(ctx, sources, false)
	if err != nil {
		return nil, err
	}
	state.installed = make(map[string]provider.Entry, len(entries))
	for _, e := range entries {
		state.installed[strings.ToLower(e.Source+":"+e.ID)] = e
	}
	return state, nil
}

func (state *profileState) shortNames(id string, names []string) []string {
	known := names[:0]
	for _, name := range names {
		_, cached := state.cached[name]
		matches := func(target string) bool { return strings.EqualFold(target, name) }
		if cached || slices.ContainsFunc(portable[id], matches) || slices.ContainsFunc(aliases[id], matches) {
			known = append(known, name)
		}
	}
	if len(known) == 0 {
		return names
	}
	return known
}

type packageSelection struct {
	seen  map[string]bool
	scoop map[string]string
}

func newSelection(installed map[string]provider.Entry) *packageSelection {
	p := &packageSelection{seen: map[string]bool{}, scoop: map[string]string{}}
	for _, e := range installed {
		if e.Source == "scoop" {
			p.scoop[scoopApp(e.ID)] = e.ID
		}
	}
	return p
}

func scoopApp(id string) string {
	_, name, _ := strings.Cut(id, "/")
	return strings.ToLower(name)
}

func (p *packageSelection) add(pkg provider.Package) bool {
	name := strings.ToLower(key(pkg))
	if p.seen[name] {
		return false
	}
	p.seen[name] = true
	if pkg.Source == "scoop" {
		p.scoop[scoopApp(pkg.ID)] = pkg.ID
	}
	return true
}

func planProfile(ctx context.Context, db *catalog.Catalog, requirements []requirement) ([]step, error) {
	state, err := inspectProfile(ctx, db, requirements)
	if err != nil {
		return nil, err
	}
	var steps []step
	planned := newSelection(state.installed)
	for _, r := range state.local {
		s, err := r.resolve(state.cached, state.installed, planned)
		if err == nil && s.Action == "install" {
			s.details, err = withVersion(s.details, "install", "")
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", r.line, err)
		}
		if planned.add(s.Package) {
			steps = append(steps, s)
		}
	}
	return steps, nil
}

func (r requirement) resolve(cached map[string]provider.Package, installed map[string]provider.Entry, planned *packageSelection) (step, error) {
	s := step{Line: r.line, Action: "skip"}
	if len(r.names) == 0 {
		return s, errors.New("no local manager for this requirement. Run automa doctor")
	}
	var candidates []provider.Package
	var blocked []error
	if planned == nil {
		planned = newSelection(installed)
	}
	for _, name := range r.names {
		p, ok := cached[name]
		if e, present := installed[name]; present {
			if !ok {
				p = provider.Package{Source: e.Source, ID: e.ID}
			}
			s.details = details{Package: p, Available: true, Installed: e.Version}
			return s, nil
		}
		if !ok {
			continue
		}
		if planned.seen[name] {
			s.Package = p
			return s, nil
		}
		if p.Source == "scoop" {
			if other := planned.scoop[scoopApp(p.ID)]; other != "" && !strings.EqualFold(other, p.ID) {
				blocked = append(blocked, fmt.Errorf("scoop:%s conflicts with scoop:%s", p.ID, other))
				continue
			}
		}
		if err := checkInstall(p); err != nil {
			blocked = append(blocked, err)
			continue
		}
		if _, err := provider.Plan("install", p.Source, p.ID); err != nil {
			blocked = append(blocked, err)
			continue
		}
		candidates = append(candidates, p)
	}
	if len(candidates) == 0 {
		if len(blocked) > 0 {
			return s, errors.Join(blocked...)
		}
		return s, fmt.Errorf("no local candidate for %s. Run automa sync", strings.Join(r.names, " | "))
	}
	s.alternatives = candidates
	if !r.ordered && len(candidates) > 1 {
		_, err := selectPackage(candidates)
		return s, err
	}
	s.Action = "install"
	s.details = details{Package: candidates[0], Available: true}
	return s, nil
}

func profile(ctx context.Context, db *catalog.Catalog, path string, execute, asJSON, yes bool) error {
	reqs, err := loadProfile(path)
	if err != nil {
		return err
	}
	steps, err := planProfile(ctx, db, reqs)
	if err != nil {
		return err
	}
	if asJSON {
		return output(steps)
	}
	pending := 0
	for _, s := range steps {
		if s.Action == "skip" {
			fmt.Printf("Skip     %s (%s installed)\n", key(s.Package), s.Installed)
		} else {
			fmt.Printf("Install  %s    %s\n", key(s.Package), commandLine(s.Command))
			pending++
		}
	}
	if !execute || pending == 0 {
		return nil
	}
	if !yes {
		if err := confirm("Install the missing packages?", interactive()); err != nil {
			return err
		}
	}
	for _, s := range steps {
		if s.Action == "skip" {
			continue
		}
		if err := s.install(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "Stopped at line %d (%s). Earlier changes remain in place.\n", s.Line, key(s.Package))
			return err
		}
	}
	return nil
}

func (s step) install(ctx context.Context) error {
	// An earlier command may have pulled in a later requirement as a dependency.
	for _, p := range s.alternatives {
		check, cancel := context.WithTimeout(ctx, 30*time.Second)
		version, err := provider.Installed(check, p.Source, p.ID)
		cancel()
		if err != nil {
			return err
		}
		if version != "" {
			fmt.Printf("Skip     %s (%s installed)\n", key(p), version)
			return nil
		}
	}
	return apply(ctx, "install", s.details)
}
