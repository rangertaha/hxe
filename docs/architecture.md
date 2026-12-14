# 15. Architecture overview

```mermaid
flowchart TB
  subgraph clients["clients"]
    cli["hxe program / hxe nodes"]
    tui["hxe tui"]
    mcp["hxe mcp"]
    own["your code"]
  end
  subgraph server["hxe server (one process)"]
    nats["embedded NATS server<br/>port 3143"]
    svc["programs service<br/>(NATS micro)"]
    store[("SQLite<br/>agent.db")]
    runner["runner"]
    prom["/metrics<br/>port 9143"]
    nats --- svc
    svc --- store
    svc --- runner
    svc --- prom
  end
  clients -->|"requests, subscriptions"| nats
  runner -->|"unix socket"| shim1["shim"] --> p1["program"]
  runner -->|"unix socket"| shim2["shim"] --> p2["program"]
  nats <-.->|"routes, port 6222"| peers["other hxe servers"]
```

hxe is one Go binary. Run as `hxe server` it is the server; run as `hxe program`, `hxe tui` or
`hxe mcp` it is a client; and started by the server with `HXE_SHIM` set, it is a shim. This
chapter shows how those pieces fit. [The shim](shim.md) goes into the shim in detail.

## The server

The server is a single process with four parts:

* An embedded [NATS](https://nats.io/) server. It is the only way in: every client, including the
  CLI, talks NATS to it. In a cluster it also routes to the other servers.
* The programs service, a [NATS micro](https://pkg.go.dev/github.com/nats-io/nats.go/micro)
  service. It answers the `hxe.<node>.program.*` requests (see [The NATS API](api.md)) and
  publishes output, metrics and state changes.
* The store, a SQLite database with the program definitions, accessed through GORM with a
  SQLite driver that doesn't need cgo, so the binary builds without a C compiler.
* The runner, which starts a shim for each program and follows it: state, output and metrics come
  in from the shim and go out on NATS.

It also serves Prometheus metrics over HTTP. See [Monitoring](metrics.md).

## A request, end to end

```mermaid
sequenceDiagram
  participant C as hxe program start web
  participant N as NATS
  participant S as programs service
  participant D as SQLite
  participant R as runner
  participant H as shim
  C->>N: request hxe.web-1.program.start {"program":{"name":"web"}}
  N->>S: deliver
  S->>D: load "web"
  S->>R: start
  R->>H: launch hxe (HXE_SHIM=programs/run/1, new session)
  H->>H: preExec, start program
  H-->>R: state running, pid
  R-->>S: running
  S-->>N: reply {status 200, programs: [web]}
  N-->>C: reply
  S--)N: publish hxe.web-1.program.1.events
```

The client finds the subject from the node it's connected to: each hxe server's NATS server
name is its node name, and the client library reports it on connect.

## Where state lives

```mermaid
flowchart LR
  def["definitions<br/>(exec, env, retries, ...)"] --> db[("agent.db")]
  run["runtime state<br/>(pid, state, restarts)"] --> state["programs/run/&lt;id&gt;/state.json"]
  out["recent output"] --> mem["shim memory<br/>1000 lines"]
  out --> outjson["output.json<br/>when the shim ends"]
  out --> log["programs/logs/&lt;name&gt;.log"]
```

Definitions are in the database. Everything about a running program belongs to its shim, which
writes it to files in the program's run directory. The server keeps a copy in memory, built
from the shims, and answers `list` and `get` from it without asking the shims. That split is
what lets a server restart without disturbing programs: nothing a program needs lives only in
the server.

## Streams

Output, metrics and state changes all flow the same way: program to shim, shim to server over
the unix socket, server to NATS subjects. Shims push status and metrics only while the server is
subscribed, and output is batched, so a busy program costs one NATS message per batch rather
than per line. Clients subscribe to the subjects they need: the TUI to every program's metrics
and events and one program's output, `logs -f` to one program's output.

## Clusters

Servers join with NATS routes, so a message published on one server reaches subscribers on all
of them. Each server registers its endpoints under its own node name, which makes
`hxe.web-2.program.start` reach web-2 wherever the client is connected. Each server still has
its own database and runs only its own programs; nothing is replicated. See
[Clusters](cluster.md).

## Choices

NATS. Request and reply, streams, discovery and clustering come from one embedded library, with
clients for most languages, so hxe doesn't need its own protocol, HTTP API or service discovery.

A shim per program. Programs survive the server, and a crash in one shim affects one program.
The cost is a small extra process per running program.

SQLite. One file, no daemon, and transactions for the definitions. Runtime state is in the
shims' files instead, since it changes constantly and belongs to the shim.

HCL. Program files are meant to be written by hand and kept in version control, and HCL reads
well for that, with comments and heredocs for longer commands.

## Code layout

```
cmd/hxe/                      CLI commands
internal/agent/               the server: NATS, database, services, /metrics
internal/config/              agent.hcl, client.hcl and program files
internal/services/program/    the programs service: requests, events, metrics
  models/                     Program, requests, replies and the database store
  runner/                     starts shims and follows them
  client/                     typed NATS client used by the CLI, TUI and MCP server
internal/shim/                the per-program supervisor
internal/tui/                 hxe tui
internal/mcpserver/           hxe mcp
```
