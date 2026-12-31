package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/m1ngsama/automa/internal/provider"
)

func inventory(ctx context.Context, requested []string, updates bool) ([]provider.Entry, error) {
	local := provider.Available()
	if len(local) == 0 {
		return nil, errors.New("no supported package manager detected. Run automa doctor")
	}
	for _, src := range requested {
		if !slices.Contains(local, src) {
			return nil, fmt.Errorf("%q is not a local source. Run automa doctor", src)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	entries := make([][]provider.Entry, len(local))
	problems := make([]error, len(local))
	var wg sync.WaitGroup
	for i, src := range local {
		if len(requested) != 0 && !slices.Contains(requested, src) {
			continue
		}
		wg.Go(func() {
			group, err := provider.Inventory(ctx, src, updates)
			if err != nil {
				problems[i] = fmt.Errorf("%s: %w", src, err)
				return
			}
			slices.SortFunc(group, func(a, b provider.Entry) int {
				if c := strings.Compare(a.ID, b.ID); c != 0 {
					return c
				}
				return strings.Compare(a.Version, b.Version)
			})
			entries[i] = group
		})
	}
	wg.Wait()
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	result := []provider.Entry{}
	for _, group := range entries {
		result = append(result, group...)
	}
	return result, nil
}

func inventoryLabel(entry provider.Entry) string {
	label := entry.Source + ":" + entry.ID + "\t" + entry.Version
	if entry.Latest != "" {
		label += " -> " + entry.Latest
	}
	return label
}

func showInventory(ctx context.Context, sources []string, updates, asJSON bool) error {
	entries, err := inventory(ctx, sources, updates)
	if err != nil {
		return err
	}
	if asJSON {
		return output(entries)
	}
	if len(entries) == 0 && updates {
		fmt.Fprintln(os.Stderr, "No updates reported by the selected managers.")
		return nil
	}
	w := bufio.NewWriter(os.Stdout)
	for _, entry := range entries {
		if _, err := fmt.Fprintln(w, inventoryLabel(entry)); err != nil {
			return err
		}
	}
	return w.Flush()
}
