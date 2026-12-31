package provider

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func linuxInventory(ctx context.Context, source string, updates bool) ([]Entry, error) {
	switch source {
	case "apt":
		args := []string{"dpkg-query", "--show", "--showformat=${Package} ${Architecture} ${db:Status-Status} ${Version}\\n"}
		if updates {
			args = []string{"apt", "list", "-qq", "--upgradable", "-o", "APT::Cmd::use-format=true",
				"-o", "APT::Cmd::format=${Package} ${Architecture} ${installed:Version} ${Version}"}
		}
		out, err := inventoryOutput(ctx, args...)
		if err != nil {
			return nil, err
		}
		return aptEntries(out, updates)
	case "pacman":
		flag := "-Q"
		if updates {
			flag = "-Qu"
		}
		out, err := inventoryOutput(ctx, "pacman", flag, "--color", "never")
		if err != nil {
			// Pacman exits with 1 and no diagnostics when a query has no matches.
			var exit *exec.ExitError
			if out == "" && errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
				return nil, nil
			}
			return nil, err
		}
		return pacmanEntries(out, updates)
	case "dnf", "flatpak":
		return joinedInventory(source, updates, func(args ...string) (string, error) {
			return inventoryOutput(ctx, args...)
		})
	default:
		return nil, fmt.Errorf("unknown Linux package source %q", source)
	}
}

func aptEntries(out string, updates bool) ([]Entry, error) {
	var entries []Entry
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if !updates && len(f) >= 3 && f[2] != "installed" {
			continue
		}
		if len(f) != 4 {
			return nil, fmt.Errorf("unexpected APT inventory row %q", line)
		}
		if !nativeDebian(f[1]) {
			continue
		}
		e := Entry{Source: "apt", ID: f[0], Version: f[3]}
		if updates {
			e.Version, e.Latest = f[2], f[3]
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func pacmanEntries(out string, updates bool) ([]Entry, error) {
	var entries []Entry
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if updates && len(f) == 5 && f[4] == "[ignored]" {
			continue
		}
		if (updates && (len(f) != 4 || f[2] != "->")) || (!updates && len(f) != 2) {
			return nil, fmt.Errorf("unexpected pacman inventory row %q", line)
		}
		e := Entry{Source: "pacman", ID: f[0], Version: f[1]}
		if updates {
			e.Latest = f[3]
		}
		entries = append(entries, e)
	}
	return entries, nil
}

type packageArch struct {
	id, arch string
}

func joinedInventory(source string, updates bool, query func(...string) (string, error)) ([]Entry, error) {
	var installed, available []string
	if source == "dnf" {
		const format = "%{name}\t%{arch}\t%{evr}\n"
		installed = []string{"rpm", "-qa", "--queryformat", format}
		if updates {
			// Let DNF choose the newest installed version of packages such as kernels.
			args := []string{"dnf", "--cacheonly", "--quiet", "repoquery", "--latest-limit=1", "--queryformat", format}
			installed = append(args, "--installed")
			available = append(args, "--upgrades")
		}
	} else {
		installed = []string{"flatpak", "list", "--system", "--app", "--columns=application,branch,origin,version,active,arch"}
		available = []string{"flatpak", "remote-ls", "--cached", "--updates", "--system", "--app",
			"--columns=application,branch,origin,version,commit,arch", "flathub"}
	}
	out, err := query(installed...)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	current := make(map[packageArch]string)
	err = visitVersions(source, out, func(pkg packageArch, version string) {
		if updates {
			current[pkg] = version
		} else {
			entries = append(entries, Entry{Source: source, ID: pkg.id, Version: version})
		}
	})
	if err != nil {
		return nil, err
	}
	if !updates || len(current) == 0 {
		return entries, nil
	}
	out, err = query(available...)
	if err != nil {
		return nil, err
	}
	err = visitVersions(source, out, func(pkg packageArch, latest string) {
		if version, ok := current[pkg]; ok {
			entries = append(entries, Entry{Source: source, ID: pkg.id, Version: version, Latest: latest})
			delete(current, pkg)
		}
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func visitVersions(source, out string, emit func(packageArch, string)) error {
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if source == "dnf" {
			if len(f) != 3 || f[0] == "" || f[1] == "" || f[2] == "" {
				return fmt.Errorf("unexpected RPM inventory row %q", line)
			}
			emit(packageArch{f[0], f[1]}, strings.TrimPrefix(f[2], "0:"))
			continue
		}
		if len(f) != 6 || f[0] == "" || f[5] == "" || (f[3] == "" && f[4] == "") {
			return fmt.Errorf("unexpected Flatpak inventory row %q", line)
		}
		if f[1] != "stable" || f[2] != "flathub" {
			continue
		}
		version := f[3]
		if version == "" {
			version = f[4]
		}
		emit(packageArch{f[0], f[5]}, version)
	}
	return nil
}
