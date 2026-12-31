package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/m1ngsama/automa/internal/provider"
	_ "modernc.org/sqlite"
)

type Catalog struct{ db *sql.DB }

type Feed func(context.Context, func(provider.Package) error) error

type RemoteFeed func(context.Context, string, string, func(provider.Package) error) (string, error)

type Snapshot struct {
	Source string `json:"source"`
	Count  int    `json:"count"`
	Synced string `json:"synced"`
}

const schema = `
CREATE TABLE IF NOT EXISTS packages (
    source TEXT NOT NULL, id TEXT NOT NULL COLLATE NOCASE, version TEXT NOT NULL,
    description TEXT NOT NULL, homepage TEXT NOT NULL, license TEXT NOT NULL, disabled INTEGER NOT NULL, blocked TEXT NOT NULL,
    PRIMARY KEY(source,id)
);
CREATE INDEX IF NOT EXISTS by_name ON packages(id,source);
CREATE TABLE IF NOT EXISTS snapshots (source TEXT PRIMARY KEY, count INTEGER, synced TEXT);
CREATE TABLE IF NOT EXISTS validators (source TEXT PRIMARY KEY, tag TEXT NOT NULL);
CREATE VIRTUAL TABLE IF NOT EXISTS search USING fts5(id,description,content='packages',tokenize='trigram');
CREATE TRIGGER IF NOT EXISTS index_add AFTER INSERT ON packages BEGIN
    INSERT INTO search(rowid,id,description) VALUES(new.rowid,new.id,new.description);
END;
CREATE TRIGGER IF NOT EXISTS index_remove AFTER DELETE ON packages BEGIN
    INSERT INTO search(search,rowid,id,description) VALUES('delete',old.rowid,old.id,old.description);
END;
CREATE TRIGGER IF NOT EXISTS index_change AFTER UPDATE ON packages BEGIN
    INSERT INTO search(search,rowid,id,description) VALUES('delete',old.rowid,old.id,old.description);
    INSERT INTO search(rowid,id,description) VALUES(new.rowid,new.id,new.description);
END;`

func Open(path string) (*Catalog, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=5000;" + schema); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Catalog{db}, nil
}

func (c *Catalog) Close() error { return c.db.Close() }

// Sync stages a complete source before replacing changed records. A missing
// or interrupted feed leaves the last successful snapshot available.
func (c *Catalog) Sync(ctx context.Context, src string, feed Feed) (changed int64, err error) {
	return c.Refresh(ctx, src, func(ctx context.Context, _, _ string, emit func(provider.Package) error) (string, error) {
		return "", feed(ctx, emit)
	})
}

// Refresh atomically stores the feed and its validator. Returning the same
// nonempty validator without rows confirms the previous snapshot.
func (c *Catalog) Refresh(ctx context.Context, src string, feed RemoteFeed) (changed int64, err error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		if e := tx.Rollback(); e != nil && !errors.Is(e, sql.ErrTxDone) {
			err = errors.Join(err, e)
		}
	}()
	var previous string
	if err := tx.QueryRowContext(ctx, "SELECT tag FROM validators WHERE source=?", src).Scan(&previous); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TEMP TABLE incoming (
        id TEXT COLLATE NOCASE PRIMARY KEY, version TEXT, description TEXT,
        homepage TEXT, license TEXT, disabled INTEGER, blocked TEXT) WITHOUT ROWID`); err != nil {
		return 0, err
	}
	insert, err := tx.PrepareContext(ctx, "INSERT INTO incoming VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING")
	if err != nil {
		return 0, err
	}
	count := 0
	tag, err := feed(ctx, src, previous, func(p provider.Package) error {
		if p.Source != src || p.ID == "" || clean(p.ID) != p.ID {
			return fmt.Errorf("invalid package %q from %q", p.ID, p.Source)
		}
		_, e := insert.Exec(p.ID, clean(p.Version), clean(p.Description), clean(p.Homepage), clean(p.License), p.Disabled, clean(p.Blocked))
		count++
		return e
	})
	if err = errors.Join(err, insert.Close()); err != nil {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if count == 0 {
		if previous == "" || tag != previous {
			return 0, fmt.Errorf("%s returned no packages", src)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE snapshots SET synced=? WHERE source=?", now, src); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "DROP TABLE incoming"); err != nil {
			return 0, err
		}
		return 0, tx.Commit()
	}
	if tag != previous {
		if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO validators VALUES(?,?)", src, tag); err != nil {
			return 0, err
		}
	}
	for _, q := range []string{
		`DELETE FROM packages AS p WHERE source=? AND NOT EXISTS (
          SELECT 1 FROM incoming i WHERE i.id=p.id)`,
		`INSERT INTO packages SELECT ?1,i.* FROM incoming i WHERE true
          ON CONFLICT(source,id) DO UPDATE SET id=excluded.id, version=excluded.version,
          description=excluded.description, homepage=excluded.homepage, license=excluded.license,
          disabled=excluded.disabled,blocked=excluded.blocked
          WHERE packages.id<>excluded.id COLLATE BINARY OR
          (packages.version,packages.description,packages.homepage,packages.license,packages.disabled,packages.blocked)
          <> (excluded.version,excluded.description,excluded.homepage,excluded.license,excluded.disabled,excluded.blocked)`,
	} {
		res, e := tx.ExecContext(ctx, q, src)
		if e != nil {
			return 0, e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return 0, e
		}
		changed += n
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO snapshots VALUES(?,(SELECT count(*) FROM incoming),?)", src, now); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "DROP TABLE incoming"); err != nil {
		return 0, err
	}
	return changed, tx.Commit()
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}

func (c *Catalog) Snapshots(ctx context.Context) ([]Snapshot, error) {
	rows, err := c.db.QueryContext(ctx, "SELECT source,count,synced FROM snapshots ORDER BY source")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		var snap Snapshot
		if err := rows.Scan(&snap.Source, &snap.Count, &snap.Synced); err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

func (c *Catalog) Exact(ctx context.Context, src, id string) ([]provider.Package, error) {
	return c.query(ctx, `SELECT * FROM packages WHERE id=?1 AND (?2='' OR source=?2) ORDER BY source`, id, src)
}

// Named looks up a set of native IDs across sources in one indexed query.
func (c *Catalog) Named(ctx context.Context, ids []string) ([]provider.Package, error) {
	data, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return c.query(ctx, `SELECT * FROM packages WHERE id IN (SELECT value FROM json_each(?)) ORDER BY id,source`, string(data))
}

var escapeLike = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (c *Catalog) Search(ctx context.Context, src, term string, limit int) ([]provider.Package, error) {
	if term == "" || limit < 1 {
		return nil, errors.New("provide a query and a positive limit")
	}
	prefix := escapeLike.Replace(term) + "%"
	hits, err := c.query(ctx, `SELECT * FROM packages WHERE id LIKE ?1 ESCAPE '!' AND (?2='' OR source=?2)
            ORDER BY id,source LIMIT ?3`, prefix, src, limit)
	if err != nil || len(hits) == limit {
		return hits, err
	}
	if utf8.RuneCountInString(term) < 3 {
		if src != "" && src != "scoop" {
			return hits, nil
		}
		more, err := c.query(ctx, `SELECT * FROM packages WHERE source='scoop'
            AND id LIKE ?1 ESCAPE '!' AND id NOT LIKE ?2 ESCAPE '!'
            ORDER BY id LIMIT ?3`, "%/"+prefix, prefix, limit-len(hits))
		return append(hits, more...), err
	}
	literal := "\"" + strings.ReplaceAll(term, "\"", "\"\"") + "\""
	more, err := c.query(ctx, `SELECT p.* FROM search JOIN packages p ON p.rowid=search.rowid
        WHERE search MATCH ?1 AND (?2='' OR p.source=?2) AND p.id NOT LIKE ?4 ESCAPE '!'
        ORDER BY instr(lower(p.id),lower(?3))>0 DESC,
            p.disabled, length(p.id),p.id,p.source LIMIT ?5`, literal, src, term, prefix, limit-len(hits))
	if err != nil {
		return nil, err
	}
	return append(hits, more...), nil
}

func (c *Catalog) query(ctx context.Context, q string, args ...any) ([]provider.Package, error) {
	rows, err := c.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []provider.Package{}
	for rows.Next() {
		var p provider.Package
		if err := rows.Scan(&p.Source, &p.ID, &p.Version, &p.Description, &p.Homepage, &p.License, &p.Disabled, &p.Blocked); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (c *Catalog) Choices(ctx context.Context) ([]string, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT source||':'||id||char(9)||version||char(9)||description||
        CASE WHEN disabled THEN ' [disabled]' WHEN blocked<>'' THEN ' ['||blocked||']' ELSE '' END FROM packages ORDER BY id,source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var choices []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		choices = append(choices, line)
	}
	return choices, rows.Err()
}

func (c *Catalog) Candidates(ctx context.Context, local []string) ([]string, error) {
	ids := []string{}
	if len(local) == 0 {
		return ids, nil
	}
	rows, err := c.db.QueryContext(ctx, "SELECT source,id FROM packages WHERE disabled=0 AND blocked='' ORDER BY source,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var source, id string
		if err := rows.Scan(&source, &id); err != nil {
			return nil, err
		}
		if !slices.Contains(local, source) {
			continue
		}
		if _, err := provider.Plan("install", source, id); err != nil {
			continue
		}
		ids = append(ids, source+":"+id)
	}
	return ids, rows.Err()
}
