package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/provider"
)

func key(p provider.Package) string { return p.Source + ":" + p.ID }

func splitTarget(text string) (string, string) {
	if src, id, ok := strings.Cut(text, ":"); ok && src != "" {
		return src, id
	}
	return "", text
}

var aliases = func() map[string][]string {
	names := map[string][]string{
		"firefox": {"apt:firefox-esr"},
		"ripgrep": {"winget:BurntSushi.ripgrep.GNU"},
	}
	for name, group := range portable {
		for _, target := range group {
			if _, id := splitTarget(target); !strings.EqualFold(id, name) {
				names[name] = append(names[name], target)
			}
		}
	}
	return names
}()

func lookup(ctx context.Context, db *catalog.Catalog, target string) ([]provider.Package, error) {
	src, id := splitTarget(target)
	other := aliases[strings.ToLower(id)]
	if src != "" || len(other) == 0 {
		return db.Exact(ctx, src, id)
	}
	ids := []string{id}
	wanted := make(map[string]bool, len(other))
	for _, name := range other {
		_, native := splitTarget(name)
		ids = append(ids, native)
		wanted[strings.ToLower(name)] = true
	}
	rows, err := db.Named(ctx, ids)
	if err != nil {
		return nil, err
	}
	matches := make([]provider.Package, 0, len(rows))
	for _, p := range rows {
		if strings.EqualFold(p.ID, id) {
			matches = append(matches, p)
		}
	}
	for _, p := range rows {
		if wanted[strings.ToLower(key(p))] {
			matches = append(matches, p)
		}
	}
	return matches, nil
}

var errAmbiguous = errors.New("choose a specific package")

func selectPackage(matches []provider.Package) (provider.Package, error) {
	switch len(matches) {
	case 0:
		return provider.Package{}, errors.New("no exact package in the cache. Run automa sync or search by name")
	case 1:
		return matches[0], nil
	}
	var ids []string
	for _, p := range matches {
		ids = append(ids, key(p))
	}
	return provider.Package{}, fmt.Errorf("%w: %s", errAmbiguous, strings.Join(ids, ", "))
}

func search(ctx context.Context, db *catalog.Catalog, text string, asJSON bool) error {
	src, q := splitTarget(text)
	hits, err := db.Search(ctx, src, q, 30)
	if err != nil {
		return err
	}
	if src == "" && len(aliases[strings.ToLower(q)]) > 0 {
		exact, err := lookup(ctx, db, q)
		if err != nil {
			return err
		}
		hits = append(exact, slices.DeleteFunc(hits, func(p provider.Package) bool { return slices.Contains(exact, p) })...)
		hits = hits[:min(30, len(hits))]
	}
	available := provider.Available()
	if asJSON {
		results := make([]details, len(hits))
		for i, p := range hits {
			results[i] = details{Package: p, Available: slices.Contains(available, p.Source)}
		}
		return output(results)
	}
	if len(hits) == 0 {
		fmt.Println("No matches in the local cache. Run automa sync to refresh it.")
	}
	for _, p := range hits {
		label := ""
		if p.Disabled {
			label = " [disabled]"
		} else if p.Blocked != "" {
			label = " [" + p.Blocked + "]"
		} else if !slices.Contains(available, p.Source) {
			label = " [catalog only]"
		}
		fmt.Printf("%-32s %-15s %s%s\n", key(p), p.Version, p.Description, label)
	}
	return nil
}

type details struct {
	provider.Package
	Available bool     `json:"manager_available"`
	Installed string   `json:"installed_version,omitempty"`
	Command   []string `json:"command,omitempty"`
}

func prepare(ctx context.Context, action string, p provider.Package, available []string) (details, error) {
	d := details{Package: p, Available: slices.Contains(available, p.Source)}
	if !d.Available {
		if action == "info" {
			return d, nil
		}
		return d, fmt.Errorf("%s is catalog-only on this machine", key(p))
	}
	if action != "info" && action != "remove" {
		if err := checkInstall(p); err != nil {
			return d, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	installed, err := provider.Installed(ctx, p.Source, p.ID)
	if err != nil {
		return d, err
	}
	return withVersion(d, action, installed)
}

func checkInstall(p provider.Package) error {
	if p.Blocked != "" {
		return fmt.Errorf("%s: %s", key(p), p.Blocked)
	}
	if p.Disabled {
		return fmt.Errorf("%s is disabled by its source", key(p))
	}
	return nil
}

func withVersion(d details, action, installed string) (details, error) {
	p := d.Package
	d.Installed = installed
	if action == "info" {
		return d, nil
	}
	if installed == "" && (action == "update" || action == "remove") {
		return d, fmt.Errorf("%s is not installed", key(p))
	}
	if p.Source == "pacman" && action == "install" && installed != "" {
		return d, fmt.Errorf("%s is already installed. Use a full system upgrade to update Arch packages", key(p))
	}
	var err error
	d.Command, err = provider.Plan(action, p.Source, p.ID)
	if err != nil {
		return d, err
	}
	if (p.Source == "apt" || p.Source == "pacman" || p.Source == "dnf") && os.Geteuid() != 0 {
		for _, tool := range []string{"sudo", "doas"} {
			if _, e := exec.LookPath(tool); e == nil {
				d.Command = append([]string{tool, "--"}, d.Command...)
				return d, nil
			}
		}
		return d, fmt.Errorf("%s needs administrator privileges and neither sudo nor doas is available", p.Source)
	}
	return d, nil
}

func (d details) show() {
	fmt.Printf("%s  %s\n", key(d.Package), d.Version)
	if d.Description != "" {
		fmt.Println(d.Description)
	}
	if d.Homepage != "" {
		fmt.Println(d.Homepage)
	}
	if d.License != "" {
		fmt.Println("License   ", d.License)
	}
	if d.Blocked != "" {
		fmt.Println(d.Blocked)
	}
	if d.Disabled {
		fmt.Println("Disabled by source")
	}
	switch {
	case !d.Available:
		fmt.Println("Catalog only. No local manager.")
	case d.Installed == "":
		fmt.Println("Not installed")
	default:
		fmt.Println("Installed ", d.Installed)
	}
	if d.Command != nil {
		fmt.Println("Command   ", commandLine(d.Command))
	}
}

func commandLine(cmd []string) string {
	args := slices.Clone(cmd)
	for i, arg := range args {
		if strings.ContainsAny(arg, "&!") {
			args[i] = fmt.Sprintf("%q", arg)
		}
	}
	return strings.Join(args, " ")
}

func packages(ctx context.Context, db *catalog.Catalog, cmd string, args []string, asJSON, yes bool) error {
	if cmd == "search" && len(args) > 0 {
		return search(ctx, db, strings.TrimSpace(strings.Join(args, " ")), asJSON)
	}
	action := cmd
	if cmd == "plan" {
		action = "install"
		if len(args) == 2 {
			action, args = args[0], args[1:]
		}
		if action != "install" && action != "update" && action != "remove" {
			return errors.New("plan supports install, update and remove")
		}
	}
	if len(args) != 1 || args[0] == "" {
		return fmt.Errorf("usage: automa %s <name>", cmd)
	}
	matches, err := lookup(ctx, db, args[0])
	if err != nil {
		return err
	}
	available := provider.Available()
	if len(matches) > 1 && action != "info" {
		local := slices.DeleteFunc(matches, func(p provider.Package) bool {
			return !slices.Contains(available, p.Source) || (action != "remove" && checkInstall(p) != nil)
		})
		if len(local) == 0 {
			return errors.New("none of the matching packages are available locally. Specify a source and ID for details")
		}
		matches = local
	}
	p, err := selectPackage(matches)
	if err != nil {
		return err
	}
	d, err := prepare(ctx, action, p, available)
	if err != nil {
		return err
	}
	if asJSON {
		return output(d)
	}
	d.show()
	if cmd == "info" || cmd == "plan" {
		return nil
	}
	if !yes {
		if err := confirm("Run this command?", interactive()); err != nil {
			return err
		}
	}
	return apply(ctx, action, d)
}

func confirm(prompt string, tty bool) error {
	if !tty {
		return errors.New("confirmation requires a terminal. Review automa plan and use --yes to proceed")
	}
	fmt.Fprint(os.Stderr, prompt, " [y/N] ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	default:
		return errors.New("cancelled")
	}
}

func apply(ctx context.Context, action string, d details) error {
	cmd := exec.CommandContext(ctx, d.Command[0], d.Command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	now, err := provider.Installed(ctx, d.Source, d.ID)
	if err != nil {
		return fmt.Errorf("could not verify %s: %w", key(d.Package), err)
	}
	if action == "remove" {
		if now != "" {
			return fmt.Errorf("%s is still installed at %s", key(d.Package), now)
		}
		fmt.Println("Removed", key(d.Package))
		return nil
	}
	if now == "" {
		return fmt.Errorf("%s was not found after %s", key(d.Package), action)
	}
	fmt.Println("Installed", key(d.Package), now)
	return nil
}
