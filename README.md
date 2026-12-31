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
  <a href="#install">Install</a> ·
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

## Install

Choose one method. The binaries include SQLite and run without Go.

### Homebrew on macOS and Linux

```sh
brew tap m1ngsama/automa https://github.com/m1ngsama/automa.git
brew install m1ngsama/automa/automa
```

Use the full name to select this project. To upgrade, run `brew upgrade m1ngsama/automa/automa`.

### Scoop on Windows

```powershell
scoop install https://github.com/m1ngsama/automa/releases/latest/download/automa.json
```

To upgrade, run `scoop update automa`.

### macOS and Linux without Homebrew

The [installer](scripts/install.sh.in) needs curl, unzip and either sha256sum or shasum.
It selects your architecture, verifies the ZIP and installs to `~/.local/bin/automa` without sudo.

```sh
installer=$(curl -qfsSL --proto '=https' https://github.com/m1ngsama/automa/releases/latest/download/install.sh) && sh -c "$installer"
```

Follow the printed PATH instructions if needed. The installer leaves existing files in place.
To upgrade, move the old executable aside and run the command again.

### Manual download

Download the [release ZIP and SHA256SUMS](https://github.com/m1ngsama/automa/releases/latest).
Choose `darwin` for macOS, `linux` for Linux or `windows` for Windows.
Choose `arm64` for Apple silicon or other ARM64 machines and `amd64` for x64.
Compare the ZIP's SHA-256 with its entry in `SHA256SUMS` before unpacking it.
Put `automa` or `automa.exe` in a directory on your PATH.

To build from source, follow the [Go build instructions](CONTRIBUTING.md#build-and-test).

## Quick start

Check the version and see which package managers automa found.

```sh
automa --version
automa doctor
```

If `doctor` lists a package source, sync its catalog and search for a tool.

```sh
automa sync
automa search fd
```

No manager detected? Try `automa sync brew` followed by `automa search brew:fd`.
You can browse public catalogs on any system. Installation requires the corresponding local manager.

Pick the command for your machine. Each previews an install without running it.

| Package manager | Preview |
| --- | --- |
| Homebrew | `automa plan brew:fd` |
| APT | `automa plan apt:fd-find` |
| DNF | `automa plan dnf:fd-find` |
| Pacman | `automa plan pacman:fd` |
| WinGet | `automa plan winget:sharkdp.fd` |

Use `install` in place of `plan` when you're ready.
See the [package guide](docs/packages.md) for casks, Flatpak, updates, removals and JSON output.

For an interactive menu, install [fzf 0.74 or later](https://github.com/junegunn/fzf#installation)
and run `automa`. Direct commands work without fzf except for `export --pick`.

## Move your tools

On the original machine, export a list to a new file. Add `--pick` to choose a subset with Tab and Enter.

```sh
automa export --portable > tools.txt
```

Review `tools.txt` before sharing it. The list contains package IDs, which can reveal what you use.
It doesn't copy app data, settings or installed versions.
For Windows PowerShell 5.1, [preserve UTF-8 when saving the list](docs/packages.md#windows-file-encoding).

Copy the file to the new machine and compare it with the local installation.

```sh
automa sync
automa diff tools.txt
```

| Result | What to do |
| --- | --- |
| `installed` | Nothing. An installed package satisfies this line. |
| `missing` | Review the proposed package before installing it. |
| `unavailable` | Check the manager, sync the source or add a local alternative. |
| `ambiguous` | Replace the short name with a specific `source:id`. |

When every line resolves, preview the plan. Run `apply` to confirm and install the missing packages.

```sh
automa plan --file tools.txt
automa apply tools.txt
```

Run the same list again to skip satisfied lines. Extra packages stay installed.
If some lines need attention, you can [install only the resolved subset](docs/packages.md#install-only-the-resolved-subset).

## Run a Compose project

Set `AUTOMA_ROOT` to the parent directory of your [trusted Compose projects](https://docs.docker.com/compose/trust-model/).
For example, run `export AUTOMA_ROOT="$HOME/projects"` in a POSIX shell or `$env:AUTOMA_ROOT = "$HOME/projects"` in PowerShell.
If you leave it unset, automa looks next to the executable.
Save this example as `blog/compose.yaml` under the parent directory.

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
automa list
automa services nginx
automa check
```

Run `docker info` to check the engine. When it's running, `automa deploy blog` validates the project and runs `docker compose up --wait`.
Open [localhost:8080](http://localhost:8080), then inspect or stop the project.

```sh
automa status blog
automa blog logs --tail 50
automa blog stop
```

`services` searches configured projects, service names and images in active profiles.
Use `status` to see running containers. The service picker acts on the whole project.
Pass other Compose arguments directly after the project name.
For a project named after a command, use the explicit form, such as `automa compose list ps`.

## Coming from v1.0.0

The Go CLI starts at 0.0.1. It replaces the Bash installer and bundled templates.
Install it separately. Switching branches in the old checkout can remove tracked Compose files.
Back up each project's configuration, secrets and data. Keep the project directory names and volume mappings.

Point `AUTOMA_ROOT` at the existing parent directory and run `automa list` and `automa check` before deploying.
The new `update` command upgrades a local software package.
For a Compose project, use `automa compose blog pull` followed by `automa deploy blog`.

[Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Brand assets](.github/brand) · [MIT license](LICENSE)
