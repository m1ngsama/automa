package project

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

type Service struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Image   string `json:"image,omitempty"`
}

// Services searches active services in trusted local projects, ordered by project
// and service name. A project error invalidates the entire result.
func Services(ctx context.Context, root, query string) ([]Service, error) {
	names, err := List(root)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	query = strings.ToLower(query)
	groups := make([][]Service, len(names))
	workers := min(4, len(names))
	var wg sync.WaitGroup
	for start := range workers {
		wg.Go(func() {
			for i := start; i < len(names) && ctx.Err() == nil; i += workers {
				matches, err := projectServices(ctx, root, names[i], query)
				if err != nil {
					cancel(err)
					return
				}
				groups[i] = matches
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	results := []Service{}
	for _, services := range groups {
		results = append(results, services...)
	}
	return results, nil
}

func projectServices(ctx context.Context, root, project, query string) ([]Service, error) {
	// Both the rendered config and Compose diagnostics can contain credentials.
	var output bytes.Buffer
	if err := Run(ctx, root, project, []string{"config", "--format", "json"}, nil, &output, nil); err != nil {
		return nil, fmt.Errorf("docker compose config failed for %q (%w). Run automa check for details", project, err)
	}
	var config struct {
		Services map[string]struct{ Image string }
	}
	if err := json.Unmarshal(output.Bytes(), &config); err != nil {
		return nil, fmt.Errorf("cannot decode Compose JSON for %q: %w", project, err)
	}
	var matches []Service
	all := strings.Contains(strings.ToLower(project), query)
	for _, name := range slices.Sorted(maps.Keys(config.Services)) {
		image := config.Services[name].Image
		if all || strings.Contains(strings.ToLower(name), query) || strings.Contains(strings.ToLower(image), query) {
			matches = append(matches, Service{Project: project, Name: name, Image: image})
		}
	}
	return matches, nil
}
