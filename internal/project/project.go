package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

var ErrNoProjects = errors.New("No projects yet. Add <project>/compose.yaml next to automa.")

func validName(name string) bool {
	return filepath.IsLocal(name) && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\")
}

func isProject(dir string) (bool, error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.IsDir() {
		return false, err
	}
	file, err := os.Lstat(filepath.Join(dir, "compose.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil && file.Mode().IsRegular(), err
}

// List returns visible child directories with a regular compose.yaml, in name order.
func List(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() || !validName(entry.Name()) {
			continue
		}
		ok, err := isProject(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		if ok {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// Check stops at the first invalid project and returns ErrNoProjects for an empty root.
func Check(ctx context.Context, root string, stdout, stderr io.Writer) error {
	names, err := List(root)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return ErrNoProjects
	}
	for _, name := range names {
		if _, err := fmt.Fprintln(stdout, "Checking", name); err != nil {
			return err
		}
		if err := CheckOne(ctx, root, name, stderr); err != nil {
			return err
		}
	}
	return nil
}

// CheckOne requires at least one active service under the project's selected profiles.
func CheckOne(ctx context.Context, root, name string, stderr io.Writer) error {
	var services strings.Builder
	if err := Run(ctx, root, name, []string{"config", "--services"}, nil, &services, stderr); err != nil {
		return err
	}
	if strings.TrimSpace(services.String()) == "" {
		return fmt.Errorf("%s has no active services. Check its profiles.", name)
	}
	return nil
}

// Run passes args to Docker Compose in the project directory and returns its exit error unchanged.
func Run(ctx context.Context, root, name string, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if !validName(name) {
		return fmt.Errorf("Invalid project name: %s", name)
	}
	dir := filepath.Join(root, name)
	ok, err := isProject(dir)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("Project not found: %s. Run ./automa list.", name)
	}

	cmd := exec.CommandContext(ctx, "docker", append([]string{"compose"}, args...)...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(pair string) bool {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "COMPOSE_FILE", "COMPOSE_PROJECT_NAME", "COMPOSE_ENV_FILES":
			return true
		}
		return false
	})
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	return cmd.Run()
}
