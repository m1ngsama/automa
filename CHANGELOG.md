# Changelog

## 0.0.1 - 2026-12-31

### Changed

- Versioning restarts at 0.0.1. The [v1.0.0 tag](https://github.com/m1ngsama/automa/tree/v1.0.0) preserves the previous CLI and its seven templates.
- Set `AUTOMA_ROOT` to the directory containing your Compose projects. Without it, automa looks next to the executable. Use `automa status <project>` for each project.
- Use `automa compose <project> <args...>` when the project name matches a command.

### Removed

- The old installer, bundled projects and configuration wizard are gone. Save your Compose files and settings before switching. Keep directory names unchanged so Compose can find existing volumes.

### Added

- Install with Homebrew, Scoop or the macOS and Linux installer. Release ZIPs cover macOS, Linux and Windows on x64 and ARM64.
- Export a package list with `automa export`. Add `--portable` for known cross-platform alternatives or `--pick` to select packages with fzf.
- Check each requirement with `automa diff tools.txt`. Use `--missing` to write a list of packages that the target machine can resolve.
- Preview a portable package list with `automa plan --file tools.txt`. Run `automa apply tools.txt` to install only missing packages.
- List installed software and available updates directly from local managers with `automa installed` and `automa updates`.
- Find active services across trusted projects by name or image with `automa services`. The menu opens the selected service’s project.
- Detect package managers, sync catalogs, search offline and list local installation candidates with `automa available`.
- Preview package commands before installing, updating or removing software. Use `--json` with read commands to integrate with other tools.
- Search projects and software in the fzf menu. Validate projects with `automa check`, start one with `automa deploy <project>` or pass arguments directly to Compose.
