package blueprint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Service struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Image       string `json:"image"`
	Homepage    string `json:"homepage"`
	Port        int    `json:"port"`
	Compose     string `json:"compose"`
}

func service(name, description, version string, port, target int) Service {
	image := name + ":" + version
	return Service{
		Name: name, Description: description, Image: image,
		Homepage: "https://hub.docker.com/_/" + name,
		Port:     port,
		Compose:  fmt.Sprintf("services:\n  %s:\n    image: %s\n    ports:\n      - \"127.0.0.1:%d:%d\"\n", name, image, port, target),
	}
}

// Search returns built-in Compose projects without contacting a registry.
func Search(query string) []Service {
	services := []Service{
		service("memcached", "In-memory cache", "1.6.47-alpine@sha256:6cddaa7796e9322de7ca2778b48ed7878c51b6514acaa68773f3282a75c76f32", 11211, 11211),
		service("nats", "Publish/subscribe messaging server", "2.15.4-alpine@sha256:fa092d225d8f01cf6a2e8dd0cb51f2dc9457a4cabc47996c18eb1c0bd79aa523", 4222, 4222),
		service("nginx", "HTTP web server", "1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce", 8080, 80),
	}
	query = strings.ToLower(query)
	matches := services[:0]
	for _, s := range services {
		if strings.Contains(s.Image, query) || strings.Contains(strings.ToLower(s.Description), query) {
			matches = append(matches, s)
		}
	}
	return matches
}

func validName(name string) bool {
	if !filepath.IsLocal(name) {
		return false
	}
	for i, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || i > 0 && (r == '-' || r == '_') {
			continue
		}
		return false
	}
	return true
}

// Create writes the preview into a new directory and never merges with an existing project.
func (s Service) Create(root, name string) (err error) {
	if !validName(name) {
		return fmt.Errorf("invalid Compose project name %q. Start with a lowercase letter or digit and use only a-z, 0-9, - or _", name)
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	if err = dir.Mkdir(name, 0700); err != nil {
		return err
	}
	path := filepath.Join(name, "compose.yaml")
	f, err := dir.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.Join(err, dir.Remove(name))
	}
	_, err = f.WriteString(s.Compose)
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, dir.Remove(path), dir.Remove(name))
	}
	return nil
}
