# HXE

[![License](https://img.shields.io/badge/License-GPLv3+-green.svg)](LICENSE)

HXE (Host eXecution Engine) is a process manager for long running services and short lived tasks on a host.

It's inspired by [Supervisord](http://supervisord.org/), [PM2](https://pm2.keymetrics.io/),
[Pueue](https://crates.io/crates/pueue) and [systemd](https://systemd.io/). The server embeds
[NATS](https://nats.io/) for messaging and keeps program definitions in SQLite with [GORM](https://gorm.io/).
Programs are defined in HCL files and managed with the `hxe` CLI.

This is an early version and is being reworked. Right now the server stores and serves program
definitions; running the processes is not done yet (see TODO).

## Requirements

* [Go](https://go.dev/doc/install) 1.23 or later
* A C compiler, for [go-sqlite3](https://github.com/mattn/go-sqlite3)

## Build

```bash
git clone https://github.com/rangertaha/hxe.git
cd hxe
go build -o bin/hxe ./cmd/hxe
```

## Usage

Start the server

```bash
hxe server
hxe server --config /path/to/agent.hcl
```

Add programs from an HCL file, then list them

```bash
hxe program create examples/configs/programs.hcl
hxe program list
```

Program commands (`program` can be shortened to `p` or `prog`)

```bash
hxe program list                     # all programs and their status
hxe program get <id>                 # one program
hxe program create <file.hcl>        # add the programs in a file
hxe program update <file.hcl>        # update them
hxe program delete <id>
```

Use `--debug` on any command for debug logs.

## Configuration

On first run the server writes a default config and database to your user config directory
(`~/.config/hxe/agent.hcl` and `agent.db` on Linux). The server listens on port 3143.

```hcl
server "hxe" {
  host = "0.0.0.0"
  port = 3143
}

service "programs" {
  directory = "programs"
}
```

The CLI reads `client.hcl` from the same directory. Each `client` block is a profile, picked with `--profile`

```hcl
client "default" {
  ipc  = true
  host = "0.0.0.0"
  port = 3143
}
```

A program looks like this

```hcl
program "web-server" {
  description = "Nginx web server"
  exec        = "nginx -g 'daemon off;'"
  pwd         = "/var/www"
  user        = "www-data"
  group       = "www-data"
  autostart   = true
  enabled     = true
  retries     = 3
}
```

`args`, `env`, `preExec` and `postExec` are also supported. There are more examples in
[examples/configs](examples/configs) and sample scripts in several languages under [examples](examples).

## Development

```bash
go test ./...
```

## TODO

* Move the `start`, `stop`, `restart`, `reload`, `enable` and `disable` commands to the new NATS client (`cmd/hxe` doesn't build until this is done)
* Run and supervise the processes (the `start`, `stop` and `restart` endpoints only set `autostart` for now)
* Program logs (`tail`) and shell
* Desktop and terminal UI
* Metrics in a time series database (InfluxDB)

## License

[GPL v3.0 or later](LICENSE)
