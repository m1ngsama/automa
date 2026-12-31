package provider

import (
	"errors"
	"runtime"
	"slices"
	"testing"
)

func TestAPTInventory(t *testing.T) {
	out := "editor " + runtime.GOARCH + " installed 1:2-3\n" +
		"editor foreign installed 3\nfonts all installed 4\nold all config-files 2\nbroken all unpacked 2\n"
	got, err := aptEntries(out, false)
	want := []Entry{{Source: "apt", ID: "editor", Version: "1:2-3"}, {Source: "apt", ID: "fonts", Version: "4"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("APT inventory returned %+v, %v, want %+v", got, err, want)
	}
}

func TestAPTUpdates(t *testing.T) {
	got, err := aptEntries("editor all 9.8-1 10.0-2\neditor foreign 7 8\n", true)
	want := []Entry{{Source: "apt", ID: "editor", Version: "9.8-1", Latest: "10.0-2"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("APT updates returned %+v, %v, want %+v", got, err, want)
	}
}

func TestAPTTruncatedUpdates(t *testing.T) {
	got, err := aptEntries("editor all 1 2\nother all 3\n", true)
	if got != nil || err == nil {
		t.Fatalf("truncated APT updates returned %+v, %v, want only an error", got, err)
	}
}

func TestPacmanInventory(t *testing.T) {
	got, err := pacmanEntries("editor 2:1.1-1\n", false)
	want := []Entry{{Source: "pacman", ID: "editor", Version: "2:1.1-1"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("pacman inventory returned %+v, %v, want %+v", got, err, want)
	}
}

func TestPacmanUpdates(t *testing.T) {
	got, err := pacmanEntries("editor 2:1.1-1 -> 2:1.2-1\npinned 1-1 -> 2-1 [ignored]\n", true)
	want := []Entry{{Source: "pacman", ID: "editor", Version: "2:1.1-1", Latest: "2:1.2-1"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("pacman updates returned %+v, %v, want %+v", got, err, want)
	}
}

func TestRPMInventoryKeepsInstalledKernels(t *testing.T) {
	got, err := joinedInventory("dnf", false, func(args ...string) (string, error) {
		if args[0] != "rpm" {
			t.Fatalf("expected a local RPM query, got %q", args)
		}
		return "kernel\tx86_64\t0:5-1\nkernel\tx86_64\t6-1\n", nil
	})
	want := []Entry{{Source: "dnf", ID: "kernel", Version: "5-1"}, {Source: "dnf", ID: "kernel", Version: "6-1"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("RPM inventory returned %+v, %v, want %+v", got, err, want)
	}
}

func TestDNFUpdatesMatchArchitecture(t *testing.T) {
	got, err := joinedInventory("dnf", true, func(args ...string) (string, error) {
		if !slices.Contains(args, "--cacheonly") {
			t.Fatalf("expected a cached DNF query, got %q", args)
		}
		if slices.Contains(args, "--installed") {
			return "libfoo\tx86_64\t1:2-1\nlibfoo\ti686\t1:1-1\n", nil
		}
		return "libfoo\tx86_64\t1:3-1\n\nlibfoo\tx86_64\t1:3-1\n", nil
	})
	want := []Entry{{Source: "dnf", ID: "libfoo", Version: "1:2-1", Latest: "1:3-1"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("DNF updates returned %+v, %v, want %+v", got, err, want)
	}
}

func TestFlatpakUpdatesUseCommitsWithoutVersions(t *testing.T) {
	got, err := joinedInventory("flatpak", true, func(args ...string) (string, error) {
		if args[1] == "list" {
			return "org.example.Editor\tstable\tflathub\t\told\taarch64\n" +
				"org.example.Editor\tbeta\tflathub\t2\tbeta\taarch64\n" +
				"org.example.Editor\tstable\tother\t3\tother\taarch64\n", nil
		}
		if !slices.Contains(args, "--updates") || !slices.Contains(args, "--cached") {
			t.Fatalf("expected a cached Flatpak update query, got %q", args)
		}
		return "org.example.Editor\tstable\tflathub\t\tnew\taarch64\n", nil
	})
	want := []Entry{{Source: "flatpak", ID: "org.example.Editor", Version: "old", Latest: "new"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Flatpak updates returned %+v, %v, want %+v", got, err, want)
	}
}

func TestFlatpakSkipsRemoteWithoutFlathubApps(t *testing.T) {
	got, err := joinedInventory("flatpak", true, func(args ...string) (string, error) {
		if args[1] != "list" {
			t.Fatalf("unexpected Flatpak remote query %q", args)
		}
		return "org.example.Editor\tstable\tother\t1\told\taarch64\n", nil
	})
	if err != nil || len(got) != 0 {
		t.Fatalf("Flatpak without Flathub apps returned %+v, %v, want no updates", got, err)
	}
}

func TestDNFUnavailableCache(t *testing.T) {
	cacheErr := errors.New("no repository data")
	got, err := joinedInventory("dnf", true, func(args ...string) (string, error) {
		if slices.Contains(args, "--installed") {
			return "libfoo\tx86_64\t1:2-1\n", nil
		}
		return "", cacheErr
	})
	if got != nil || !errors.Is(err, cacheErr) {
		t.Fatalf("missing DNF cache returned %+v, %v, want the cache error", got, err)
	}
}
