# Changelog

All notable changes to this project are documented in this file. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- End to end tests that run the real binary, `make e2e`.

### Changed

- Breaking: Go 1.27 or later is needed to build, the NATS server needs it.
- Updated the dependencies, with NATS server 2.15.4.

## [0.2.0] - 2026-12-14

### Changed

- Breaking: the server and the default client profile use `127.0.0.1` instead of `0.0.0.0`.
  Set `host` in `agent.hcl` to reach the server from other machines.
- Breaking: a relative `pwd` in a program file is relative to the file, and the server rejects
  a relative `pwd` sent directly.
- Breaking: the server's NATS subjects start with its node name, `hxe.<node>.program.*`, for
  requests as well as streams, so 0.1 clients can't talk to a 0.2 server.
- Breaking: program names can't contain `:`, which separates the node in `node:name`.
- Breaking: Go 1.26 or later is needed to build. SQLite is now pure Go
  ([ncruces/go-sqlite3](https://github.com/ncruces/go-sqlite3)), so cgo and a C compiler are no
  longer needed.
- Each program runs under its own supervisor process (a shim), so programs keep running when the
  server stops or crashes. The server reattaches to them when it starts.
- Program names are unique. `create` returns an error for a name that exists.
- Logs go to stderr at info level, without color codes when stderr isn't a terminal.
- Default config files are created with mode 0600.
- The version is set at build time (`make build`, GoReleaser) instead of by editing
  `internal/version.go`.

### Added

- `hxe program logs` (`-f` to follow), `send` (stdin), `events` and `stats`.
- `hxe tui`, an htop-like terminal UI: a program table with CPU sparklines, a live stats view for
  one program (`space`), a logs pane that slides in from the right (`l`), start, stop, restart,
  delete and stdin controls, and vim-style keys (`h`/`j`/`k`/`l`, `esc` to go back). In a cluster
  a servers pane lists an overview and each server. Color themes follow Neovim colorschemes
  (tokyonight, catppuccin, gruvbox, kanagawa, rose-pine, nord, onedark), chosen with `t`,
  `--theme` or `HXE_THEME`.
- `hxe mcp`, an MCP server with the same operations as `hxe program`.
- CPU, memory, uptime, restarts and output size per program, published every
  `metrics_interval`, and a Prometheus `/metrics` endpoint (`server.metrics`).
- `retries`, `preExec` and `postExec` are run by the shim. Output is kept in memory and appended
  to `programs/logs/<name>.log`.
- NATS authentication with `username`/`password` or `token`.
- Cluster mode: a `cluster` block joins servers with NATS routes. `hxe nodes`, `list --all`,
  `--node` and `node:name` refs manage programs on any of them, and so do the MCP tools.
- `data` in `agent.hcl` sets where the database and program data are kept.
- `.deb` and `.rpm` packages with a systemd service, and a Docker image on Docker Hub.
- The docs are a book: install, quick start, programs, CLI, TUI, running in production,
  security, monitoring, clusters, MCP, the NATS API and internals, with diagrams and recorded
  sessions. `make media` records the screenshots and videos from scripts in `docs/media`.
- CI, CodeQL, Dependabot, and GoReleaser releases with checksums, SBOMs and signed build
  provenance.

### Fixed

- `start`, `stop` and `restart` only changed `autostart`. They now run and stop the process.
- A failed server start panicked instead of returning its error, and left the database and NATS
  server open.
- Errors and warnings were never logged unless `--debug` was given.
- Importing the config package created `test.db` in the working directory.
- `--timeout` was read as a bool, and client flags reset the profile's host and port.
- `path` in a program was accepted but did nothing. It's now searched before the rest of `PATH`.

### Removed

- The Echo REST API, JWT login and the desktop app, which the NATS server replaced. The docs that
  described them are rewritten.

## [0.1.0] - 2025-06-20

### Added

- Initial project structure
- Basic program management functionality
- Database models and migrations
- API server foundation

[Unreleased]: https://github.com/rangertaha/hxe/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/rangertaha/hxe/compare/7262d73...v0.2.0
