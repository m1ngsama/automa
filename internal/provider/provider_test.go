package provider

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func wantPlan(t *testing.T, action, source, id string, want ...string) {
	t.Helper()
	got, err := Plan(action, source, id)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Plan(%q, %q, %q) returned %q, %v, want %q", action, source, id, got, err, want)
	}
}

func TestScopedPlan(t *testing.T) {
	wantPlan(t, "install", "brew", "python@3.14", "brew", "install", "--formula", "python@3.14")
	wantPlan(t, "remove", "cask", "alfred", "brew", "uninstall", "--cask", "alfred")
	wantPlan(t, "update", "apt", "fd-find", "apt", "install", "--only-upgrade", "--", "fd-find")
	wantPlan(t, "update", "dnf", "fd-find", "dnf", "upgrade", "--", "fd-find")
	wantPlan(t, "remove", "pacman", "fd", "pacman", "-R", "--", "fd")
	wantPlan(t, "install", "winget", "sharkdp.fd", "winget", "install", "--id", "sharkdp.fd", "--exact", "--source", "winget")
	wantPlan(t, "remove", "winget", "Vendor,Inc.Café&Co!@v1", "winget", "uninstall", "--id", "Vendor,Inc.Café&Co!@v1", "--exact", "--source", "winget")
}

func rejectPlan(t *testing.T, action, source, id string) {
	t.Helper()
	if argv, err := Plan(action, source, id); err == nil || len(argv) > 0 {
		t.Fatalf("Plan(%q,%q,%q) returned %q and %v, want no command and an error", action, source, id, argv, err)
	}
}

func TestInvalidPlan(t *testing.T) {
	rejectPlan(t, "install", "unknown", "fd")
	rejectPlan(t, "shell", "dnf", "fd")
	rejectPlan(t, "remove", "apt", "*")
	rejectPlan(t, "install", "apt", "--fix-broken")
	rejectPlan(t, "install", "apt", "foo-")
	rejectPlan(t, "remove", "apt", "foo+")
	rejectPlan(t, "install", "brew", "../local.rb")
	rejectPlan(t, "remove", "dnf", "@group")
	rejectPlan(t, "update", "pacman", "")
	rejectPlan(t, "install", "winget", "id\n--force")
}

func TestLocalApt(t *testing.T) {
	text := "Package: a\nVersion: 2\nDescription: Short: summary\n Long description\nHomepage: https://example.com\n\nPackage: b\nVersion: 1"
	var got []Package
	err := readIndex("apt", strings.NewReader(text), func(p Package) error { got = append(got, p); return nil })
	want := []Package{
		{Source: "apt", ID: "a", Version: "2", Description: "Short: summary", Homepage: "https://example.com"},
		{Source: "apt", ID: "b", Version: "1"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("read apt returned %+v, %v, want %+v", got, err, want)
	}
}

func TestLocalPacman(t *testing.T) {
	text := "Repository      : extra\nName            : fd\nVersion         : 10.0-1\nDescription     : File finder\nURL             : https://example.com\nLicenses        : MIT\n\n"
	var got Package
	err := readIndex("pacman", strings.NewReader(text), func(p Package) error { got = p; return nil })
	want := Package{Source: "pacman", ID: "fd", Version: "10.0-1", Description: "File finder", Homepage: "https://example.com", License: "MIT"}
	if err != nil || got != want {
		t.Fatalf("read pacman returned %+v, %v, want %+v", got, err, want)
	}
}

func TestLocalDNF(t *testing.T) {
	text := "fd-find\t10.0-1\thttps://example.com\tMIT\tFile finder\n\n"
	var got Package
	err := readIndex("dnf", strings.NewReader(text), func(p Package) error { got = p; return nil })
	want := Package{Source: "dnf", ID: "fd-find", Version: "10.0-1", Description: "File finder", Homepage: "https://example.com", License: "MIT"}
	if err != nil || got != want {
		t.Fatalf("read dnf returned %+v, %v, want %+v", got, err, want)
	}
}

func TestFailedEmit(t *testing.T) {
	rejected := errors.New("rejected row")
	err := readIndex("apt", strings.NewReader("Package: fd-find\nVersion: 1\n\n"), func(Package) error { return rejected })
	if !errors.Is(err, rejected) {
		t.Fatalf("got %v, want emission error", err)
	}
}

func TestInstalledVersion(t *testing.T) {
	version, err := installedVersion("apt", "fd-find", "fd-find config-files 3\n")
	if version != "" || err != nil {
		t.Fatalf("residual config returned %q, %v, want absent", version, err)
	}
	version, err = installedVersion("brew", "fd", "fd-other 1.2\nfd 2.0\n")
	if version != "2.0" || err != nil {
		t.Fatalf("exact version returned %q, %v, want 2.0", version, err)
	}
	version, err = installedVersion("winget", "sharkdp.fd", "Name   Id     Version\r\nFile finder  sharkdp.fd  1.0.0  2.0.0  winget\r\n")
	if version != "1.0.0" || err != nil {
		t.Fatalf("installed version returned %q, %v, want 1.0.0", version, err)
	}
	if got, err := installedVersion("winget", "sharkdp.fd", "File finder  sharkd… 1.0.0\r\n"); err == nil {
		t.Fatalf("accepted a truncated ID as version %q", got)
	}
}

func TestIncompleteIndex(t *testing.T) {
	rows := 0
	err := readIndex("apt", strings.NewReader("Package: fd-find\nVersion: 1\n\nPackage: damaged\n"), func(Package) error { rows++; return nil })
	if err == nil || rows != 1 {
		t.Fatalf("damaged record returned %d rows, %v, want 1 row and an error", rows, err)
	}
}

func TestUncertainStatus(t *testing.T) {
	if got, err := installedVersion("apt", "fd-find", "fd-find half-installed 3\n"); err == nil {
		t.Fatalf("half-installed package reported version %q instead of an error", got)
	}
}

func TestFlatpakScope(t *testing.T) {
	wantPlan(t, "install", "flatpak", "org.example.Editor", "flatpak", "install", "--system", "--app", "flathub", "org.example.Editor//stable")
	wantPlan(t, "update", "flatpak", "org.example.Editor", "flatpak", "update", "--system", "--app", "org.example.Editor//stable")
	wantPlan(t, "remove", "flatpak", "org.example.Editor", "flatpak", "uninstall", "--system", "--app", "org.example.Editor//stable")
	rejectPlan(t, "remove", "flatpak", "Editor")
	rejectPlan(t, "update", "flatpak", "org.example.Editor//beta")
	if got, err := installedVersion("flatpak", "org.example.Editor", "org.example.Editor\tstable\tother\t1.0\tdefabc123\n"); err == nil {
		t.Fatalf("reported version %q despite an unexpected remote", got)
	}
}

func TestFlatpakMultipleOrigins(t *testing.T) {
	rows := "org.example.Editor\tstable\tflathub\t1.0\tdefabc123\norg.example.Editor\tstable\tother\t2.0\tdefabc456\n"
	if got, err := installedVersion("flatpak", "org.example.Editor", rows); err == nil {
		t.Fatalf("reported version %q despite an ambiguous origin", got)
	}
}

func TestFlatpakMetadata(t *testing.T) {
	rows := "org.example.Editor\tbeta\tflathub\t2.0\tdefabc123\tPreview\norg.example.Editor\tstable\tflathub\t1.0\tdefabc456\tEditor\n"
	var got []Package
	err := readIndex("flatpak", strings.NewReader(rows), func(p Package) error { got = append(got, p); return nil })
	want := []Package{{Source: "flatpak", ID: "org.example.Editor", Version: "1.0", Description: "Editor"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("read Flatpak returned %+v, %v, want %+v", got, err, want)
	}
	version, err := installedVersion("flatpak", "org.example.Editor", "org.example.Editor\tstable\tflathub\t\tdefabc123\n")
	if err != nil || version != "defabc123" {
		t.Fatalf("version is %q, %v, expected active commit", version, err)
	}
}

func TestPacmanRejectsPartialUpgrade(t *testing.T) {
	rejectPlan(t, "update", "pacman", "fd")
}

func TestAPTForeignArchitecture(t *testing.T) {
	records := "Package: hello\nArchitecture: foreign\nVersion: 1\n\nPackage: hello\nArchitecture: all\nVersion: 2\n"
	var got []string
	if err := readIndex("apt", strings.NewReader(records), func(p Package) error { got = append(got, p.Version); return nil }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"2"}) {
		t.Fatalf("read versions %q, want only the architecture-independent package", got)
	}
	version, err := installedVersion("apt", "hello", "hello:foreign installed 1\nhello:all installed 2\n")
	if version != "2" || err != nil {
		t.Fatalf("wrong installed architecture: %q, %v", version, err)
	}
}
