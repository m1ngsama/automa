package catalog

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func temporary(t *testing.T) *Catalog {
	t.Helper()
	c, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	return c
}

func feed(items ...provider.Package) Feed {
	return func(_ context.Context, emit func(provider.Package) error) error {
		for _, p := range items {
			if err := emit(p); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestSyncAndLookup(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	first := provider.Package{Source: "brew", ID: "alfred", Description: "Local launcher", Version: "1"}
	second := provider.Package{Source: "apt", ID: "alfred", Description: "Network daemon", Version: "2"}
	initial := feed(first, provider.Package{Source: "brew", ID: "beta", Description: "Old launcher"})
	if n, err := c.Sync(ctx, "brew", initial); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if n, err := c.Sync(ctx, "brew", initial); err != nil || n != 0 {
		t.Fatalf("unchanged catalog rewrote %d packages: %v", n, err)
	}
	if _, err := c.Sync(ctx, "apt", feed(second)); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Exact(ctx, "", "alfred"); err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if got, err := c.Search(ctx, "", "launcher", 10); err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	first.Description = "Desktop utility"
	first.Disabled = true
	if n, err := c.Sync(ctx, "brew", feed(first)); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if got, err := c.Search(ctx, "", "launcher", 10); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if got, err := c.Exact(ctx, "brew", "ALFRED"); err != nil || len(got) != 1 || got[0] != first {
		t.Fatal(got, err)
	}
	if got, err := c.Search(ctx, "apt", "network", 10); err != nil || len(got) != 1 || got[0] != second {
		t.Fatal(got, err)
	}
}

func TestFailedSyncPreservesCatalog(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	p := provider.Package{Source: "brew", ID: "foo"}
	if _, err := c.Sync(ctx, "brew", feed(p)); err != nil {
		t.Fatal(err)
	}
	bad := errors.New("interrupted transfer")
	if _, err := c.Sync(ctx, "brew", func(ctx context.Context, emit func(provider.Package) error) error {
		if err := emit(provider.Package{Source: "brew", ID: "bar"}); err != nil {
			return err
		}
		return bad
	}); !errors.Is(err, bad) {
		t.Fatal(err)
	}
	if _, err := c.Sync(ctx, "brew", feed()); err == nil {
		t.Fatal("accepted empty catalog")
	}
	if got, err := c.Search(ctx, "", "foo", 10); err != nil || len(got) != 1 || got[0] != p {
		t.Fatal(got, err)
	}
}

func TestSearchLiteralAndShort(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	if _, err := c.Sync(ctx, "apt", feed(provider.Package{Source: "apt", ID: "fd-find"}, provider.Package{Source: "apt", ID: "g++"}, provider.Package{Source: "apt", ID: "fd"})); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Search(ctx, "", "fd", 1); err != nil || len(got) != 1 || got[0].ID != "fd" {
		t.Fatal(got, err)
	}
	if got, err := c.Search(ctx, "", "g++", 10); err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if got, err := c.Search(ctx, "", `foo" OR "g++`, 10); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestSnapshotDuplicatesAndHostConstraints(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	p := provider.Package{Source: "brew", ID: "example", Version: "1", Blocked: "requires Linux"}
	if n, err := c.Sync(ctx, "brew", feed(p, p)); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got, err := c.Exact(ctx, "brew", "example"); err != nil || len(got) != 1 || got[0] != p {
		t.Fatal(got, err)
	}
	if s, err := c.Snapshots(ctx); err != nil || len(s) != 1 || s[0].Count != 1 {
		t.Fatal(s, err)
	}
	p.Blocked = ""
	if n, err := c.Sync(ctx, "brew", feed(p)); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestRevalidateAfterFailedTransfer(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	p := provider.Package{Source: "brew", ID: "fd"}
	first := func(ctx context.Context, src, previous string, emit func(provider.Package) error) (string, error) {
		if previous != "" {
			t.Fatalf("unexpected validator on first sync: %q", previous)
		}
		return "one", emit(p)
	}
	if n, err := c.Refresh(ctx, "brew", first); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	failure := errors.New("failed network request")
	if _, err := c.Refresh(ctx, "brew", func(context.Context, string, string, func(provider.Package) error) (string, error) {
		return "two", failure
	}); !errors.Is(err, failure) {
		t.Fatalf("expected network failure, got %v", err)
	}
	n, err := c.Refresh(ctx, "brew", func(_ context.Context, src, previous string, _ func(provider.Package) error) (string, error) {
		if src != "brew" || previous != "one" {
			t.Fatalf("stale validator %q for source %q", previous, src)
		}
		return previous, nil
	})
	if err != nil || n != 0 {
		t.Fatalf("unchanged feed returned %d changes and %v", n, err)
	}
	if got, err := c.Search(ctx, "", "fd", 10); err != nil || len(got) != 1 || got[0] != p {
		t.Fatal(got, err)
	}
}

func TestCandidatesFilterByManagerAndCompatibility(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	if _, err := c.Sync(ctx, "brew", feed(provider.Package{Source: "brew", ID: "ok"}, provider.Package{Source: "brew", ID: "disabled", Disabled: true}, provider.Package{Source: "brew", ID: "foreign", Blocked: "requires Linux"})); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Sync(ctx, "apt", feed(provider.Package{Source: "apt", ID: "hello"})); err != nil {
		t.Fatal(err)
	}
	got, err := c.Candidates(ctx, []string{"brew"})
	if err != nil || len(got) != 1 || got[0] != "brew:ok" {
		t.Fatalf("got %v, %v, want only brew:ok", got, err)
	}
}

func TestSearchPrefersNativeNames(t *testing.T) {
	c := temporary(t)
	ctx := t.Context()
	if _, err := c.Sync(ctx, "brew", feed(
		provider.Package{Source: "brew", ID: "library"},
		provider.Package{Source: "brew", ID: "lib"},
		provider.Package{Source: "brew", ID: "glib"},
		provider.Package{Source: "brew", ID: "abc", Description: "A library"},
	)); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(ctx, "", "lib", 4)
	if err != nil || len(got) != 4 || got[0].ID != "lib" || got[1].ID != "library" || got[2].ID != "glib" || got[3].ID != "abc" {
		t.Fatalf("unexpected results for lib: %v, %v", got, err)
	}
	top, err := c.Search(ctx, "brew", "lib", 2)
	if err != nil || len(top) != 2 || top[0] != got[0] || top[1] != got[1] {
		t.Fatalf("unexpected top two matches: %v, %v", top, err)
	}
}

func TestShortScoopSearchAcrossBuckets(t *testing.T) {
	c := temporary(t)
	main := provider.Package{Source: "scoop", ID: "main/fd"}
	extras := provider.Package{Source: "scoop", ID: "extras/fdisk"}
	if _, err := c.Sync(t.Context(), "scoop", feed(main, extras)); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Search(t.Context(), "scoop", "fd", 30); err != nil || len(got) != 2 {
		t.Fatalf("expected both buckets for fd, got %v, %v", got, err)
	}
	if got, err := c.Search(t.Context(), "", "fd", 1); err != nil || len(got) != 1 {
		t.Fatalf("expected one match for fd, got %v, %v", got, err)
	}
}
