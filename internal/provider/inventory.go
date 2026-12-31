package provider

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type Entry struct {
	Source  string `json:"source"`
	ID      string `json:"id"`
	Version string `json:"installed_version"`
	Latest  string `json:"available_version,omitempty"`
}

func inventoryOutput(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ANALYTICS=1")
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		diag := strings.TrimSpace(string(exit.Stderr))
		if diag == "" {
			diag = strings.TrimSpace(string(out))
		}
		err = fmt.Errorf("%s failed (%w): %s", args[0], err, diag)
	}
	return string(out), err
}

// Inventory asks one local manager about installed packages or available
// upgrades. An error invalidates the entire result for that source.
func Inventory(ctx context.Context, source string, updates bool) ([]Entry, error) {
	var entries []Entry
	var err error
	switch source {
	case "scoop":
		entries, err = scoopInventory(ctx, updates, "")
	case "brew", "cask", "winget":
		entries, err = publicInventory(ctx, source, updates)
	default:
		entries, err = linuxInventory(ctx, source, updates)
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if strings.ContainsAny(entry.ID+entry.Version+entry.Latest, "\x00\r\n\t\x1b") {
			return nil, fmt.Errorf("invalid control character in %s inventory", source)
		}
	}
	return entries, nil
}
