package source

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type brewHost struct {
	os, arch string
	major    int
}

var localBrewHost = sync.OnceValues(func() (brewHost, error) {
	host := brewHost{os: runtime.GOOS, arch: runtime.GOARCH}
	if host.arch == "amd64" {
		host.arch = "x86_64"
	}
	if host.os == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		version, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-productVersion").Output()
		if err != nil {
			return host, fmt.Errorf("read macOS version: %w", err)
		}
		major, _, _ := strings.Cut(strings.TrimSpace(string(version)), ".")
		host.major, err = strconv.Atoi(major)
		if err != nil {
			return host, fmt.Errorf("parse macOS version: %w", err)
		}
	}
	return host, nil
})

func (h brewHost) tag() string {
	if h.arch != "arm64" && h.arch != "x86_64" {
		return ""
	}
	switch h.os {
	case "linux":
		return h.arch + "_linux"
	case "darwin":
		name := map[int]string{
			11: "big_sur", 12: "monterey", 13: "ventura", 14: "sonoma",
			15: "sequoia", 26: "tahoe", 27: "golden_gate",
		}[h.major]
		if name != "" && h.arch == "arm64" {
			return "arm64_" + name
		}
		return name
	}
	return ""
}

type requirement struct {
	Name, Version   string
	Contexts, Specs []string
}

func (h brewHost) blocked(requirements []requirement) string {
	if h.os != "darwin" && h.os != "linux" {
		return ""
	}
	for _, r := range requirements {
		if len(r.Contexts) != 0 || !slices.Contains(r.Specs, "stable") {
			continue
		}
		switch r.Name {
		case "arch":
			if (r.Version == "arm64" || r.Version == "x86_64") && h.arch != r.Version {
				return "requires " + r.Version
			}
		case "linux":
			if h.os != "linux" {
				return "requires Linux"
			}
		case "macos", "maximum_macos":
			if h.os != "darwin" {
				return "requires macOS"
			}
			major, err := strconv.Atoi(r.Version)
			if err != nil || h.major == 0 {
				continue
			}
			if r.Name == "macos" && h.major < major {
				return "requires macOS " + r.Version + " or later"
			}
			if r.Name == "maximum_macos" && h.major > major {
				return "requires macOS " + r.Version + " or earlier"
			}
		}
	}
	return ""
}
