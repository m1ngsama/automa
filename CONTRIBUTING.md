# <img src=".github/brand/mark.webp" alt="" width="36"> Contributing

For a bug report, include the OS and architecture, automa version, relevant manager version,
the smallest command that reproduces the problem and its exit code.
Remove credentials, private paths, package inventories and environment files before sharing output.

## Build and test

Use [Go](https://go.dev/dl/) 1.26 or later. Run these commands from the repository root.

```sh
go mod verify
go vet ./...
go build -trimpath -buildvcs=false -ldflags="-s -w" .
./automa --version
```

For package and catalog work, the following tests run without Docker or fzf.

```sh
go test . ./internal/catalog ./internal/provider ./internal/source
```

For the full suite, use a POSIX shell on Linux or macOS with the Docker Compose plugin.
The race detector requires a supported Go target, cgo and a C compiler.
Run the shell tests against the binary you just built.
Clear `AUTOMA_ROOT` inside the subshell so the Compose checks use their temporary projects.

```sh
docker compose version
go test -race -count=1 ./...
./tests/packages.sh
(unset AUTOMA_ROOT && ./tests/cli.sh)
```

The shell tests use a simulated package manager and temporary Compose projects.
They don't install software or start containers.
See [CI](.github/workflows/ci.yml) for the platform matrix and read-only APT checks.

## Build the release archives

On macOS or Linux, use Bash, Go, zip, unzip, shasum and jq.
Run these commands from the repository root with a new output directory.

```sh
out=$(mktemp -d)/dist
./scripts/package.sh "$out"
./tests/distribution.sh "$out/assets"
```

The script reads `VERSION` and builds six ZIPs without cgo. The test checks the Scoop manifest
and runs the installer against the local archives in a temporary home directory.

For a release, copy `$out/automa.rb` to `Formula/automa.rb` and review the URLs and checksums.
Attach the files in `$out/assets` from that same build to the matching `v<VERSION>` release.
Mark it as Latest so the installer and Scoop links resolve to the new version.
Keep the previous formula in place between releases.

## Where to make a change

| Task | Start here |
| --- | --- |
| Add a package mapping | [Portable IDs](portable.go) and [mapping tests](portable_test.go) |
| Read a manager's metadata or inventory | [Native managers](internal/provider) or [public catalogs](internal/source) |
| Change indexing and offline search | [SQLite catalog](internal/catalog) |
| Resolve a list or explain a difference | [List resolution](profile.go) and [comparison](diff.go) |
| Change service discovery or deployment | [Compose projects](internal/project) |

Verify each portable ID against the upstream catalog. Keep at most one ID per source in a group.
Different release channels or builds may need separate choices.
Include the source links and the operating systems you tested in your pull request.

Keep native commands as argument arrays. Test failures as well as success, including the exit code and whether a failed operation leaves partial output.
For Compose changes, check active profiles and project isolation.
automa clears inherited `COMPOSE_FILE`, `COMPOSE_PROJECT_NAME` and `COMPOSE_ENV_FILES` when it runs a project.

Format changed Go files with `gofmt`. Use a short imperative commit subject such as `test: cover a missing package source`.
