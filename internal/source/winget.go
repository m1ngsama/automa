package source

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/m1ngsama/automa/internal/provider"
	_ "modernc.org/sqlite"
)

func winget(ctx context.Context, body io.Reader, emit func(provider.Package) error) (err error) {
	const maxArchive = 32 << 20
	data, err := io.ReadAll(io.LimitReader(body, maxArchive+1))
	if err != nil {
		return err
	}
	if len(data) > maxArchive {
		return errors.New("WinGet catalog exceeds 32 MiB")
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	index, err := archive.Open("Public/index.db")
	if err != nil {
		return err
	}
	defer index.Close()
	file, err := os.CreateTemp("", "automa-winget-*.db")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.Remove(file.Name())) }()
	const maxIndex = 128 << 20
	n, copyErr := io.Copy(file, io.LimitReader(index, maxIndex+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return err
	}
	if n > maxIndex {
		return errors.New("WinGet index exceeds 128 MiB")
	}
	return readIndex(ctx, file.Name(), emit)
}

func readIndex(ctx context.Context, path string, emit func(provider.Package) error) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(absolute), "/"),
		RawQuery: "mode=ro&immutable=1&_pragma=trusted_schema(off)",
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT id, latest_version, name FROM packages")
	if err != nil {
		return fmt.Errorf("read WinGet index: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		p := provider.Package{Source: "winget"}
		if err := rows.Scan(&p.ID, &p.Version, &p.Description); err != nil {
			return err
		}
		if err := emit(p); err != nil {
			return err
		}
	}
	return rows.Err()
}
