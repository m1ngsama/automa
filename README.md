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

## Install

### macOS and Linux

```sh
curl -fsSL https://github.com/m1ngsama/automa/releases/latest/download/install.sh | sh
```

The [installer](scripts/install.sh.in) downloads the latest ZIP for your machine, verifies its SHA-256
and installs `automa` in `~/.local/bin`. You need curl, unzip and either sha256sum or shasum.
Follow the printed PATH instructions if needed, then run `automa doctor`. You can install without sudo or Go.

In Bash or Zsh scripts, run `set -o pipefail` first so the pipeline reports download failures.

Starting with v0.1.0, run `automa self-update --check` to check GitHub for a newer release.
Run `automa self-update` to download it, verify the ZIP's SHA-256 against GitHub's release metadata
and replace `~/.local/bin/automa` after confirmation.
If you're upgrading from v0.0.1, move the old executable aside and run the installer again.

### Scoop on Windows

```powershell
scoop install https://github.com/m1ngsama/automa/releases/latest/download/automa.json
```

To upgrade, run `scoop update automa`.

### Homebrew on macOS and Linux

```sh
brew tap m1ngsama/automa https://github.com/m1ngsama/automa.git
brew install m1ngsama/automa/automa
```

Use the full name to select this project. To upgrade, run `brew upgrade m1ngsama/automa/automa`.

### Manual download

Download the [release ZIP and SHA256SUMS](https://github.com/m1ngsama/automa/releases/latest).
Choose `darwin` for macOS, `linux` for Linux or `windows` for Windows.
Choose `arm64` for Apple silicon or other ARM64 machines and `amd64` for x64.
Compare the ZIP's SHA-256 with its entry in `SHA256SUMS` before unpacking it.
Put `automa` or `automa.exe` in a directory on your PATH.

To build from source, follow the [Go build instructions](CONTRIBUTING.md#build-and-test).

## Quick start

Search works offline after a sync. You can use the CLI without an account or an AI service.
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
| Scoop | `automa plan scoop:main/fd` |

Use `install` in place of `plan` when you're ready.
See the [package guide](docs/packages.md) for casks, Flatpak, updates, removals and JSON output.

For an interactive menu, install [fzf 0.74 or later](https://github.com/junegunn/fzf#installation)
and run `automa`. Direct commands work without fzf except for `export --pick`.

## Move your tools

The `fd` file finder has different names across package managers. One line can cover macOS, Linux and Windows.

```text
brew:fd | apt:fd-find | winget:sharkdp.fd | scoop:main/fd
```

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

When every line resolves, preview the native commands. Run `apply` to confirm and install the missing packages.

```sh
automa plan --file tools.txt
automa apply tools.txt
```

Run the same list again to skip satisfied lines. Extra packages stay installed.
If some lines need attention, you can [install only the resolved subset](docs/packages.md#install-only-the-resolved-subset).

## Run a Compose project

Browse the built-in Nginx, Memcached and NATS templates offline. Search by keyword or use an exact name to see the Compose file.

```sh
automa catalog
automa catalog cache
automa catalog nginx
```

Each template pins an image by digest and binds its port to `127.0.0.1`.
Use `automa --json catalog` for the image, homepage, port and Compose file of each service.

Set `AUTOMA_ROOT` to the parent directory of your [trusted Compose projects](https://docs.docker.com/compose/trust-model/).
For example, run `export AUTOMA_ROOT="$HOME/projects"` in a POSIX shell or `$env:AUTOMA_ROOT = "$HOME/projects"` in PowerShell.
If you leave it unset, automa looks next to the executable.

Create `blog/compose.yaml` from the preview. The command leaves existing directories untouched and starts no containers.
If you already have a Compose project, skip `init` and use your project name in place of `blog`.

```sh
automa init nginx blog
docker compose version
automa list
automa services nginx
automa check
```

Review the file and check the [Compose plugin](https://docs.docker.com/compose/install/) and engine with `docker info`.
Run `automa deploy blog` to validate the project and start it with `docker compose up --wait`.
Open [localhost:8080](http://localhost:8080), then inspect or stop the project.

```sh
automa status blog
automa blog logs --tail 50
automa blog down
```

`services` searches configured projects, service names and images in active profiles.
Use `status` to see running containers. The service picker acts on the whole project.
Pass other Compose arguments directly after the project name.
For a project named after a command, use the explicit form, such as `automa compose list ps`.

[Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Brand assets](.github/brand) · [MIT license](LICENSE)
