package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/m1ngsama/automa/internal/catalog"
)

var errDifferences = errors.New("package list differs")

type difference struct {
	Line        int      `json:"line"`
	Requirement string   `json:"requirement"`
	Status      string   `json:"status"`
	Package     string   `json:"package,omitempty"`
	Installed   string   `json:"installed_version,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	Candidates  []string `json:"candidates,omitempty"`
}

func diffProfile(ctx context.Context, db *catalog.Catalog, args []string, asJSON bool) error {
	missing := len(args) > 0 && args[0] == "--missing"
	if missing {
		args = args[1:]
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "--") {
		return errors.New("usage: automa diff [--missing] <path>")
	}
	reqs, err := loadProfile(args[0])
	if err != nil {
		return err
	}
	state, err := inspectProfile(ctx, db, reqs)
	if err != nil {
		return err
	}
	if missing {
		return state.writeMissing(reqs, asJSON)
	}
	rows := make([]difference, len(reqs))
	counts := make(map[string]int)
	current := newSelection(state.installed)
	for i, r := range state.local {
		d := difference{Line: r.line, Requirement: strings.Join(reqs[i].names, " | ")}
		s, err := r.resolve(state.cached, state.installed, current)
		switch {
		case errors.Is(err, errAmbiguous):
			d.Status, d.Reason = "ambiguous", err.Error()
			for _, p := range s.alternatives {
				d.Candidates = append(d.Candidates, key(p))
			}
		case err != nil:
			d.Status, d.Reason = "unavailable", err.Error()
		case s.Action == "install":
			d.Status, d.Package = "missing", key(s.Package)
		default:
			d.Status, d.Package, d.Installed = "installed", key(s.Package), s.Installed
		}
		rows[i] = d
		counts[d.Status]++
	}
	if asJSON {
		err = output(rows)
	} else {
		var b strings.Builder
		for _, d := range rows {
			value := d.Package
			if d.Reason != "" {
				value = d.Requirement + "  " + strings.ReplaceAll(d.Reason, "\n", ", ")
			} else if d.Installed != "" {
				value += "  " + d.Installed
			}
			fmt.Fprintf(&b, "%4d  %-11s  %s\n", d.Line, d.Status, value)
		}
		fmt.Fprintf(&b, "%d installed, %d missing, %d unavailable, %d ambiguous\n", counts["installed"], counts["missing"], counts["unavailable"], counts["ambiguous"])
		_, err = fmt.Fprint(os.Stdout, b.String())
	}
	if err != nil {
		return err
	}
	if counts["installed"] != len(reqs) {
		return errDifferences
	}
	return nil
}

func (state *profileState) writeMissing(reqs []requirement, asJSON bool) error {
	ids := []string{}
	planned := newSelection(state.installed)
	for i, r := range state.local {
		s, err := r.resolve(state.cached, state.installed, planned)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Skipped line %d (%s): %s\n", r.line, strings.Join(reqs[i].names, " | "), err)
			continue
		}
		if s.Action == "install" && planned.add(s.Package) {
			ids = append(ids, key(s.Package))
		}
	}
	return writeProfileLines(ids, asJSON)
}
