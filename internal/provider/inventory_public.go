package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func powershell() string {
	if has("pwsh.exe") {
		return "pwsh.exe"
	}
	return "powershell.exe"
}

func publicInventory(ctx context.Context, source string, updates bool) ([]Entry, error) {
	switch source {
	case "brew", "cask":
		if updates {
			out, err := inventoryOutput(ctx, "brew", "outdated", "--json=v2", brewFlag(source))
			if err != nil {
				return nil, err
			}
			return brewOutdated(source, out)
		}
		out, err := inventoryOutput(ctx, "brew", "list", brewFlag(source), "--versions")
		if err != nil {
			return nil, err
		}
		return brewInstalled(source, out)
	case "winget":
		if !updates {
			return wingetInstalled(ctx)
		}
		out, err := inventoryOutput(ctx, powershell(), "-NoProfile", "-NonInteractive", "-Command", wingetQuery)
		if err != nil {
			return nil, fmt.Errorf("query WinGet updates with the Microsoft.WinGet.Client PowerShell module: %w", err)
		}
		return wingetUpdates(out)
	default:
		return nil, fmt.Errorf("unknown package source %q", source)
	}
}

func brewInstalled(source, out string) ([]Entry, error) {
	var entries []Entry
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 2 {
			return nil, fmt.Errorf("missing version in brew list row %q", line)
		}
		entries = append(entries, Entry{Source: source, ID: fields[0], Version: strings.Join(fields[1:], " ")})
	}
	return entries, nil
}

func brewOutdated(source, out string) ([]Entry, error) {
	type outdated struct {
		Name      string
		Installed []string `json:"installed_versions"`
		Current   string   `json:"current_version"`
		Pinned    bool
	}
	var result struct {
		Formulae, Casks []outdated
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		return nil, fmt.Errorf("read brew outdated output: %w", err)
	}
	rows := result.Formulae
	if source == "cask" {
		rows = result.Casks
	}
	if rows == nil {
		return nil, fmt.Errorf("brew outdated returned no array for %s", source)
	}
	var entries []Entry
	for _, p := range rows {
		if p.Pinned {
			continue
		}
		if p.Name == "" || len(p.Installed) == 0 || p.Installed[0] == "" || p.Current == "" {
			return nil, fmt.Errorf("incomplete brew outdated record for %q", p.Name)
		}
		entries = append(entries, Entry{Source: source, ID: p.Name, Version: strings.Join(p.Installed, " "), Latest: p.Current})
	}
	return entries, nil
}

// WinGet truncates IDs in tables. Its export command writes JSON only to a file.
func wingetInstalled(ctx context.Context) (entries []Entry, err error) {
	dir, err := os.MkdirTemp("", "automa-winget-*")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	path := filepath.Join(dir, "installed.json")
	if _, err := inventoryOutput(ctx, "winget", "export", "--source", "winget", "--include-versions", "--disable-interactivity", "--output", path); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && uint32(exit.ExitCode()) == 0x8A150014 {
			return nil, nil
		}
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return wingetExport(data)
}

func wingetExport(data []byte) ([]Entry, error) {
	var result struct {
		Sources []struct {
			SourceDetails struct{ Name string }
			Packages      []struct{ PackageIdentifier, Version string }
		}
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\ufeff")), &result); err != nil {
		return nil, fmt.Errorf("read WinGet export: %w", err)
	}
	if result.Sources == nil {
		return nil, errors.New("WinGet export has no sources array")
	}
	var entries []Entry
	for _, s := range result.Sources {
		if !strings.EqualFold(s.SourceDetails.Name, "winget") {
			continue
		}
		for _, p := range s.Packages {
			if p.PackageIdentifier == "" || p.Version == "" {
				return nil, fmt.Errorf("incomplete WinGet export record for %q", p.PackageIdentifier)
			}
			entries = append(entries, Entry{Source: "winget", ID: p.PackageIdentifier, Version: p.Version})
		}
	}
	return entries, nil
}

// Only the PowerShell client exposes update availability as structured data.
const wingetQuery = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
Import-Module Microsoft.WinGet.Client
$packages = @(Get-WinGetPackage -Source winget |
    Where-Object { $_.Source -eq 'winget' -and $_.IsUpdateAvailable } |
    Select-Object Id, InstalledVersion, IsUpdateAvailable, AvailableVersions)
ConvertTo-Json -InputObject $packages -Compress -Depth 3
`

func wingetUpdates(out string) ([]Entry, error) {
	var packages []struct {
		ID, InstalledVersion string
		IsUpdateAvailable    bool
		AvailableVersions    []string
	}
	if err := json.Unmarshal([]byte(out), &packages); err != nil {
		return nil, fmt.Errorf("read WinGet updates: %w", err)
	}
	if packages == nil {
		return nil, errors.New("expected a WinGet updates array")
	}
	var entries []Entry
	for _, p := range packages {
		if !p.IsUpdateAvailable {
			continue
		}
		if p.ID == "" || p.InstalledVersion == "" {
			return nil, fmt.Errorf("incomplete WinGet update record for %q", p.ID)
		}
		e := Entry{Source: "winget", ID: p.ID, Version: p.InstalledVersion}
		if len(p.AvailableVersions) > 0 {
			e.Latest = p.AvailableVersions[0]
		}
		entries = append(entries, e)
	}
	return entries, nil
}
