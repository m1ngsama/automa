package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/m1ngsama/automa/internal/provider"
)

func exportProfile(ctx context.Context, args []string, asJSON bool) error {
	var expand, selectItems bool
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "--portable":
			expand = true
		case "--pick":
			selectItems = true
		default:
			return errors.New("usage: automa export [--portable] [--pick] [source ...]")
		}
		args = args[1:]
	}
	if selectItems && !terminal(os.Stdin) {
		return errors.New("export --pick requires a terminal on standard input")
	}
	keys, err := querySources(ctx, args, func(ctx context.Context, src string) ([]string, error) {
		ids, err := provider.Explicit(ctx, src)
		if err != nil {
			return nil, err
		}
		if src == "cask" && len(ids) > 0 {
			ids, err = provider.CaskNames(ctx, ids)
			if err != nil {
				return nil, err
			}
		}
		for i, id := range ids {
			ids[i] = src + ":" + id
		}
		return ids, nil
	})
	if err != nil {
		return err
	}
	lines, warnings := exportLines(keys, expand)
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, "Skipped", warning)
	}
	if len(lines) == 0 {
		return errors.New("no packages to export")
	}
	if selectItems {
		lines, err = pick(ctx, "Export", lines, true)
		if err != nil {
			return err
		}
	}
	return writeProfileLines(lines, asJSON)
}

func writeProfileLines(lines []string, asJSON bool) error {
	text := strings.Join(lines, "\n")
	if len(lines) > 0 {
		text += "\n"
		if _, err := readProfile(strings.NewReader(text)); err != nil {
			return fmt.Errorf("cannot export package list: %w", err)
		}
	}
	if asJSON {
		return output(lines)
	}
	_, err := fmt.Fprint(os.Stdout, text)
	return err
}

func exportLines(keys []string, expand bool) ([]string, []error) {
	groups := map[string][]string{}
	if expand {
		for _, group := range portable {
			for _, name := range group {
				groups[strings.ToLower(name)] = group
			}
		}
	}
	var lines []string
	var warnings []error
	seen := make(map[string]bool, len(keys))
	slices.Sort(keys)
	for _, name := range keys {
		src, id := splitTarget(name)
		if _, err := provider.Plan("install", src, id); err != nil {
			warnings = append(warnings, err)
			continue
		}
		k := strings.ToLower(name)
		if seen[k] {
			continue
		}
		seen[k] = true
		line := name
		for _, alt := range groups[k] {
			if !strings.EqualFold(alt, name) {
				line += " | " + alt
				seen[strings.ToLower(alt)] = true
			}
		}
		lines = append(lines, line)
	}
	return lines, warnings
}
