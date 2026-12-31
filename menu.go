package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/project"
	"github.com/m1ngsama/automa/internal/provider"
	"github.com/mattn/go-isatty"
)

func terminal(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

func interactive() bool {
	return terminal(os.Stdin) && terminal(os.Stdout)
}

func choose(ctx context.Context, title string, choices ...string) (string, error) {
	chosen, err := pick(ctx, title, choices, false)
	if err != nil {
		return "", err
	}
	return chosen[0], nil
}

func pick(ctx context.Context, title string, choices []string, multi bool) ([]string, error) {
	if len(choices) == 0 {
		return nil, errors.New("no packages yet. Run automa sync")
	}
	if _, err := exec.LookPath("fzf"); err != nil {
		return nil, errors.New("install fzf 0.74+ for the menu or use automa --help")
	}
	for _, s := range choices {
		if strings.ContainsAny(s, "\r\n") {
			return nil, fmt.Errorf("invalid menu item %q", s)
		}
	}
	args := []string{"--reverse", "--height=50%", "--bind=enter:wait+accept", "--prompt=" + title + " > "}
	if multi {
		args = append(args, "--multi", "--header=Tab to mark packages, Enter to export, Esc to cancel")
	} else {
		args = append(args, "--header=Type to filter, Enter to select, Esc to cancel")
	}
	cmd := exec.CommandContext(ctx, "fzf", args...)
	cmd.Stdin = strings.NewReader(strings.Join(choices, "\n") + "\n")
	cmd.Stderr = os.Stderr
	cmd.Env = append(cmd.Environ(), "FZF_DEFAULT_OPTS=", "FZF_DEFAULT_OPTS_FILE=")
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	selected := strings.TrimRight(string(data), "\r\n")
	if !multi {
		if !slices.Contains(choices, selected) {
			return nil, errors.New("selection is not in the menu")
		}
		return []string{selected}, nil
	}
	chosen := make(map[string]bool)
	for line := range strings.SplitSeq(selected, "\n") {
		chosen[strings.TrimSuffix(line, "\r")] = true
	}
	result := make([]string, 0, len(chosen))
	for _, item := range choices {
		if chosen[item] {
			result = append(result, item)
			delete(chosen, item)
		}
	}
	if len(chosen) != 0 {
		return nil, errors.New("selection is not in the menu")
	}
	return result, nil
}

func menu(ctx context.Context) error {
	category, err := choose(ctx, "automa", "Search packages", "Installed packages", "Available updates", "Export package list", "Compose projects", "Search services", "Sync catalogs", "System information")
	if err != nil {
		return err
	}
	switch category {
	case "Installed packages", "Available updates":
		return inventoryMenu(ctx, category == "Available updates")
	case "Export package list":
		return run(ctx, []string{"export", "--portable", "--pick"})
	case "Sync catalogs":
		return run(ctx, []string{"sync"})
	case "System information":
		return run(ctx, []string{"doctor"})
	case "Compose projects", "Search services":
		return projectMenu(ctx, category == "Search services")
	}
	path, err := cachePath()
	if err != nil {
		return err
	}
	db, err := catalog.Open(path)
	if err != nil {
		return err
	}
	choices, err := db.Choices(ctx)
	if err = errors.Join(err, db.Close()); err != nil {
		return err
	}
	choice, err := choose(ctx, "Package", choices...)
	if err != nil {
		return err
	}
	target, _, _ := strings.Cut(choice, "\t")
	src, _ := splitTarget(target)
	actions := []string{"info"}
	if slices.Contains(provider.Available(), src) {
		actions = append(actions, "plan", "install", "update", "remove")
	}
	action, err := choose(ctx, target, actions...)
	if err != nil {
		return err
	}
	return run(ctx, []string{action, target})
}

func serviceLabel(s project.Service) string {
	label := s.Project + "/" + s.Name
	if s.Image != "" {
		label += "\t" + s.Image
	}
	return label
}

func projectMenu(ctx context.Context, byService bool) error {
	root, err := projectsRoot()
	if err != nil {
		return err
	}
	var names []string
	title := "Project"
	if byService {
		title = "Service"
		services, err := project.Services(ctx, root, "")
		if err != nil {
			return err
		}
		for _, s := range services {
			names = append(names, serviceLabel(s))
		}
		if len(names) == 0 {
			return errors.New("no active services in local projects")
		}
	} else {
		names, err = project.List(root)
		if err != nil {
			return err
		}
		if len(names) == 0 {
			return project.ErrNoProjects
		}
	}
	name, err := choose(ctx, title, names...)
	if err != nil {
		return err
	}
	if byService {
		name, _, _ = strings.Cut(name, "/")
	}
	choice, err := choose(ctx, "Project "+name, "Status", "Services", "Logs", "Start", "Stop")
	if err != nil {
		return err
	}
	if choice == "Start" {
		return run(ctx, []string{"deploy", name})
	}
	args := map[string][]string{"Status": {"ps"}, "Services": {"config", "--services"}, "Logs": {"logs", "--tail", "50"}, "Stop": {"stop"}}
	return project.Run(ctx, root, name, args[choice], os.Stdin, os.Stdout, os.Stderr)
}

func inventoryMenu(ctx context.Context, updates bool) error {
	entries, err := inventory(ctx, nil, updates)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		if updates {
			fmt.Println("No updates reported by the selected managers.")
		} else {
			fmt.Println("No installed packages found.")
		}
		return nil
	}
	items := make([]string, len(entries))
	for i, entry := range entries {
		items[i] = inventoryLabel(entry)
	}
	choice, err := choose(ctx, "Package", items...)
	if err != nil {
		return err
	}
	id, _, _ := strings.Cut(choice, "\t")
	src, _ := splitTarget(id)
	actions := []string{"Show versions", "info"}
	if src != "pacman" {
		actions = append(actions, "plan update", "update")
	}
	if !updates {
		actions = append(actions, "plan remove", "remove")
	}
	action, err := choose(ctx, id, actions...)
	if err != nil {
		return err
	}
	if action == "Show versions" {
		fmt.Println(choice)
		return nil
	}
	return run(ctx, append(strings.Fields(action), id))
}
