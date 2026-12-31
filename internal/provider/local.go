package provider

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

// Local streams the local package index. Discard emitted rows on error.
func Local(ctx context.Context, source string, emit func(Package) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var cmd *exec.Cmd
	switch source {
	case "scoop":
		return scoopCatalog(ctx, emit)
	case "apt":
		cmd = exec.CommandContext(ctx, "apt-cache", "dumpavail")
	case "dnf":
		cmd = exec.CommandContext(ctx, "dnf", "--cacheonly", "--quiet", "repoquery", "--available", "--latest-limit=1", "--queryformat", "%{name}\t%{version}-%{release}\t%{url}\t%{license}\t%{summary}\n")
	case "pacman":
		cmd = exec.CommandContext(ctx, "pacman", "-Si")
	case "flatpak":
		cmd = exec.CommandContext(ctx, "flatpak", "remote-ls", "--cached", "--system", "--app",
			"--columns=application,branch,origin,version,commit,description", "flathub")
	default:
		return fmt.Errorf("no local index for %q", source)
	}
	var stderr bytes.Buffer
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "COLUMNS=0")
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	parseErr := readIndex(source, pipe, emit)
	if parseErr != nil {
		cancel()
	}
	if err := cmd.Wait(); err != nil {
		return errors.Join(parseErr, fmt.Errorf("%s failed to read the local index (%w): %s", source, err, strings.TrimSpace(stderr.String())))
	}
	return parseErr
}

func nativeDebian(arch string) bool {
	return arch == "all" || arch == runtime.GOARCH
}

func readIndex(source string, r io.Reader, emit func(Package) error) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, 4<<20)
	pkg := Package{Source: source}
	foreign := false
	flush := func() error {
		if pkg == (Package{Source: source}) {
			return nil
		}
		if pkg.ID == "" || pkg.Version == "" {
			return fmt.Errorf("%s record lacks an ID or version (%q)", source, pkg.ID)
		}
		var err error
		if !foreign {
			err = emit(pkg)
		}
		foreign = false
		pkg = Package{Source: source}
		return err
	}
	for scan.Scan() {
		line := scan.Text()
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if source == "dnf" {
			f := strings.SplitN(line, "\t", 5)
			if len(f) != 5 || f[0] == "" || f[1] == "" {
				return fmt.Errorf("unexpected dnf repoquery row %q", line)
			}
			if err := emit(Package{Source: source, ID: f[0], Version: f[1], Homepage: f[2], License: f[3], Description: f[4]}); err != nil {
				return err
			}
			continue
		}
		if source == "flatpak" {
			row, err := flatpakRow(line, "")
			if err != nil {
				return err
			}
			if row.ID != "" {
				if err := emit(row); err != nil {
					return err
				}
			}
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return fmt.Errorf("unexpected %s metadata field %q", source, line)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "Architecture":
			foreign = source == "apt" && !nativeDebian(value)
		case "Name", "Package":
			pkg.ID = value
		case "Version":
			pkg.Version = value
		case "Description", "Description-en":
			pkg.Description = value
		case "Homepage", "URL":
			pkg.Homepage = value
		case "Licenses":
			pkg.License = value
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	return flush()
}

// Flatpak prints tab-separated fields without headings when stdout is a pipe.
func flatpakRow(line, target string) (Package, error) {
	f := strings.SplitN(line, "\t", 6)
	if len(f) < 5 || f[0] == "" || (f[3] == "" && f[4] == "") {
		return Package{}, fmt.Errorf("unexpected Flatpak row %q", line)
	}
	if f[1] != "stable" || (target != "" && f[0] != target) {
		return Package{}, nil
	}
	if f[2] != "flathub" {
		return Package{}, fmt.Errorf("Flatpak app %q belongs to remote %q, expected flathub", f[0], f[2])
	}
	p := Package{Source: "flatpak", ID: f[0], Version: f[3]}
	if p.Version == "" {
		p.Version = f[4]
	}
	if len(f) == 6 {
		p.Description = f[5]
	}
	return p, nil
}
