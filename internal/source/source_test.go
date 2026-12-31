package source

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func catalog(t *testing.T, status int, data string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		if _, err := io.WriteString(w, data); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func readCatalog(t *testing.T, source, data string) []provider.Package {
	t.Helper()
	var packages []provider.Package
	err := fetch(t.Context(), source, catalog(t, http.StatusOK, data), func(p provider.Package) error {
		packages = append(packages, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return packages
}

func TestFormula(t *testing.T) {
	got := readCatalog(t, "brew", `[{"name":"jq","desc":"JSON processor","homepage":"https://jqlang.org/","versions":{"stable":"1.8.1","head":"HEAD"},"license":"MIT","disabled":true}]`)
	want := []provider.Package{{
		Source: "brew", ID: "jq", Version: "1.8.1", Description: "JSON processor",
		Homepage: "https://jqlang.org/", License: "MIT", Disabled: true,
	}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCask(t *testing.T) {
	got := readCatalog(t, "cask", `[{"token":"firefox","name":["Mozilla Firefox"],"desc":"Browser","version":"145.0"}]`)
	want := []provider.Package{{Source: "cask", ID: "firefox", Version: "145.0", Description: "Browser"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestWinGet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE packages (id TEXT, name TEXT, latest_version TEXT);
		INSERT INTO packages VALUES ('Mozilla.Firefox', 'Mozilla Firefox', '145.0')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	member, err := archive.Create("Public/index.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	got := readCatalog(t, "winget", buf.String())
	want := []provider.Package{{Source: "winget", ID: "Mozilla.Firefox", Version: "145.0", Description: "Mozilla Firefox"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestStatusError(t *testing.T) {
	err := fetch(t.Context(), "brew", catalog(t, http.StatusForbidden, "[]"), nil)
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("got %v, want HTTP 403", err)
	}
}

func TestTruncatedCatalog(t *testing.T) {
	url := catalog(t, http.StatusOK, `[{"token":"firefox","version":"145.0"}`)
	if err := fetch(t.Context(), "cask", url, func(provider.Package) error { return nil }); err == nil {
		t.Fatal("accepted a truncated cask catalog")
	}
}

func TestEmptyCatalog(t *testing.T) {
	if err := fetch(t.Context(), "brew", catalog(t, http.StatusOK, "[]"), nil); err == nil {
		t.Fatal("accepted an empty formula catalog")
	}
}

func TestInvalidWinGetIndex(t *testing.T) {
	url := catalog(t, http.StatusOK, "invalid archive")
	if err := fetch(t.Context(), "winget", url, nil); !errors.Is(err, zip.ErrFormat) {
		t.Fatalf("got %v, want %v", err, zip.ErrFormat)
	}
}

func TestEmitError(t *testing.T) {
	url := catalog(t, http.StatusOK, `[{"token":"firefox","version":"145.0"}]`)
	want := errors.New("catalog write failed")
	err := fetch(t.Context(), "cask", url, func(provider.Package) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}
