package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/m1ngsama/automa/internal/provider"
)

// Fetch returns a validator for a complete catalog. An unchanged response
// returns the previous validator without emitting packages.
func Fetch(ctx context.Context, source, previous string, emit func(provider.Package) error) (string, error) {
	var endpoint string
	switch source {
	case "brew":
		endpoint = "https://formulae.brew.sh/api/formula.json"
	case "cask":
		endpoint = "https://formulae.brew.sh/api/cask.json"
	case "winget":
		endpoint = "https://cdn.winget.microsoft.com/cache/source2.msix"
	default:
		return "", fmt.Errorf("unknown catalog %q", source)
	}
	return request(ctx, source, endpoint, previous, emit)
}

func request(ctx context.Context, source, endpoint, previous string, emit func(provider.Package) error) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	var host brewHost
	if source != "winget" {
		host, err = localBrewHost()
		if err != nil {
			return "", err
		}
	}
	// Re-evaluate platform requirements after a system upgrade.
	prefix := fmt.Sprintf("%s/%s/%d|", host.os, host.arch, host.major)
	if tag, ok := strings.CutPrefix(previous, prefix); ok && tag != "" {
		req.Header.Set("If-None-Match", tag)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && req.Header.Get("If-None-Match") != "" {
		return previous, nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", endpoint, resp.Status)
	}
	seen := false
	add := func(p provider.Package) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.ID == "" || p.Version == "" {
			return fmt.Errorf("%s catalog has a package without an ID or version", source)
		}
		seen = true
		return emit(p)
	}
	if source == "winget" {
		err = winget(ctx, resp.Body, add)
	} else {
		err = homebrew(host, source, http.MaxBytesReader(nil, resp.Body, 128<<20), add)
	}
	if err != nil {
		return "", err
	}
	if !seen {
		return "", fmt.Errorf("%s catalog contains no packages", source)
	}
	if tag := resp.Header.Get("ETag"); tag != "" {
		return prefix + tag, nil
	}
	return "", nil
}

func homebrew(host brewHost, source string, body io.Reader, emit func(provider.Package) error) error {
	tag := host.tag()
	dec := json.NewDecoder(body)
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('[') {
		return errors.New("expected a Homebrew package array")
	}
	for dec.More() {
		var item struct {
			Name                                    json.RawMessage
			Token, Version, Desc, Homepage, License string
			Versions                                struct{ Stable string }
			Disabled                                bool
			Requirements                            []requirement
			SupportedPlatforms                      []string `json:"supported_platforms"`
			Variations                              map[string]json.RawMessage
		}
		if err := dec.Decode(&item); err != nil {
			return err
		}
		// Homebrew replaces whole fields, including the requirements array.
		if variant, ok := item.Variations[tag]; tag != "" && ok {
			var override struct {
				Version      string
				Versions     struct{ Stable string }
				Disabled     *bool
				Requirements []requirement
			}
			if err := json.Unmarshal(variant, &override); err != nil {
				return err
			}
			if override.Version != "" {
				item.Version = override.Version
			}
			if override.Versions.Stable != "" {
				item.Versions.Stable = override.Versions.Stable
			}
			if override.Disabled != nil {
				item.Disabled = *override.Disabled
			}
			if override.Requirements != nil {
				item.Requirements = override.Requirements
			}
		}
		p := provider.Package{
			Source: source, ID: item.Token, Version: item.Version,
			Description: item.Desc, Homepage: item.Homepage, License: item.License, Disabled: item.Disabled,
		}
		// Formula names are strings. Casks have a list of names and use the token as their ID.
		if source == "brew" {
			if err := json.Unmarshal(item.Name, &p.ID); err != nil {
				return err
			}
			p.Version = item.Versions.Stable
			p.Blocked = host.blocked(item.Requirements)
		} else if tag != "" && len(item.SupportedPlatforms) != 0 && !slices.Contains(item.SupportedPlatforms, tag) {
			p.Blocked = "cask does not support " + tag
		}
		if err := emit(p); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return errors.New("unexpected data after the Homebrew package array")
		}
		return err
	}
	return nil
}
