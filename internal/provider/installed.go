package provider

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Installed returns an empty version only when the package isn't installed.
func Installed(ctx context.Context, source, id string) (string, error) {
	if err := ValidateID(source, id); err != nil {
		return "", err
	}
	var args []string
	switch source {
	case "brew", "cask":
		args = []string{"brew", "list", brewFlag(source), "--versions"}
	case "apt":
		args = []string{"dpkg-query", "--show", "--showformat=${Package}:${Architecture} ${db:Status-Status} ${Version}\\n", "--", id}
	case "dnf":
		args = []string{"rpm", "-q", "--queryformat", "%{NAME} %{VERSION}-%{RELEASE}\\n", "--", id}
	case "pacman":
		args = []string{"pacman", "-Q"}
	case "flatpak":
		args = []string{"flatpak", "list", "--system", "--app", "--columns=application,branch,origin,version,active"}
	case "scoop":
		entries, err := scoopInventory(ctx, false, id)
		if err != nil || len(entries) == 0 {
			return "", err
		}
		return entries[0].Version, nil
	case "winget":
		args = []string{"winget", "list", "--id", id, "--exact", "--source", "winget", "--disable-interactivity"}
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return "", err
		}
		diagnostic := strings.TrimSpace(string(exit.Stderr))
		if source == "winget" && uint32(exit.ExitCode()) == 0x8A150014 {
			return "", nil
		}
		if exit.ExitCode() == 1 {
			if source == "apt" && diagnostic == "dpkg-query: no packages found matching "+id {
				return "", nil
			}
			if source == "dnf" && diagnostic == "" && strings.TrimSpace(string(out)) == "package "+id+" is not installed" {
				return "", nil
			}
		}
		if diagnostic == "" {
			diagnostic = strings.TrimSpace(string(out))
		}
		return "", fmt.Errorf("%s failed to query %q (%w): %s", args[0], id, err, diagnostic)
	}
	return installedVersion(source, id, string(out))
}

func installedVersion(source, id, output string) (string, error) {
	var matched string
	for line := range strings.SplitSeq(output, "\n") {
		if source == "flatpak" && line != "" {
			p, err := flatpakRow(line, id)
			if err != nil {
				return "", err
			}
			if p.ID != "" {
				if matched != "" {
					return "", fmt.Errorf("more than one stable installation of %q", id)
				}
				matched = p.Version
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if source == "winget" {
			// WinGet localizes column headings and may truncate the package ID.
			for i := len(fields) - 2; i >= 1; i-- {
				if fields[i] == id {
					return fields[i+1], nil
				}
			}
			continue
		}
		if source == "apt" {
			name, arch, qualified := strings.Cut(fields[0], ":")
			if qualified && !nativeDebian(arch) {
				continue
			}
			fields[0] = name
		}
		if fields[0] != id {
			continue
		}
		if source == "apt" {
			if len(fields) < 2 {
				return "", fmt.Errorf("missing dpkg status for %q", id)
			}
			switch fields[1] {
			case "installed":
				fields = fields[1:]
			case "config-files", "not-installed":
				continue
			default:
				return "", fmt.Errorf("dpkg reports %q is %s", id, fields[1])
			}
		}
		if len(fields) < 2 {
			return "", fmt.Errorf("%s reported no version for %q", source, id)
		}
		return strings.Join(fields[1:], " "), nil
	}
	if source == "winget" || source == "dnf" {
		return "", fmt.Errorf("could not read %s version for %q", source, id)
	}
	return matched, nil
}
