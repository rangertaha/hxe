# HXE

[![CI](https://github.com/rangertaha/hxe/actions/workflows/release.yml/badge.svg)](https://github.com/rangertaha/hxe/actions/workflows/release.yml)
[![CodeQL](https://github.com/rangertaha/hxe/actions/workflows/codeql.yml/badge.svg)](https://github.com/rangertaha/hxe/actions/workflows/codeql.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://rangertaha.github.io/hxe/coverage.json)](https://github.com/rangertaha/hxe/actions/workflows/release.yml)
[![Release](https://img.shields.io/github/v/release/rangertaha/hxe?sort=semver)](https://github.com/rangertaha/hxe/releases)
[![Docker](https://img.shields.io/docker/v/rangertaha/hxe?sort=semver&label=docker)](https://hub.docker.com/r/rangertaha/hxe)
[![Go Reference](https://pkg.go.dev/badge/github.com/rangertaha/hxe.svg)](https://pkg.go.dev/github.com/rangertaha/hxe)
[![Go Version](https://img.shields.io/github/go-mod/go-version/rangertaha/hxe)](go.mod)
[![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20macos-lightgrey)](#requirements)
[![Docs](https://img.shields.io/badge/docs-rangertaha.github.io%2Fhxe-blue)](https://rangertaha.github.io/hxe/)
[![License](https://img.shields.io/github/license/rangertaha/hxe)](LICENSE)

HXE (Host eXecution Engine) runs and supervises programs on a host, long running services and short
lived tasks. It's inspired by [Supervisord](http://supervisord.org/), [PM2](https://pm2.keymetrics.io/),
[Pueue](https://github.com/Nukesor/pueue) and [systemd](https://systemd.io/).

* Programs defined in HCL files and kept in SQLite
* Start, stop, restart, retries, and preExec/postExec hooks
* Send text to a program's stdin and stream its stdout/stderr
* Programs keep running when the server stops or crashes, and the server reattaches when it's back
* Live CPU, memory and uptime per program, and a Prometheus `/metrics` endpoint
* `hxe tui`, an htop-like terminal UI with live stats, streaming logs, a cluster view and Neovim color themes
* `hxe mcp`, an MCP server so AI agents can manage programs like the CLI does
* Cluster mode: join servers on several machines and manage all their programs from any of them

The server embeds [NATS](https://nats.io/). The CLI, `hxe tui` and `hxe mcp` all talk to it over NATS.

![hxe tui](docs/images/tui.gif)

The [docs](https://rangertaha.github.io/hxe/) are a short book, with recorded sessions of each
use case.

## Requirements

* Linux or macOS. CPU and memory metrics are Linux only.
* [Go](https://go.dev/doc/install) 1.26 or later, to build from source

## Installation

Download a binary, `.deb` or `.rpm` from the [releases](https://github.com/rangertaha/hxe/releases).
The packages install a systemd service

```bash
sudo dpkg -i hxe_*_linux_amd64.deb
sudo systemctl enable --now hxe
```

Run it with Docker

```bash
docker run -d --name hxe -p 127.0.0.1:3143:3143 -v hxe:/var/lib/hxe rangertaha/hxe
docker exec hxe hxe program list
```

Install it with Go

```bash
go install github.com/rangertaha/hxe/cmd/hxe@latest
```

or build it

```bash
git clone https://github.com/rangertaha/hxe.git
cd hxe
make build   # build/hxe
```

## Usage

Start the server, then add the demo programs and start a few

```bash
hxe server &
hxe program create examples/configs/demo.hcl
hxe program start ticker echo flaky
hxe program list
```

Read and follow a program's output, and send it input

```bash
hxe program logs -f ticker
hxe program send echo hello
```

Other program commands (`program` can be shortened to `p` or `prog`). They take an ID or a name.

```bash
hxe program get ticker
hxe program stop ticker
hxe program restart ticker
hxe program update examples/configs/demo.hcl
hxe program delete ticker
hxe program events          # state changes as they happen
hxe program stats           # request counts and latency
```

Open the terminal UI. `j` and `k` move between programs, `space` shows one program's live
stats, `l` slides in its logs and `esc` goes back. `s`, `x` and `r` start, stop and restart it,
`i` sends a line to its stdin, `t` changes the theme and `?` lists the keys.

```bash
hxe tui
hxe tui --theme catppuccin-mocha
```

| One program's stats | Logs pane |
|---|---|
| ![hxe tui showing one program's stats](docs/images/tui-stats.png) | ![hxe tui with the logs pane open](docs/images/tui-logs.png) |

| A cluster | Themes |
|---|---|
| ![hxe tui in a cluster](docs/images/tui-cluster.png) | ![hxe tui themes](docs/images/themes.gif) |

Join servers on several machines into a cluster (see [Clusters](https://rangertaha.github.io/hxe/cluster.html)),
then manage any of them from one

```bash
hxe nodes
hxe program list --all
hxe program start web-2:api
```

Let an AI agent manage programs over MCP, for example with Claude Code

```bash
claude mcp add hxe -- hxe mcp
```

Use `--debug` on any command for debug logs.

## Configuration

On first run the server writes `agent.hcl` to your user config directory (`~/.config/hxe` on Linux).
The database and program data are kept next to it.

```hcl
server "hxe" {
  host    = "127.0.0.1"
  port    = 3143
  metrics = "127.0.0.1:9143"  # Prometheus /metrics, "off" to disable
}

service "programs" {
  stop_on_exit     = false  # programs keep running when the server exits
  metrics_interval = "5s"
}
```

A program looks like this

```hcl
program "web" {
  description = "Static file server"
  exec        = "python3 -m http.server"
  args        = ["8080"]
  pwd         = "/srv/www"
  env         = { PYTHONUNBUFFERED = "1" }
  enabled     = true
  autostart   = true
  retries     = 3
}
```

`user`, `group`, `preExec` and `postExec` are also supported. See the
[docs](https://rangertaha.github.io/hxe/) for every option, the client config, metrics and how it works.
There are more examples in [examples](examples).

## Development

```bash
make check   # lint, race tests, coverage and govulncheck, like CI
```

## TODO

* Restart policies with backoff, start limits and success exit codes
* Dependencies between programs, groups and instances
* Health checks and readiness
* Load and reload program files from `/etc/hxe`
* Log rotation, and forwarding to syslog and journald
* Schedules and run history
* TLS

See the [issues](https://github.com/rangertaha/hxe/issues) and [milestones](https://github.com/rangertaha/hxe/milestones) for details.

## License

[GPL v3.0 or later](LICENSE)
