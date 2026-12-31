# automa

Search software across package managers, preview the native command and run local Docker Compose projects. The CLI works without an AI service or an account. Once you sync the catalogs, search works offline.

## Get started

Build from the repository root with [Go](https://go.dev/dl/) 1.26 or later. The executable embeds the version and SQLite. You can copy it to a directory on your PATH.

```sh
go build -trimpath -buildvcs=false -ldflags="-s -w" .
./automa doctor
./automa sync
./automa search ripgrep
./automa plan ripgrep
```

On Windows, run `./automa.exe`. Run `./automa` in a terminal for a searchable menu with [fzf 0.74.0 or later](https://github.com/junegunn/fzf#installation). Type to filter, press Enter to choose, or press Esc to cancel. Direct commands work without fzf.

## Find software for this machine

`doctor` shows the platform, detected tools and sync times. `sync` refreshes each detected source independently. A failed refresh leaves that source's previous snapshot intact. Set `AUTOMA_CACHE_DIR` to override the per-user cache directory. Sync again after a system upgrade.

| Source | Local manager | What gets indexed |
| --- | --- | --- |
| `brew` | Homebrew on macOS or Linux | [Core formulae](https://formulae.brew.sh/docs/api/) and platform variations |
| `cask` | Homebrew on macOS | [Casks](https://formulae.brew.sh/cask/) and supported platforms |
| `winget` | WinGet on Windows | IDs, display names and latest versions in the community index |
| `apt` | APT and dpkg on Linux | Native amd64 or arm64 and architecture-independent packages from `apt-cache dumpavail` |
| `dnf` | DNF and RPM on Linux | Cached repositories accessible to `dnf repoquery` |
| `pacman` | Pacman on Linux | Packages in the local sync databases |
| `flatpak` | Flatpak on Linux | Stable apps on the system-wide Flathub remote |

APT, DNF and Pacman need populated repository caches. Refresh them with the distribution's usual tools. Flatpak may contact Flathub on a cache miss. You can also browse public catalogs on a different OS with `./automa sync brew cask winget`. Entries marked `[catalog only]` have no local manager.

```sh
./automa available
./automa search firefox
./automa search brew:git
./automa info winget:Mozilla.Firefox
```

- `available` lists every cached ID with a local manager and no known block. It includes installed packages. The native manager decides whether dependencies, architecture and permissions allow installation.
- `search` returns up to 30 matches, with package ID prefixes first. Queries of three or more characters also match substrings in IDs and descriptions.
- `info` shows the version, description, homepage and license when the source provides them. It queries the local manager for installation status where possible.

Use `source:id` to select an exact package. Short names match native IDs. The names `fd`, `firefox`, `fzf`, `git`, `jq` and `ripgrep` also match a small set of known alternatives across sources. For installation, automa excludes foreign managers and known incompatibilities. If several choices remain, specify an exact ID.

## Inspect installed software

```sh
./automa installed
./automa updates
./automa --json installed brew cask
./automa --json updates apt
```

Both commands query local managers directly, even before the first sync. Omit the source names to check all detected managers. If any manager fails, the command reports an error and withholds incomplete results. To check just one manager, pass its source name.

`updates` lists what the managers report. APT may include held packages. RPM can have several installed versions of one package. Flatpak may report a new commit with the same display version. Check the native prompt before making changes.

On Windows, `installed` uses [WinGet export](https://learn.microsoft.com/en-us/windows/package-manager/winget/export) and covers packages associated with the winget source. `updates` needs the [Microsoft.WinGet.Client PowerShell module](https://github.com/microsoft/winget-cli/blob/master/src/PowerShell/Help/Microsoft.WinGet.Client/Get-WinGetPackage.md) to read structured update information. Managers may contact their repositories. Neither command upgrades packages.

## Set up another machine

Save a list such as the following in `tools.txt`. Use one package per line. Where the name varies across systems, list exact alternatives in order of preference.

```text
# Command-line tools
git
fzf
brew:fd | apt:fd-find | dnf:fd-find | pacman:fd | winget:sharkdp.fd
brew:ripgrep | apt:ripgrep | dnf:ripgrep | pacman:ripgrep | winget:BurntSushi.ripgrep.MSVC
```

```sh
./automa sync
./automa plan --file tools.txt
./automa --json plan --file tools.txt
./automa apply tools.txt
```

A line is satisfied if any matching alternative is installed. Otherwise automa selects the first compatible alternative in the local catalog. A short name must resolve unambiguously for installation. Blank lines and lines beginning with `#` are ignored. The file contains package IDs only and is never run as a script.

`apply` builds a fresh plan, checks the whole list and asks once before installing missing packages. It removes duplicate requests and checks again before each install in case a dependency satisfied another line. It stops on failure without trying a different source or rolling back earlier changes. Fix the problem and rerun the same list. Native managers can still change dependencies and ask for confirmation.

## Make a change

For example, on Debian with a current APT cache, preview the command before installing a package.

```sh
./automa plan apt:fd-find
./automa install apt:fd-find
./automa plan update apt:fd-find
./automa update apt:fd-find
./automa plan remove apt:fd-find
./automa remove apt:fd-find
```

`plan` shows the command and installed version. It does not resolve dependencies or pin the version shown in the catalog. The manager may make additional changes. Review its prompts. After a successful command, automa checks whether the package is present or absent and reports the installed version when applicable.

- APT, DNF and Pacman may need `sudo` or `doas`. APT IDs ending in `+` or `-` are excluded because these suffixes can change the requested action.
- For DNF, use DNF 4 with repoquery or [DNF 5.4.3.0 or later](https://github.com/rpm-software-management/dnf5/blob/main/CHANGELOG.md#5430) for the `--` argument separator.
- Pacman supports installation and removal. Use a [full system upgrade](https://wiki.archlinux.org/title/System_maintenance#Partial_upgrades_are_unsupported) to update installed packages.
- Public metadata comes over HTTPS. automa reads the WinGet index without independently verifying its MSIX signature. It passes an exact ID to the [local WinGet client](https://learn.microsoft.com/en-us/windows/package-manager/winget/install) for installation. If WinGet truncates the ID in its status output, automa may be unable to verify the result.

For scripts, prefix `doctor`, `available`, `installed`, `updates`, `search`, `info`, `plan`, `list` or `services` with `--json`. The plan includes an argument array. Prefix `install`, `update`, `remove` or `apply` with `--yes` to skip automa's confirmation. Native prompts, license agreements and privilege checks still apply.

## Run a service

Install [Docker Compose](https://docs.docker.com/compose/install/). Put each trusted project in a directory next to the executable, or set `AUTOMA_ROOT` to the parent directory of your projects. The repository ships without service templates. For example, save this as `blog/compose.yaml`.

```yaml
services:
  web:
    image: nginx:alpine
    ports:
      - "127.0.0.1:8080:80"
```

```sh
./automa list
./automa services nginx
./automa check
./automa deploy blog
./automa status blog
./automa blog logs --tail 50
./automa blog stop
```

`services` searches trusted projects by project name, service name or image. It shows services enabled by the selected Compose profiles. Use `status` to check running containers. The fzf service picker opens the actions for the entire project.

`check` asks Compose for active services in every project. It fails on an empty root, an invalid configuration or a project with no active services. `deploy` checks one project and runs `docker compose up --wait`. The example serves [localhost:8080](http://localhost:8080) until you stop it.

Pass Compose arguments directly after a project name. Use `./automa compose <project> <args...>` for names that conflict with commands. automa runs Compose in that directory and clears inherited `COMPOSE_FILE`, `COMPOSE_PROJECT_NAME` and `COMPOSE_ENV_FILES`. Set project-specific options in the project's `.env` or pass them explicitly.

[Review projects before running them](https://docs.docker.com/compose/trust-model/). Valid configuration can still mount host files or run privileged containers. Keep credentials, private host details, data and backups out of Git.

## Verify a build

After building, run `go test ./...`, `go vet ./...` and `./tests/cli.sh`. The full suite needs a POSIX shell and the Docker Compose plugin. It uses temporary projects and a simulated package manager without starting containers or changing installed packages.

[Changelog](CHANGELOG.md) · [MIT license](LICENSE)
