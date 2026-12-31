package provider

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"unicode"
)

// Explicit returns sorted, unique IDs marked as manually installed.
// For casks, Flatpak apps, Scoop and WinGet, it returns all IDs in the installed inventory.
func Explicit(ctx context.Context, source string) ([]string, error) {
	var args []string
	switch source {
	case "brew":
		args = []string{"brew", "list", "--formula", "--installed-on-request", "--full-name"}
	case "apt":
		args = []string{"apt-mark", "showmanual"}
	case "dnf":
		args = []string{"dnf", "--cacheonly", "--quiet", "repoquery", "--userinstalled", "--queryformat", "%{name}\n"}
	case "pacman":
		args = []string{"pacman", "-Qqe", "--color", "never"}
	case "cask", "flatpak", "winget", "scoop":
		entries, err := Inventory(ctx, source, false)
		if err != nil {
			return nil, err
		}
		ids := make([]string, len(entries))
		for i, entry := range entries {
			ids[i] = entry.ID
		}
		return explicitIDs(source, ids)
	default:
		return nil, fmt.Errorf("unknown package source %q", source)
	}
	out, err := inventoryOutput(ctx, args...)
	if err != nil {
		var exit *exec.ExitError
		if source == "pacman" && out == "" && errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
			return nil, nil
		}
		return nil, err
	}
	return explicitIDs(source, strings.Split(out, "\n"))
}

func explicitIDs(source string, rows []string) ([]string, error) {
	ids := rows[:0]
	for _, id := range rows {
		if id == "" {
			continue
		}
		if strings.ContainsAny(id, "|#") || strings.ContainsFunc(id, unicode.IsSpace) || strings.ContainsFunc(id, unicode.IsControl) {
			return nil, fmt.Errorf("unexpected %s package ID %q", source, id)
		}
		if source == "apt" {
			name, arch, qualified := strings.Cut(id, ":")
			if qualified {
				if name == "" || arch == "" || strings.Contains(arch, ":") {
					return nil, fmt.Errorf("invalid APT package qualifier in %q", id)
				}
				if !nativeDebian(arch) {
					continue
				}
				id = name
			}
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// CaskNames checks the installed tokens against their tap-qualified names.
// Homebrew omits tap names from its versioned inventory.
func CaskNames(ctx context.Context, tokens []string) ([]string, error) {
	out, err := inventoryOutput(ctx, "brew", "list", "--cask", "--full-name", "-1")
	if err != nil {
		return nil, err
	}
	names, err := explicitIDs("cask", strings.Split(out, "\n"))
	if err != nil {
		return nil, err
	}
	full := make(map[string]string, len(names))
	for _, name := range names {
		token := name[strings.LastIndexByte(name, '/')+1:]
		if full[token] != "" {
			return nil, fmt.Errorf("multiple taps provide the installed cask %q", token)
		}
		full[token] = name
	}
	result := make([]string, len(tokens))
	for i, token := range tokens {
		if full[token] == "" {
			return nil, fmt.Errorf("could not verify the tap for cask %q", token)
		}
		result[i] = full[token]
	}
	return result, nil
}
