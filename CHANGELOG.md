# Changelog

## Unreleased

### Changed

- The CLI now uses `automa <project> <compose arguments>`. Replace `automa deploy blog` with `automa blog up --wait` and `automa status` with `automa blog ps` for each project.
- Versioning restarts at 0.0.1 for the new CLI. The [v1.0.0 tag](https://github.com/m1ngsama/automa/tree/v1.0.0) preserves the previous CLI and its seven templates.

### Removed

- The installer, bundled projects, and configuration wizard are gone. Save your Compose files and local settings before switching. Keep each project's directory name so Compose can find its existing volumes.

### Added

- Run `automa check` to validate all projects without starting containers.
- Run `automa` in a terminal to search projects and actions with fzf.
