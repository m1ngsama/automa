package provider

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"unicode"
)

type Package struct {
	Source      string `json:"source"`
	ID          string `json:"id"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	License     string `json:"license"`
	Disabled    bool   `json:"disabled"`
	Blocked     string `json:"blocked,omitempty"`
}

func Available() []string {
	var sources []string
	if runtime.GOOS == "windows" && has("winget") {
		sources = append(sources, "winget")
	}
	if runtime.GOOS == "windows" && has("scoop") && has("scoop.ps1") {
		sources = append(sources, "scoop")
	}
	if runtime.GOOS == "linux" {
		if has("apt") && has("apt-cache") && has("dpkg-query") {
			sources = append(sources, "apt")
		}
		if has("dnf") && has("rpm") {
			sources = append(sources, "dnf")
		}
		if has("pacman") {
			sources = append(sources, "pacman")
		}
		if has("flatpak") {
			sources = append(sources, "flatpak")
		}
	}
	if (runtime.GOOS == "darwin" || runtime.GOOS == "linux") && has("brew") {
		sources = append(sources, "brew")
		if runtime.GOOS == "darwin" {
			sources = append(sources, "cask")
		}
	}
	return sources
}

func has(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func ValidateID(source, id string) error {
	symbols := "._+-"
	switch source {
	case "scoop":
		if !validScoopID(id) {
			return fmt.Errorf("invalid Scoop ID %q. Use bucket/name", id)
		}
		return nil
	case "brew", "cask", "pacman":
		symbols += "@"
	case "winget":
		symbols += "!&,@"
	case "flatpak":
		if strings.Count(id, ".") < 2 || strings.Contains(id, "..") || strings.HasSuffix(id, ".") {
			return fmt.Errorf("invalid Flatpak application ID %q", id)
		}
		symbols = "._-"
	case "apt", "dnf":
	default:
		return fmt.Errorf("unknown package source %q", source)
	}
	if id == "" || id[0] == '-' || id[0] == '.' || id == "@" {
		return fmt.Errorf("invalid %s package ID %q", source, id)
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune(symbols, r) {
			continue
		}
		if source == "winget" && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)) {
			continue
		}
		return fmt.Errorf("invalid %s package ID %q", source, id)
	}
	return nil
}

func brewFlag(source string) string {
	if source == "cask" {
		return "--cask"
	}
	return "--formula"
}

// Plan returns a command and its arguments for direct execution without a shell.
func Plan(action, source, id string) ([]string, error) {
	if err := ValidateID(source, id); err != nil {
		return nil, err
	}
	switch action {
	case "install", "remove":
	case "update":
		action = "upgrade"
	default:
		return nil, fmt.Errorf("unknown package action %q", action)
	}
	switch source {
	case "apt":
		// APT treats trailing + and - as overrides of the requested operation.
		if strings.HasSuffix(id, "-") || strings.HasSuffix(id, "+") {
			return nil, fmt.Errorf("ambiguous APT package ID %q ends in an action modifier", id)
		}
		if action == "upgrade" {
			return []string{"apt", "install", "--only-upgrade", "--", id}, nil
		}
		return []string{"apt", action, "--", id}, nil
	case "dnf":
		return []string{"dnf", action, "--", id}, nil
	case "flatpak":
		ref := id + "//stable"
		if action == "install" {
			return []string{"flatpak", "install", "--system", "--app", "flathub", ref}, nil
		}
		if action == "remove" {
			action = "uninstall"
		} else {
			action = "update"
		}
		return []string{"flatpak", action, "--system", "--app", ref}, nil
	case "pacman":
		if action == "upgrade" {
			return nil, fmt.Errorf("Arch does not support partial upgrades. Use a full system upgrade to update %s", id)
		}
		if action == "remove" {
			return []string{"pacman", "-R", "--", id}, nil
		}
		return []string{"pacman", "-S", "--needed", "--", id}, nil
	case "scoop":
		if action != "install" {
			_, id, _ = strings.Cut(id, "/")
			if action == "upgrade" {
				action = "update"
			} else {
				action = "uninstall"
			}
		}
		return []string{"scoop", action, id}, nil
	case "winget":
		if action == "remove" {
			action = "uninstall"
		}
		return []string{"winget", action, "--id", id, "--exact", "--source", "winget"}, nil
	default:
		if action == "remove" {
			action = "uninstall"
		}
		return []string{"brew", action, brewFlag(source), id}, nil
	}
}
