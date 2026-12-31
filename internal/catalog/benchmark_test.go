package catalog

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func BenchmarkCatalog(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "catalog.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := db.Close(); err != nil {
			b.Error(err)
		}
	})
	const size = 50000
	packages := make([]provider.Package, size)
	for i := range packages {
		packages[i] = provider.Package{Source: "apt", ID: fmt.Sprintf("tool-%05d", i), Description: "Command line utilities", Version: "1.0"}
	}
	packages[size-1].Description = "Find duplicate images"
	snapshot := feed(packages...)
	if n, err := db.Sync(b.Context(), "apt", snapshot); err != nil || n != size {
		b.Fatalf("seed changed %d rows: %v", n, err)
	}
	for _, query := range []struct {
		name string
		text string
		want int
	}{
		{"Prefix", "tool-49", 30},
		{"Description", "duplicate", 1},
		{"Missing", "absent", 0},
	} {
		b.Run(query.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				hits, err := db.Search(b.Context(), "", query.text, 30)
				if err != nil || len(hits) != query.want {
					b.Fatalf("%q returned %d results: %v", query.text, len(hits), err)
				}
			}
		})
	}
	b.Run("Unchanged", func(b *testing.B) {
		for b.Loop() {
			n, err := db.Sync(b.Context(), "apt", snapshot)
			if n != 0 || err != nil {
				b.Fatalf("unchanged sync changed %d packages: %v", n, err)
			}
		}
	})
}
