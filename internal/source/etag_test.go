package source

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/m1ngsama/automa/internal/provider"
)

func fetch(ctx context.Context, src, endpoint string, emit func(provider.Package) error) error {
	_, err := request(ctx, src, endpoint, "", emit)
	return err
}

func TestConditionalRequest(t *testing.T) {
	const etag = `W/"first"`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		if _, err := io.WriteString(w, `[{"token":"firefox","version":"145.0"}]`); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	count := 0
	emit := func(provider.Package) error { count++; return nil }
	tag, err := request(t.Context(), "cask", server.URL, "", emit)
	if err != nil || count != 1 || tag == "" {
		t.Fatalf("first request returned %q, %v and %d packages", tag, err, count)
	}
	next, err := request(t.Context(), "cask", server.URL, tag, emit)
	if err != nil || next != tag || count != 1 {
		t.Fatalf("unchanged request returned %q, %v and %d total packages", next, err, count)
	}
}

func TestNoSnapshotForNotModified(t *testing.T) {
	url := catalog(t, http.StatusNotModified, "")
	if _, err := request(t.Context(), "brew", url, "", nil); err == nil {
		t.Fatal("accepted 304 without a previous snapshot")
	}
}
