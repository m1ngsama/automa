package source

import (
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func packageFor(t *testing.T, host brewHost, source, data string) provider.Package {
	t.Helper()
	var got provider.Package
	if err := homebrew(host, source, strings.NewReader(data), func(p provider.Package) error {
		got = p
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFormulaPlatformRequirements(t *testing.T) {
	host := brewHost{os: "linux", arch: "arm64"}
	got := packageFor(t, host, "brew", `[{"name":"test","versions":{"stable":"2"},
		"requirements":[{"name":"macos","specs":["head"]},{"name":"arch","version":"x86_64","contexts":["build"],"specs":["stable"]}],
		"variations":{"arm64_linux":{"requirements":[{"name":"arch","version":"x86_64","specs":["stable"]}]}}}]`)
	if !strings.Contains(got.Blocked, "x86_64") || got.Disabled {
		t.Fatalf("expected an architecture conflict, got %+v", got)
	}
}

func TestFormulaIgnoresHeadAndBuildConstraints(t *testing.T) {
	got := packageFor(t, brewHost{os: "linux", arch: "x86_64"}, "brew", `[{"name":"test","versions":{"stable":"2"},
		"requirements":[{"name":"macos","specs":["head"]},{"name":"macos","contexts":["build"],"specs":["stable"]}]}]`)
	if got.Blocked != "" {
		t.Fatal(got.Blocked)
	}
}

func TestFormulaMinimumMacOS(t *testing.T) {
	got := packageFor(t, brewHost{os: "darwin", arch: "arm64", major: 15}, "brew", `[{"name":"test","versions":{"stable":"2"},
		"requirements":[{"name":"macos","version":"26","specs":["stable"]}]}]`)
	if !strings.Contains(got.Blocked, "26") {
		t.Fatalf("expected a minimum macOS version, got %+v", got)
	}
}

func TestVariationReplacesRequirements(t *testing.T) {
	got := packageFor(t, brewHost{os: "darwin", arch: "arm64", major: 15}, "brew", `[{"name":"test","versions":{"stable":"2"},
		"requirements":[{"name":"macos","version":"26","specs":["stable"]}],
		"variations":{"arm64_sequoia":{"requirements":[{"name":"macos","version":null,"specs":["stable"]}]}}}]`)
	if got.Blocked != "" {
		t.Fatal(got.Blocked)
	}
}

func TestCaskPlatformOverrides(t *testing.T) {
	got := packageFor(t, brewHost{os: "darwin", arch: "arm64", major: 15}, "cask", `[{"token":"test","version":"2",
		"supported_platforms":["arm64_sequoia"],"disabled":true,
		"variations":{"arm64_sequoia":{"version":"1","disabled":false}}}]`)
	if got.Blocked != "" || got.Disabled || got.Version != "1" {
		t.Fatalf("expected the Apple Silicon variation, got %+v", got)
	}
}

func TestLinuxFormulaOverrides(t *testing.T) {
	got := packageFor(t, brewHost{os: "linux", arch: "x86_64"}, "brew", `[{"name":"test","versions":{"stable":"2"},
		"requirements":[{"name":"macos","version":null,"specs":["stable"]}],
		"variations":{"x86_64_linux":{"requirements":[],"versions":{"stable":"1"},"disabled":true}}}]`)
	if got.Blocked != "" || !got.Disabled || got.Version != "1" {
		t.Fatalf("expected the Linux variation, got %+v", got)
	}
}

func TestIntelCaskMismatch(t *testing.T) {
	got := packageFor(t, brewHost{os: "darwin", arch: "x86_64", major: 15}, "cask", `[{"token":"test","version":"2","supported_platforms":["arm64_sequoia"]}]`)
	if !strings.Contains(got.Blocked, "sequoia") {
		t.Fatalf("expected a platform conflict, got %+v", got)
	}
}

func TestBrowseOnWindows(t *testing.T) {
	got := packageFor(t, brewHost{os: "windows", arch: "x86_64"}, "cask", `[{"token":"test","version":"2","supported_platforms":["arm64_sequoia"]}]`)
	if got.Blocked != "" {
		t.Fatal(got.Blocked)
	}
}
