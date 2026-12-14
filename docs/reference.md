# A. Configuration reference

```mermaid
flowchart LR
  agent["agent.hcl"] --> server["hxe server"]
  client["client.hcl"] --> clients["hxe program, tui, mcp, nodes"]
  progs["programs.hcl"] -->|"hxe program create"| server
```

hxe has three kinds of HCL files: `agent.hcl` configures a server, `client.hcl` tells clients
where the server is, and program files define programs. This appendix lists every setting.

## agent.hcl

`hxe server` reads `~/.config/hxe/agent.hcl` (on macOS `~/Library/Application Support/hxe/`),
or the file given with `--config`, and writes a default one there on first run.

| Setting | Default | |
|---------|---------|-|
| `banner` | `false` | print the banner on start |
| `debug` | `false` | debug logs, same as `--debug` |
| `data` | the config file's directory | where `agent.db` and `programs/` go |

`server "hxe" { ... }`

| Setting | Default | |
|---------|---------|-|
| `node` | the host name | name of this server in a cluster: letters, digits, `-` and `_` |
| `host` | `127.0.0.1` | address the NATS port listens on |
| `port` | `3143` | NATS port |
| `metrics` | off (`127.0.0.1:9143` in the default file) | address for Prometheus `/metrics`; `"off"` to disable |
| `username`, `password` | | login clients must use |
| `token` | | token clients must use, instead of a username and password |

`cluster { ... }`, inside `server`, joins other servers. See [Clusters](cluster.md).

| Setting | Default | |
|---------|---------|-|
| `routes` | | other servers' cluster addresses, `nats://host:port` |
| `port` | `6222` | cluster port |
| `host` | `0.0.0.0` | address the cluster port listens on |
| `name` | `hxe` | cluster name, the same on every server |
| `username`, `password` | | login the servers use with each other |

`service "programs" { ... }`

| Setting | Default | |
|---------|---------|-|
| `directory` | `programs` | program logs and run directories, relative to `data` |
| `stop_on_exit` | `false` | stop every program when the server stops |
| `metrics_interval` | `5s` | how often running programs' metrics are published; `"0"` turns it off |

## client.hcl

Clients read `~/.config/hxe/client.hcl`, or the file given with `--config`. Each `client` block
is a profile, picked with `--profile` (default `default`).

| Setting | Default | |
|---------|---------|-|
| `url` | | server URL, `nats://host:port`; overrides `host` and `port` |
| `host` | `127.0.0.1` | server address |
| `port` | `3143` | server port |
| `username`, `password` | | login |
| `token` | | token login |
| `timeout` | 10 seconds | request timeout, e.g. `seconds(5)` |

## Program files

Any number of `program "name" { ... }` blocks. See [Programs](programs.md).

| Setting | Default | |
|---------|---------|-|
| `exec` | | the command, run with `/bin/sh -c`; required |
| `description` | | shown by `hxe program get` |
| `args` | `[]` | arguments added to the command |
| `env` | `{}` | environment variables, added to the server's environment |
| `pwd` | | working directory; relative to the program file |
| `path` | | directories put before the rest of `PATH`, separated by `:` |
| `user`, `group` | | run as this user and group; the server must run as root |
| `preExec` | | command run before each start; if it fails, the program fails |
| `postExec` | | command run after each exit |
| `enabled` | `false` | only enabled programs can be started |
| `autostart` | `false` | start when the server starts |
| `retries` | `0` | restarts after a non-zero exit |

Program names must be unique on a server and can't contain `:`.

## Environment variables

| Variable | |
|----------|-|
| `HXE_THEME` | `hxe tui` theme, same as `--theme` |
| `XDG_CONFIG_HOME` | where the config directory is found, on Linux |
| `HXE_SHIM` | set by the server when it starts a shim; not for use by hand |

## Ports

| Port | Setting | |
|------|---------|-|
| 3143 | `server.port` | NATS: every client |
| 9143 | `server.metrics` | Prometheus `/metrics` |
| 6222 | `cluster.port` | routes between clustered servers |

## Commands

```
hxe server              run the server
hxe program (p, prog)   list, get, create, update, delete, start, stop, restart,
                        logs, send, events, stats
hxe nodes               the servers in a cluster
hxe tui                 terminal UI
hxe mcp                 MCP server for AI agents
hxe --version
```

`hxe <command> --help` shows each command's flags.
