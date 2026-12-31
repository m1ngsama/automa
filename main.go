package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/m1ngsama/automa/internal/catalog"
	"github.com/m1ngsama/automa/internal/project"
	"github.com/m1ngsama/automa/internal/provider"
	"github.com/m1ngsama/automa/internal/source"
)

//go:embed VERSION
var version string

const usage = `automa  ·  Search software and run local Compose projects

  automa                             Open the fzf menu
  automa doctor                      Show platform, managers and cached sources
  automa self-update [--check]       Check for a release or upgrade a curl installation
  automa sync [source ...]           Refresh catalogs for detected or named managers
  automa available                   List all local installation candidates
  automa installed [source ...]      List installed packages and versions
  automa updates [source ...]        Show upgrades reported by local managers
  automa export [--portable] [--pick] [source ...]
                                     Write a package list, optionally using fzf
  automa search <text>               Search package names and descriptions offline
  automa info <package>              Inspect metadata and local installation
  automa plan [action] <package>     Preview the native command (default install)
  automa diff [--missing] <path>     Compare a list or print missing package IDs
  automa plan --file <path>          Preview missing packages in a portable list
  automa apply <path>                Install missing packages from that list
  automa install <package>           Install through a local manager
  automa update <package>            Upgrade one installed package
  automa remove <package>            Uninstall one package

  automa catalog [query]             Find service templates or print one by name
  automa init <service> [project]    Create a local Compose project without starting it
  automa list                        List local Compose projects
  automa services [text]             Search active Compose services and images
  automa check                       Validate all local projects
  automa deploy <project>            Validate and start a project with up --wait
  automa status <project>            Show project containers
  automa <project> <args...>         Pass arguments directly to docker compose
  automa compose <project> <args...> Use this form for reserved project names

Use source:id for an exact native package, e.g. brew:ripgrep or winget:Mozilla.Firefox.
Sources: brew, cask, winget, scoop, apt, dnf, pacman, flatpak.
Use --json before doctor, available, installed, updates, export, search, info, diff, plan, catalog, list or services.
Prefix install, update, remove, apply or self-update with --yes to skip automa's confirmation.
Use --version to print the version.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	interrupted := ctx.Err() != nil
	stop()
	if err == nil {
		return
	}
	if interrupted || errors.Is(err, context.Canceled) {
		os.Exit(130)
	}
	if err == errDifferences {
		os.Exit(2)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		os.Exit(exit.ExitCode())
	}
	fmt.Fprintln(os.Stderr, "automa:", err)
	os.Exit(1)
}

func projectsRoot() (string, error) {
	if root := os.Getenv("AUTOMA_ROOT"); root != "" {
		return filepath.Abs(root)
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(executable), nil
}

func cachePath() (string, error) {
	if dir := os.Getenv("AUTOMA_CACHE_DIR"); dir != "" {
		return filepath.Abs(filepath.Join(dir, "catalog.db"))
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "automa", "catalog.db"), nil
}

func output(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }

func run(ctx context.Context, args []string) (err error) {
	asJSON, yes := false, false
	if len(args) > 0 && (args[0] == "--json" || args[0] == "--yes") {
		asJSON, yes = args[0] == "--json", args[0] == "--yes"
		args = args[1:]
	}
	if len(args) == 0 {
		if asJSON || yes {
			return errors.New("specify a command after the flag")
		}
		if !interactive() {
			fmt.Println(usage)
			return nil
		}
		return menu(ctx)
	}
	cmd, rest := args[0], args[1:]
	if asJSON && !slices.Contains([]string{"doctor", "available", "installed", "updates", "export", "search", "info", "diff", "plan", "catalog", "list", "services"}, cmd) {
		return fmt.Errorf("--json is not supported for %q", cmd)
	}
	if yes && !slices.Contains([]string{"install", "remove", "update", "apply", "self-update"}, cmd) {
		return fmt.Errorf("--yes is not supported for %q", cmd)
	}
	switch cmd {
	case "-v", "--version":
		fmt.Println("automa v" + strings.TrimSpace(version))
		return nil
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "catalog", "init":
		return blueprintCommand(ctx, args, asJSON)
	case "self-update":
		return selfUpdate(ctx, rest, yes)
	case "export":
		return exportProfile(ctx, rest, asJSON)
	case "installed", "updates":
		return showInventory(ctx, rest, cmd == "updates", asJSON)
	case "diff", "apply", "sync", "doctor", "available", "search", "info", "plan", "install", "remove", "update":
		path, e := cachePath()
		if e != nil {
			return e
		}
		db, e := catalog.Open(path)
		if e != nil {
			return e
		}
		defer func() {
			if e := db.Close(); e != nil {
				err = errors.Join(err, e)
			}
		}()
		if cmd == "apply" || (cmd == "plan" && len(rest) > 0 && rest[0] == "--file") {
			if cmd == "plan" {
				rest = rest[1:]
			}
			if len(rest) != 1 {
				return errors.New("usage: automa plan --file <path> or automa apply <path>")
			}
			return profile(ctx, db, rest[0], cmd == "apply", asJSON, yes)
		}
		switch cmd {
		case "diff":
			return diffProfile(ctx, db, rest, asJSON)
		case "sync":
			return syncCatalogs(ctx, db, rest)
		case "available":
			if len(rest) != 0 {
				return errors.New("usage: automa available")
			}
			ids, err := db.Candidates(ctx, provider.Available())
			if err != nil {
				return err
			}
			if asJSON {
				return output(ids)
			}
			if len(ids) == 0 {
				fmt.Fprintln(os.Stderr, "No local candidates. Run automa doctor and automa sync.")
				return nil
			}
			_, err = fmt.Fprintln(os.Stdout, strings.Join(ids, "\n"))
			return err
		case "doctor":
			if len(rest) > 0 {
				return errors.New("usage: automa doctor")
			}
			return doctor(ctx, db, path, asJSON)
		default:
			return packages(ctx, db, cmd, rest, asJSON, yes)
		}
	}
	root, err := projectsRoot()
	if err != nil {
		return err
	}
	switch cmd {
	case "list":
		if len(rest) != 0 {
			return errors.New("usage: automa list")
		}
		names, err := project.List(root)
		if err != nil {
			return err
		}
		if asJSON {
			return output(append([]string{}, names...))
		}
		for _, name := range names {
			fmt.Println(name)
		}
		return nil
	case "services":
		services, err := project.Services(ctx, root, strings.Join(rest, " "))
		if err != nil {
			return err
		}
		if asJSON {
			return output(services)
		}
		for _, service := range services {
			fmt.Println(serviceLabel(service))
		}
		return nil
	case "check":
		if len(rest) != 0 {
			return errors.New("usage: automa check")
		}
		return project.Check(ctx, root, os.Stdout, os.Stderr)
	case "deploy", "status":
		if len(rest) != 1 {
			return fmt.Errorf("usage: automa %s <project>", cmd)
		}
		args = []string{rest[0], "ps"}
		if cmd == "deploy" {
			if err := project.CheckOne(ctx, root, rest[0], os.Stderr); err != nil {
				return err
			}
			args = []string{rest[0], "up", "--wait"}
		}
	case "compose":
		args = rest
	}
	if len(args) < 2 {
		return fmt.Errorf("expected a command or project and Compose arguments. Run automa --help")
	}
	return project.Run(ctx, root, args[0], args[1:], os.Stdin, os.Stdout, os.Stderr)
}

func syncCatalogs(ctx context.Context, db *catalog.Catalog, sources []string) error {
	local := provider.Available()
	if len(sources) == 0 {
		sources = local
	}
	if len(sources) == 0 {
		return errors.New("no supported package manager detected. Specify brew, cask or winget to browse a public catalog")
	}
	var problems []error
	for i, src := range sources {
		if slices.Contains(sources[:i], src) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Syncing", src)
		var changes int64
		var err error
		switch src {
		case "brew", "cask", "winget":
			changes, err = db.Refresh(ctx, src, source.Fetch)
		case "apt", "pacman", "dnf", "flatpak", "scoop":
			if !slices.Contains(local, src) {
				err = fmt.Errorf("no local %s index available", src)
			} else {
				changes, err = db.Sync(ctx, src, func(ctx context.Context, emit func(provider.Package) error) error {
					return provider.Local(ctx, src, emit)
				})
			}
		default:
			err = fmt.Errorf("unknown source %q", src)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", src, err))
			continue
		}
		fmt.Printf("%s  %d changes\n", src, changes)
	}
	return errors.Join(problems...)
}

func doctor(ctx context.Context, db *catalog.Catalog, path string, asJSON bool) error {
	snaps, err := db.Snapshots(ctx)
	if err != nil {
		return err
	}
	managers := append([]string{}, provider.Available()...)
	tools := map[string]bool{}
	for _, tool := range []string{"docker", "fzf"} {
		_, err := exec.LookPath(tool)
		tools[tool] = err == nil
	}
	osName := runtime.GOOS
	if runtime.GOOS == "linux" {
		body, err := os.ReadFile("/etc/os-release")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for line := range strings.SplitSeq(string(body), "\n") {
			if label, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				osName = strings.Trim(label, "\"'")
			}
		}
	}
	if asJSON {
		return output(map[string]any{"os": runtime.GOOS, "system": osName, "arch": runtime.GOARCH, "managers": managers, "tools": tools, "catalog": path, "snapshots": snaps})
	}
	fmt.Printf("%s/%s\nPackage sources  %s\nDocker CLI       %t\nfzf              %t\nCatalog          %s\n", osName, runtime.GOARCH, strings.Join(managers, ", "), tools["docker"], tools["fzf"], path)
	if len(snaps) == 0 {
		fmt.Println("No cached packages. Run automa sync.")
	}
	for _, s := range snaps {
		fmt.Printf("%-9s %7d packages    %s\n", s.Source, s.Count, s.Synced)
	}
	return nil
}
