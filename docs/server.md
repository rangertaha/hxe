# 7. Server configuration

```mermaid
flowchart LR
  conf["agent.hcl"] --> server["hxe server"]
  server --> db[("agent.db<br/>definitions")]
  server --> run["programs/run/&lt;id&gt;/<br/>shim state, socket"]
  server --> logs["programs/logs/&lt;name&gt;.log"]
  server -->|"port 3143"| nats["NATS clients"]
  server -->|"port 9143"| metrics["/metrics"]
```

```bash
hxe server                          # uses ~/.config/hxe/agent.hcl
hxe server --config /path/agent.hcl
hxe --debug server                  # debug logs
```

On first run `hxe server` writes a default config to your user config directory
(`~/.config/hxe/agent.hcl` on Linux, `~/Library/Application Support/hxe/agent.hcl` on macOS).
The database and program data are kept in the same directory as the config file, so
`--config /srv/hxe/agent.hcl` keeps everything under `/srv/hxe`. Set `data` to keep them
somewhere else.

Logs go to stderr, at info level by default.

## agent.hcl

```hcl
banner = true   # print the banner on start
debug  = false  # debug logs, same as --debug
data   = ""     # database and program data; default is the config file's directory

server "hxe" {
  node    = "web-1"           # name in a cluster; default: the host name
  host    = "127.0.0.1"       # address clients connect to
  port    = 3143
  metrics = "127.0.0.1:9143"  # Prometheus /metrics; "off" to disable

  # Optional: clients must log in with a user/password or a token
  # username = "admin"
  # password = "secret"
  # token    = "s3cr3t"

  # Optional: join other hxe servers, see Cluster
  # cluster {
  #   port   = 6222
  #   routes = ["nats://10.0.0.2:6222"]
  # }
}

service "programs" {
  directory        = "programs" # relative to data
  stop_on_exit     = false      # stop all programs when the server exits
  metrics_interval = "5s"       # how often running programs' metrics are published; "0" turns it off
}
```

The server listens on `127.0.0.1` by default. To manage it from another machine, set `host` to
an address that machine can reach and set a password or token.

## Data

```
agent.db                  program definitions (SQLite)
programs/logs/<name>.log  each program's stdout and stderr
programs/run/<id>/        state of each program's shim
```

`programs/run/<id>` holds `spec.json` (what the shim runs), `state.json` (its last state),
`output.json` (recent output, saved when it finishes), `shim.log` and the shim's socket. See
[The shim](shim.md).

## Where to next

* [Running as a service](service.md) sets the server up under systemd or Docker.
* [Security](security.md) covers logins and what to expose.
* [Configuration reference](reference.md) lists every setting in one place.
