package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const repository = "https://github.com/m1ngsama/automa/releases/download/"

type Release struct {
	Version string
	URL     string
	Newer   bool
	digest  string
}

func numbers(version string) ([]uint64, error) {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid version %q", version)
	}
	var values []uint64
	for _, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return nil, fmt.Errorf("invalid version %q", version)
		}
		values = append(values, n)
	}
	return values, nil
}

func get(ctx context.Context, client *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.Request.URL.Scheme != "https" {
		return nil, errors.Join(fmt.Errorf("GET %s: HTTPS required", url), resp.Body.Close())
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.Join(fmt.Errorf("GET %s: %s", url, resp.Status), resp.Body.Close())
	}
	return resp.Body, nil
}

// Latest checks the stable GitHub release for this platform without downloading an archive.
func Latest(ctx context.Context, client *http.Client, current string) (Release, error) {
	local, err := numbers(current)
	if err != nil {
		return Release{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := get(ctx, client, "https://api.github.com/repos/m1ngsama/automa/releases/latest")
	if err != nil {
		return Release{}, err
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct{ Name, Digest, State string }
	}
	err = json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&data)
	if err = errors.Join(err, body.Close()); err != nil {
		return Release{}, err
	}
	v, ok := strings.CutPrefix(data.Tag, "v")
	if !ok || data.Draft || data.Prerelease {
		return Release{}, errors.New("expected a stable release")
	}
	remote, err := numbers(v)
	if err != nil {
		return Release{}, err
	}
	name := "automa-" + runtime.GOOS + "-" + runtime.GOARCH + ".zip"
	for _, asset := range data.Assets {
		if asset.Name == name && asset.State == "uploaded" && strings.HasPrefix(asset.Digest, "sha256:") && len(asset.Digest) == 71 {
			return Release{v, repository + data.Tag + "/" + name, slices.Compare(remote, local) > 0, asset.Digest}, nil
		}
	}
	return Release{}, fmt.Errorf("no verified %s in %s", name, data.Tag)
}

// Install verifies the release archive before atomically replacing an existing regular file.
func (r Release) Install(ctx context.Context, client *http.Client, path string) (err error) {
	if !r.Newer {
		return errors.New("refusing to reinstall or downgrade")
	}
	old, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !old.Mode().IsRegular() {
		return fmt.Errorf("refusing to replace %s", path)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(path), ".automa-update-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	body, err := get(ctx, client, r.URL)
	if err != nil {
		return err
	}
	archive := filepath.Join(tmp, "release.zip")
	f, err := os.Create(archive)
	if err != nil {
		return errors.Join(err, body.Close())
	}
	hash := sha256.New()
	const limit = 32 << 20
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, limit+1))
	if err = errors.Join(err, f.Close(), body.Close()); err != nil {
		return err
	}
	if n > limit || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != r.digest {
		return errors.New("release archive exceeds 32 MiB or fails SHA-256 verification")
	}
	next := filepath.Join(tmp, "automa")
	if err := extract(archive, next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	now, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(old, now) {
		return errors.New("installation changed during the update")
	}
	return os.Rename(next, path)
}

func extract(archive, next string) (err error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	in, err := reader.Open("automa")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return err
	}
	const limit = 64 << 20
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	if n == 0 || n > limit {
		return errors.New("invalid executable size")
	}
	return nil
}
