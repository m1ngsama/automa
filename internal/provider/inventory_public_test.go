package provider

import (
	"slices"
	"testing"
)

func TestBrewInventoryInstalledKegs(t *testing.T) {
	got, err := brewInstalled("brew", "python@3.13 3.13.1 3.13.2\nfoo 2.7_3\n")
	want := []Entry{
		{Source: "brew", ID: "python@3.13", Version: "3.13.1 3.13.2"},
		{Source: "brew", ID: "foo", Version: "2.7_3"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestBrewInventoryMissingVersion(t *testing.T) {
	if entries, err := brewInstalled("cask", "firefox\n"); err == nil {
		t.Fatalf("accepted an incomplete cask row: %+v", entries)
	}
}

func TestBrewInventoryFormulaUpdates(t *testing.T) {
	got, err := brewOutdated("brew", `{"formulae":[
		{"name":"test","installed_versions":["1.0","1.1"],"current_version":"2.0","pinned":false},
		{"name":"held","installed_versions":["1.0"],"current_version":"2.0","pinned":true}
	],"casks":[]}`)
	want := []Entry{{Source: "brew", ID: "test", Version: "1.0 1.1", Latest: "2.0"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestBrewInventoryCaskUpdates(t *testing.T) {
	got, err := brewOutdated("cask", `{"formulae":[],"casks":[
		{"name":"test","installed_versions":["2.0,31"],"current_version":"2.0,32"}
	]}`)
	want := []Entry{{Source: "cask", ID: "test", Version: "2.0,31", Latest: "2.0,32"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestBrewInventoryInvalidResponse(t *testing.T) {
	if entries, err := brewOutdated("cask", `{"formulae":[]}`); err == nil {
		t.Fatalf("accepted a response missing casks: %+v", entries)
	}
}

func TestWinGetInventoryExport(t *testing.T) {
	got, err := wingetExport([]byte("\ufeff" + `{"Sources":[
		{"SourceDetails":{"Name":"winget"},"Packages":[
			{"PackageIdentifier":"Vendor.LongApplication.Identifier","Version":"1.1 beta"}
		]},
		{"SourceDetails":{"Name":"msstore"},"Packages":[{"PackageIdentifier":"Other","Version":"3.0"}]}
	]}`))
	want := []Entry{{Source: "winget", ID: "Vendor.LongApplication.Identifier", Version: "1.1 beta"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestWinGetUpdates(t *testing.T) {
	got, err := wingetUpdates(`[
		{"Id":"Vendor.Café","InstalledVersion":"1.9","IsUpdateAvailable":true,"AvailableVersions":["1.10","1.9"]},
		{"Id":"Vendor.Pinned","InstalledVersion":"1.9","IsUpdateAvailable":false,"AvailableVersions":["1.10","1.9"]}
	]`)
	want := []Entry{{Source: "winget", ID: "Vendor.Café", Version: "1.9", Latest: "1.10"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestWinGetInventoryMissingVersion(t *testing.T) {
	if entries, err := wingetExport([]byte(`{"Sources":[{"SourceDetails":{"Name":"winget"},"Packages":[{"PackageIdentifier":"Vendor.App"}]}]}`)); err == nil {
		t.Fatalf("accepted an incomplete WinGet export: %+v", entries)
	}
}
