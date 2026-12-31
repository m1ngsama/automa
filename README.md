<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/brand/automa-dark.webp">
    <img src=".github/brand/automa.webp" width="620" alt="automa">
  </picture>
</h1>

<p align="center">
  <strong>Take your tools from one machine to the next.</strong><br>
  Manage packages and Docker Compose projects on macOS, Linux and Windows.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#move-your-tools">Move your tools</a> ·
  <a href="#run-a-compose-project">Compose</a> ·
  <a href="docs/packages.md">Package guide</a> ·
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

The `fd` file finder has different names in Homebrew, APT and WinGet. One line in an automa list covers all three.

```text
brew:fd | apt:fd-find | winget:sharkdp.fd
```

automa checks what's installed, previews the native command and asks before installing missing tools.
Search works offline after a sync. You can use the CLI without an account or an AI service.

> Using [v1.0.0](https://github.com/m1ngsama/automa/tree/v1.0.0)? Keep the old checkout intact.
> [Read the migration notes](#coming-from-v100) before switching.

## Quick start

Build from the directory containing `go.mod` with [Go 1.26 or later](https://go.dev/dl/).
On Windows, use `.\automa.exe` in place of `./automa`.

```sh
go build -trimpath -buildvcs=false -ldflags="-s -w" .
./automa doctor
```

The binary includes SQLite. You can copy it to a directory on your PATH.
If `doctor` lists a package source, sync its catalog and search for a tool.

```sh
./automa sync
./automa search fd
```

No manager detected? Try `./automa sync brew` followed by `./automa search brew:fd`.
You can browse public catalogs on any system. Installation requires the corresponding local manager.

Pick the command for your machine. Each previews an install without running it.

| Package manager | Preview |
| --- | --- |
| Homebrew | `./automa plan brew:fd` |
| APT | `./automa plan apt:fd-find` |
| DNF | `./automa plan dnf:fd-find` |
| Pacman | `./automa plan pacman:fd` |
| WinGet | `.\automa.exe plan winget:sharkdp.fd` |

Use `install` in place of `plan` when you're ready.
See the [package guide](docs/packages.md) for casks, Flatpak, updates, removals and JSON output.

For an interactive menu, install [fzf 0.74 or later](https://github.com/junegunn/fzf#installation)
and run `./automa`. Direct commands work without fzf except for `export --pick`.

## Move your tools

On the original machine, export a list to a new file. Add `--pick` to choose a subset with Tab and Enter.

```sh
./automa export --portable > tools.txt
```

Review `tools.txt` before sharing it. The list contains package IDs, which can reveal what you use.
It doesn't copy app data, settings or installed versions.
For Windows PowerShell 5.1, [preserve UTF-8 when saving the list](docs/packages.md#windows-file-encoding).

Copy the file to the new machine and compare it with the local installation.

```sh
./automa sync
./automa diff tools.txt
```

| Result | What to do |
| --- | --- |
| `installed` | Nothing. An installed package satisfies this line. |
| `missing` | Review the proposed package before installing it. |
| `unavailable` | Check the manager, sync the source or add a local alternative. |
| `ambiguous` | Replace the short name with a specific `source:id`. |

When every line resolves, preview the plan. Run `apply` to confirm and install the missing packages.

```sh
./automa plan --file tools.txt
./automa apply tools.txt
```

Run the same list again to skip satisfied lines. Extra packages stay installed.
If some lines need attention, you can [install only the resolved subset](docs/packages.md#install-only-the-resolved-subset).

## Run a Compose project

Put each [trusted Compose project](https://docs.docker.com/compose/trust-model/) in a directory next to the executable,
or set `AUTOMA_ROOT` to the directory containing your projects.
For example, save this as `blog/compose.yaml` under that directory.

```yaml
services:
  web:
    image: nginx:alpine
    ports:
      - "127.0.0.1:8080:80"
```

Check the [Compose plugin](https://docs.docker.com/compose/install/), find the service and validate the files.

```sh
docker compose version
./automa list
./automa services nginx
./automa check
```

Run `docker info` to check the engine. When it's running, `./automa deploy blog` validates the project and runs `docker compose up --wait`.
Open [localhost:8080](http://localhost:8080), then inspect or stop the project.

```sh
./automa status blog
./automa blog logs --tail 50
./automa blog stop
```

`services` searches configured projects, service names and images in active profiles.
Use `status` to see running containers. The service picker acts on the whole project.
Pass other Compose arguments directly after the project name.
For a project named after a command, use the explicit form, such as `./automa compose list ps`.

## Coming from v1.0.0

The Go CLI starts at 0.0.1. It replaces the Bash installer and bundled templates.
Build it in a separate checkout. Switching branches in the old checkout can remove tracked Compose files.
Back up each project's configuration, secrets and data. Keep the project directory names and volume mappings.

Point `AUTOMA_ROOT` at the existing parent directory and run `./automa list` and `./automa check` before deploying.
The new `update` command upgrades a local software package.
For a Compose project, use `./automa compose blog pull` followed by `./automa deploy blog`.

[Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Brand assets](.github/brand) · [MIT license](LICENSE)
