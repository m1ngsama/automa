package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode"
)

var scoopName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func validScoopID(id string) bool {
	bucket, name, _ := strings.Cut(id, "/")
	return scoopName.MatchString(bucket) && scoopName.MatchString(name) &&
		!strings.HasSuffix(bucket, ".") && !strings.HasSuffix(name, ".") &&
		!strings.HasSuffix(strings.ToLower(name), ".json") && !strings.EqualFold(name, "scoop") &&
		filepath.IsLocal(bucket) && filepath.IsLocal(name)
}

func scoopRead(ctx context.Context, script string) (string, error) {
	const preamble = `$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
`
	return inventoryOutput(ctx, powershell(), "-NoProfile", "-NonInteractive", "-Command", preamble+script)
}

func scoopCatalog(ctx context.Context, emit func(Package) error) error {
	out, err := scoopRead(ctx, "scoop.ps1 prefix scoop")
	if err != nil {
		return err
	}
	dir := strings.TrimSpace(out)
	root := filepath.Join(dir, "..", "..", "..")
	if !filepath.IsAbs(dir) || !strings.EqualFold(dir, filepath.Join(root, "apps", "scoop", "current")) {
		return fmt.Errorf("unexpected Scoop prefix %q", dir)
	}
	return scoopBuckets(ctx, filepath.Join(root, "buckets"), emit)
}

type scoopDownload struct{ URL any }

func (d scoopDownload) available() bool {
	switch url := d.URL.(type) {
	case string:
		return url != ""
	case []any:
		return len(url) != 0
	}
	return false
}

func scoopBuckets(ctx context.Context, dir string, emit func(Package) error) error {
	buckets, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	// Scoop recognizes Windows on Arm even when the calling process runs under x64 emulation.
	arch := os.Getenv("PROCESSOR_ARCHITECTURE")
	if arch == "" {
		arch = runtime.GOARCH
	}
	x64 := strings.EqualFold(arch, "amd64") && os.Getenv("ProgramFiles(Arm)") == ""
	for _, b := range buckets {
		if !b.IsDir() || strings.HasPrefix(b.Name(), ".") {
			continue
		}
		root := filepath.Join(dir, b.Name(), "bucket")
		if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
			root = filepath.Dir(root)
		} else if err != nil {
			return err
		}
		seen := map[string]bool{}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.IsDir() && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(d.Name()), ".json") {
				return nil
			}
			id := b.Name() + "/" + strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			if !validScoopID(id) {
				return nil
			}
			if seen[strings.ToLower(id)] {
				return fmt.Errorf("multiple Scoop manifests for %q", id)
			}
			seen[strings.ToLower(id)] = true
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var manifest struct {
				scoopDownload
				Architecture struct {
					Arm64 scoopDownload
					X64   scoopDownload `json:"64bit"`
					X86   scoopDownload `json:"32bit"`
				}
				Version, Description, Homepage string
				License                        any
			}
			if err := json.Unmarshal(data, &manifest); err != nil {
				return fmt.Errorf("read Scoop manifest %q: %w", id, err)
			}
			if manifest.Version == "" {
				return fmt.Errorf("missing version in Scoop manifest %q", id)
			}
			license, _ := manifest.License.(string)
			if obj, ok := manifest.License.(map[string]any); ok {
				license, _ = obj["identifier"].(string)
			}
			p := Package{Source: "scoop", ID: id, Version: manifest.Version, Description: manifest.Description, Homepage: manifest.Homepage, License: license}
			a := manifest.Architecture
			if x64 && !manifest.available() && a.Arm64.available() && !a.X64.available() && !a.X86.available() {
				p.Blocked = "requires ARM64"
			}
			return emit(p)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func scoopInventory(ctx context.Context, updates bool, target string) ([]Entry, error) {
	apps, err := scoopRead(ctx, "scoop.ps1 export")
	if err != nil {
		return nil, err
	}
	var status string
	if updates {
		status, err = scoopRead(ctx, `$rows = @(scoop.ps1 status --local 6>$null)
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
ConvertTo-Json -InputObject $rows -Compress`)
		if err != nil {
			return nil, err
		}
		if status == "" {
			return nil, errors.New("empty Scoop status output")
		}
	}
	return scoopEntries(apps, status, target)
}

func scoopEntries(export, status, target string) ([]Entry, error) {
	var result struct {
		Apps []struct{ Name, Source, Version, Info string }
	}
	if err := json.Unmarshal([]byte(export), &result); err != nil {
		return nil, fmt.Errorf("read Scoop export: %w", err)
	}
	if result.Apps == nil {
		return nil, errors.New("Scoop export has no apps array")
	}
	var rows []struct {
		Name    string
		Version string `json:"Installed Version"`
		Latest  string `json:"Latest Version"`
	}
	if status != "" {
		if err := json.Unmarshal([]byte(status), &rows); err != nil {
			return nil, fmt.Errorf("read Scoop status: %w", err)
		}
		if rows == nil {
			return nil, errors.New("expected a Scoop status array")
		}
	}
	type installed struct{ name, version string }
	latest := make(map[installed]string, len(rows))
	for _, row := range rows {
		if row.Name == "" || row.Version == "" || strings.ContainsFunc(row.Latest, unicode.IsControl) {
			return nil, fmt.Errorf("invalid Scoop status for %q", row.Name)
		}
		latest[installed{strings.ToLower(row.Name), row.Version}] = row.Latest
	}
	// Scoop status omits installation scope. Never attribute a global update to a local app.
	global := map[installed]bool{}
	for _, app := range result.Apps {
		if strings.Contains(app.Info, "Global install") {
			global[installed{strings.ToLower(app.Name), app.Version}] = true
		}
	}
	_, name, _ := strings.Cut(target, "/")
	entries := []Entry{}
	for _, app := range result.Apps {
		if strings.Contains(app.Info, "Global install") || target != "" && !strings.EqualFold(name, app.Name) {
			continue
		}
		if app.Name == "" || app.Version == "" || strings.Contains(app.Info, "Install failed") || strings.ContainsFunc(app.Version, unicode.IsControl) {
			return nil, fmt.Errorf("incomplete Scoop installation for %q", app.Name)
		}
		id := app.Source + "/" + app.Name
		if target != "" && !strings.EqualFold(id, target) {
			return nil, fmt.Errorf("Scoop app %q was installed from a different source", app.Name)
		}
		if !validScoopID(id) {
			continue
		}
		e := Entry{Source: "scoop", ID: id, Version: app.Version}
		if status != "" {
			key := installed{strings.ToLower(app.Name), app.Version}
			if strings.Contains(app.Info, "Held package") {
				continue
			}
			e.Latest = latest[key]
			if e.Latest != "" && global[key] {
				return nil, fmt.Errorf("cannot distinguish local and global Scoop updates for %q", app.Name)
			}
			if e.Latest == "" {
				continue
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}
