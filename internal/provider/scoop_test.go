package provider

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScoopPlan(t *testing.T) {
	wantPlan(t, "install", "scoop", "main/fd", "scoop", "install", "main/fd")
	wantPlan(t, "update", "scoop", "main/fd", "scoop", "update", "fd")
	wantPlan(t, "remove", "scoop", "main/fd", "scoop", "uninstall", "fd")
	rejectPlan(t, "remove", "scoop", "main/Scoop")
	rejectPlan(t, "install", "scoop", "fd")
	rejectPlan(t, "install", "scoop", "main/../fd")
	rejectPlan(t, "install", "scoop", "main/--global")
	rejectPlan(t, "install", "scoop", "main/fd.json")
	rejectPlan(t, "install", "scoop", "https://example.com/tool.json")
	rejectPlan(t, "install", "scoop", "main/fd@1")
	rejectPlan(t, "install", "scoop", "main/a&b")
	rejectPlan(t, "install", "scoop", "main/fd%PATH%")
	rejectPlan(t, "install", "scoop", "main/fd.")
	rejectPlan(t, "install", "scoop", "main/fd*")
}

func TestScoopLocalBuckets(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main", "bucket", "f", "fd.json")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"version":"2","description":"Find files","license":{"identifier":"MIT"},"homepage":"https://example.org"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main", "other.json"), []byte("unrelated"), 0644); err != nil {
		t.Fatal(err)
	}
	var got []Package
	err := scoopBuckets(t.Context(), dir, func(p Package) error { got = append(got, p); return nil })
	want := []Package{{Source: "scoop", ID: "main/fd", Version: "2", Description: "Find files", License: "MIT", Homepage: "https://example.org"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v, want %v", got, err, want)
	}
	stop := errors.New("stop")
	if err := scoopBuckets(t.Context(), dir, func(Package) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("got %v, want emit error", err)
	}
	if err := os.WriteFile(file, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := scoopBuckets(t.Context(), dir, func(Package) error { return nil }); err == nil {
		t.Fatal("accepted manifest without a version")
	}
}

func TestScoopInventory(t *testing.T) {
	const export = `{"apps":[{"Name":"fd","Source":"main","Version":"1"},{"Name":"git","Source":"main","Version":"3","Info":"Global install"},{"Name":"local","Version":"2","Source":"https://example.org/local.json"}]}`
	got, err := scoopEntries(export, "", "")
	want := []Entry{{Source: "scoop", ID: "main/fd", Version: "1"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v, want %v", got, err, want)
	}
	got, err = scoopEntries(export, `[{"Name":"fd","Installed Version":"1","Latest Version":"2"},{"Name":"git","Installed Version":"3","Latest Version":"4"}]`, "")
	want[0].Latest = "2"
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v, want %v", got, err, want)
	}
	if _, err := scoopEntries(export, "", "extras/fd"); err == nil {
		t.Fatal("accepted fd from the wrong bucket")
	}
	if _, err := scoopEntries(export, "", "main/local"); err == nil {
		t.Fatal("accepted a URL install as a bucket app")
	}
	if _, err := scoopEntries("{}", "", ""); err == nil {
		t.Fatal("accepted missing apps array")
	}
}

func TestScoopUpdateBoundaries(t *testing.T) {
	const export = `{"apps":[{"Name":"fd","Source":"main","Version":"1"},{"Name":"automa","Version":"3"},{"Name":"bat","Source":"main","Version":"1","Info":"Held package"}]}`
	got, err := scoopEntries(export, `[{"Name":"fd","Installed Version":"1","Latest Version":"2"},{"Name":"bat","Installed Version":"1","Latest Version":"2"}]`, "")
	want := []Entry{{Source: "scoop", ID: "main/fd", Version: "1", Latest: "2"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v, want %v", got, err, want)
	}
	if _, err := scoopEntries(export, "", "main/automa"); err == nil {
		t.Fatal("accepted unknown origin")
	}
	if _, err := scoopEntries(export, `[{"Name":"fd","Installed Version":"1","Latest Version":"\u001b[2J"}]`, ""); err == nil {
		t.Fatal("accepted terminal controls in a version")
	}
	if _, err := scoopEntries(export, `[{"Name":"fd","Latest Version":"2"}]`, ""); err == nil {
		t.Fatal("accepted missing installed version in an update")
	}
}

func TestScoopArchitecture(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "main"), 0755); err != nil {
		t.Fatal(err)
	}
	check := func(manifest, want string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "main", "demo.json"), []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		var got []string
		err := scoopBuckets(t.Context(), dir, func(p Package) error { got = append(got, p.Blocked); return nil })
		if err != nil || !slices.Equal(got, []string{want}) {
			t.Fatalf("Scoop manifest %s returned blocked %q, %v, want %q", manifest, got, err, want)
		}
	}
	const armOnly = `{"version":"1","architecture":{"arm64":{"url":"https://example.org/arm.zip"}}}`
	t.Setenv("PROCESSOR_ARCHITECTURE", "AMD64")
	t.Setenv("ProgramFiles(Arm)", "")
	check(armOnly, "requires ARM64")
	check(`{"version":"1","architecture":{"arm64":{"url":["https://example.org/a.zip"]},"64bit":{"hash":"abc"}}}`, "requires ARM64")
	check(`{"version":"1","url":"https://example.org/demo.zip","architecture":{"arm64":{"url":"https://example.org/arm.zip"}}}`, "")
	check(`{"version":"1","architecture":{"arm64":{"url":"arm.zip"},"32bit":{"url":"x86.zip"}}}`, "")
	check(`{"version":"1","architecture":{"arm64":{"url":"arm.zip"},"64bit":{"url":"x64.zip"}}}`, "")
	check(`{"version":"1","architecture":{"arm64":{"bin":"demo.exe"}}}`, "")
	check(`{"version":"1","architecture":{"arm64":{"url":[]}}}`, "")
	t.Setenv("ProgramFiles(Arm)", "C:\\Program Files (Arm)")
	check(armOnly, "")
	t.Setenv("PROCESSOR_ARCHITECTURE", "ARM64")
	check(`{"version":"1","architecture":{"64bit":{"url":"x64.zip"}}}`, "")
	check(`{"version":"1","architecture":{"32bit":{"url":"x86.zip"}}}`, "")
}
