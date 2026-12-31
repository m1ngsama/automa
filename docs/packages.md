# Package guide

[Quick start](../README.md#quick-start) · [Portable lists](#portable-lists) · [Scripting](#scripting) · [Troubleshooting](#troubleshooting)

## Choose a source

`automa doctor` shows detected managers, the catalog path and the last sync for each source.
`automa sync` refreshes detected sources. To refresh just one, pass its name.

| Source | Local manager | Catalog |
| --- | --- | --- |
| `brew` | Homebrew on macOS or Linux | [Core formulae](https://formulae.brew.sh/docs/api/) and platform variations |
| `cask` | Homebrew on macOS | [Casks](https://formulae.brew.sh/cask/) and supported platforms |
| `winget` | WinGet on Windows | Community index with IDs, display names and latest versions |
| `scoop` | Scoop on Windows | Manifests in the current user's local [buckets](https://github.com/ScoopInstaller/Scoop/wiki/Buckets) |
| `apt` | APT and dpkg on Linux | Native amd64 or arm64 and architecture-independent packages from `apt-cache dumpavail` |
| `dnf` | DNF and RPM on Linux | Cached repositories accessible to `dnf repoquery` |
| `pacman` | Pacman on Linux | Packages in the local sync databases |
| `flatpak` | Flatpak on Linux | Stable apps on the system-wide Flathub remote |

Refresh APT, DNF and Pacman caches with the distribution's tools before syncing.
Flatpak may contact Flathub on a cache miss. Sync again after a system upgrade.
A failed refresh leaves the previous snapshot for that source available.

Public Homebrew and WinGet catalogs can be searched from other operating systems.
Sync foreign sources explicitly. A result marked `[catalog only]` has no local manager.

```sh
automa sync brew cask winget
automa search firefox
automa info winget:Mozilla.Firefox
```

## Find software

- `automa available` lists cached IDs with a local manager and no known block, including installed packages.
- `automa search brew:git` limits a search to one source.
  Results include up to 30 matches. Exact names and known alternatives can appear before ID prefixes.
  Queries of at least three characters also match parts of IDs and descriptions.
- `automa info brew:git` shows the metadata the source provides and checks the installed version where possible.

A short name can match several native IDs. For example, `gh` also matches `pacman:github-cli`.
Use an exact `source:id` to choose between candidates, such as the MSVC and GNU builds of ripgrep on WinGet.
Search can include other release channels. Portable exports keep Firefox ESR separate from regular Firefox.

## Inspect and change an installation

`installed` and `updates` query local managers directly, even before the first sync.
Omit the source names to query all detected managers. If any query fails, automa withholds incomplete results.
To isolate a problem, query one source at a time.

```sh
automa installed
automa updates
automa --json installed brew cask
```

Managers may contact their repositories. APT may report held packages.
RPM can list multiple installed versions. A Flatpak update can change the commit but keep the same display version.

On Debian, preview each operation on `fd-find` with these commands.

```sh
automa plan apt:fd-find
automa plan update apt:fd-find
automa plan remove apt:fd-find
```

Update and removal previews require an installed package.
To proceed, use `automa install apt:fd-find`, `automa update apt:fd-find` or `automa remove apt:fd-find`.
A plan previews the command. It does not pin a version or resolve dependencies.
Review the native prompt for dependencies, permissions and version changes.
After a successful command, automa checks whether the package is present or absent.

### Manager differences

- APT, DNF and Pacman may need `sudo` or `doas`.
  APT IDs ending in `+` or `-` are excluded because these suffixes can change the requested action.
- For DNF, use DNF 4 with repoquery or [DNF 5.4.3.0 or later](https://github.com/rpm-software-management/dnf5/blob/main/CHANGELOG.md#5430) for the `--` argument separator.
- Pacman supports installation and removal. Run a [full system upgrade](https://wiki.archlinux.org/title/System_maintenance#Partial_upgrades_are_unsupported) to update Arch packages.
- WinGet inventory covers packages associated with the winget source through [WinGet export](https://learn.microsoft.com/en-us/windows/package-manager/winget/export).
  `updates` requires the [Microsoft.WinGet.Client PowerShell module](https://github.com/microsoft/winget-cli/blob/master/src/PowerShell/Help/Microsoft.WinGet.Client/Get-WinGetPackage.md).
  automa fetches the public index over HTTPS without independently verifying the MSIX signature.
  Installation uses the exact ID with the [local client](https://learn.microsoft.com/en-us/windows/package-manager/winget/install).
  Truncated IDs in the client's status output can prevent verification.
- Scoop requires `scoop` and `scoop.ps1` on PATH. Run `scoop update` to refresh your buckets before `automa sync scoop`.
  Include the bucket in every ID, as in `automa plan scoop:main/fd`.
  automa checks the installed app's origin before it updates or removes an app by name.
  Inventory excludes global installs, direct URLs and apps with unknown origins. Update checks use `scoop status --local` and skip held packages.

## Portable lists

`automa export` writes native IDs from all detected managers.
For a subset, specify sources such as `automa export brew cask`.
Add `--portable` before the source names to include [known alternatives](../portable.go), with the original ID first.
Unmapped packages keep their native IDs. Unsupported IDs such as third-party Homebrew taps produce warnings on standard error.

For example, a WinGet export of `Ninja-build.Ninja` includes `apt:ninja-build` for Debian.
Tools with the same name can behave differently. The Python `apt:yq` and the Go `brew:yq` stay in separate groups.

Homebrew formulae, APT, DNF and Pacman use each manager's record of requested packages.
This may include preinstalled software and package groups.
Casks, system-wide Flathub apps, WinGet and Scoop use the installed inventory.
A failed manager query stops the export. Use a new filename because the shell truncates redirected files before starting automa.

You can also write a UTF-8 text file by hand. The limit is 1 MiB. Blank lines and lines starting with `#` are ignored.

```text
# Development tools
git
fzf
brew:fd | apt:fd-find | dnf:fd-find | pacman:fd | winget:sharkdp.fd | scoop:main/fd
```

Each line is one requirement. If any alternative is installed, the line is satisfied.
Otherwise, automa selects the first compatible alternative in the local catalog.
A short name must resolve unambiguously. automa checks cached matches and known aliases.
If neither exists, automa checks installed IDs across local managers.

`apply` reads the file as data. It checks the whole list before installing anything, removes duplicate requests and asks once for confirmation.
It checks again before each installation in case an earlier dependency satisfied the line.
If a command fails, earlier changes remain in place. Fix the problem and rerun the list.
automa won't retry a failed install through a different manager.

### Windows file encoding

[Windows PowerShell 5.1](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_character_encoding#character-encoding-in-windows-powershell)
uses UTF-16LE for output redirection. Use Command Prompt for the redirection to preserve the CLI's UTF-8 output.

```powershell
cmd /c "automa export --portable > tools.txt"
```

[PowerShell 7.4 and later](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_redirection#redirecting-output-from-native-commands)
preserve the bytes from native commands with `>`.

### Install only the resolved subset

When some lines need attention, extract the missing packages that have a clear local match.
This POSIX shell example previews the subset and handles an empty result.

```sh
automa diff --missing tools.txt > missing.txt &&
if [ -s missing.txt ]; then
  automa plan --file missing.txt
fi
```

Check standard error for skipped lines. An empty result can mean that all remaining lines need manual attention.
To install a nonempty subset after review, run `automa apply missing.txt`.
Then check the original list again with `automa diff tools.txt`.

## Scripting

Put `--json` before `doctor`, `available`, `installed`, `updates`, `export`, `search`, `info`, `diff`, `plan`, `catalog`, `list` or `services`.
JSON plans include native argument arrays. Use plain text output from `export` and `diff --missing` for input to `apply`.

`diff` returns 0 when all requirements are satisfied, 2 for differences and 1 for a failed comparison.
Handle both successful comparison outcomes when running with `set -e`.

```sh
result=0
automa --json diff tools.txt > comparison.json || result=$?
case "$result" in
  0) echo "All requirements satisfied" ;;
  2) echo "Review comparison.json" ;;
  *) exit "$result" ;;
esac
```

`diff --missing` returns 0 on a successful comparison, even with skipped lines.
Prefix `install`, `update`, `remove`, `apply` or `self-update` with `--yes` to skip automa's confirmation.
Native prompts, license agreements and privilege checks still apply.

## Troubleshooting

- If the search is empty, check the source and its last sync time with `automa doctor`. Sync the named source explicitly.
- If no local manager is detected, browse a public catalog with `automa sync brew`. Installation still requires an appropriate manager.
- If the cache is unreadable, set `AUTOMA_CACHE_DIR` to a new writable directory, then sync again. This leaves the previous database intact.
