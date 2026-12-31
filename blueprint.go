package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/m1ngsama/automa/internal/blueprint"
)

func blueprintCommand(ctx context.Context, args []string, asJSON bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if args[0] == "catalog" {
		query := strings.Join(args[1:], " ")
		matches := blueprint.Search(query)
		if asJSON {
			return output(matches)
		}
		if len(matches) == 1 && strings.EqualFold(matches[0].Name, query) {
			_, err := fmt.Print(matches[0].Compose)
			return err
		}
		if len(matches) == 0 {
			_, err := fmt.Fprintln(os.Stderr, "No matching services. Run automa catalog to list them all.")
			return err
		}
		for _, s := range matches {
			if _, err := fmt.Printf("%-12s  127.0.0.1:%-5d  %s\n", s.Name, s.Port, s.Description); err != nil {
				return err
			}
		}
		return nil
	}
	if len(args) < 2 || len(args) > 3 {
		return errors.New("usage: automa init <service> [project]")
	}
	matches := blueprint.Search(args[1])
	if len(matches) != 1 || !strings.EqualFold(matches[0].Name, args[1]) {
		return fmt.Errorf("unknown service %q. Run automa catalog to list services", args[1])
	}
	s := matches[0]
	name := s.Name
	if len(args) == 3 {
		name = args[2]
	}
	root, err := projectsRoot()
	if err != nil {
		return err
	}
	if err := s.Create(root, name); err != nil {
		return fmt.Errorf("cannot create project %q in %s: %w", name, root, err)
	}
	_, err = fmt.Printf("Created %s\nReview the file, then run automa check before automa deploy %s.\n", filepath.Join(root, name, "compose.yaml"), name)
	return err
}
