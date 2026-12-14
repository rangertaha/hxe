# Server

```bash
hxe server                          # uses ~/.config/hxe/agent.hcl
hxe server --config /path/agent.hcl
hxe --debug server                  # debug logs
```

On first run `hxe server` writes a default config to your user config directory
(`~/.config/hxe/agent.hcl` on Linux, `~/Library/Application Support/hxe/agent.hcl` on macOS).
The database and program data are kept in the same directory as the config file, so
`--config /srv/hxe/agent.hcl` keeps everything under `/srv/hxe`.

Logs go to stderr, at info level by default.

## agent.hcl

```hcl
banner = true   # print the banner on start
debug  = false  # debug logs, same as --debug

server "hxe" {
  host    = "127.0.0.1"       # address clients connect to
  port    = 3143
  metrics = "127.0.0.1:9143"  # Prometheus /metrics; "off" to disable

  # Optional: clients must log in with a user/password or a token
  # username = "admin"
  # password = "secret"
  # token    = "s3cr3t"
}

service "programs" {
  directory        = "programs" # data dir, relative to the config file
  stop_on_exit     = false      # stop all programs when the server exits
  metrics_interval = "5s"       # how often running programs' metrics are published; "0" turns it off
}
```

The server listens on `127.0.0.1` by default. To manage it from another machine, set `host` to
an address that machine can reach and set a password or token.

## Data

```
agent.hcl
agent.db                  program definitions (SQLite)
programs/logs/<name>.log  each program's stdout and stderr
programs/run/<id>/        state of each program's shim
```

`programs/run/<id>` holds `spec.json` (what the shim runs), `state.json` (its last state),
`output.json` (recent output, saved when it finishes), `shim.log` and the shim's socket. See
[How it works](architecture.md).

## Stopping the server

`Ctrl-C` or `SIGTERM` stops the server. Programs keep running unless `stop_on_exit = true`.
When the server starts again it reattaches to them, with their output and stdin intact.
Programs that finished while it was down show their exit state and last output.
