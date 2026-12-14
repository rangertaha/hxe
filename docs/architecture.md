# How it works

```mermaid
flowchart TB
  clients["hxe program / hxe tui / hxe mcp"] -->|NATS| nats
  subgraph server["hxe server"]
    nats["embedded NATS server"] --- svc["programs service"]
    svc --- db[("SQLite")]
    svc --- runner["runner"]
  end
  runner -->|unix socket| shim1["hxe shim (setsid)"] --> prog1["program"]
  runner -->|unix socket| shim2["hxe shim (setsid)"] --> prog2["program"]
```

Starting a program, and reattaching after the server restarts:

```mermaid
sequenceDiagram
  participant C as hxe program
  participant S as hxe server
  participant H as shim
  participant P as program
  C->>S: hxe.<node>.program.start
  S->>H: launch (HXE_SHIM=run/<id>, setsid)
  H->>P: /bin/sh -c exec
  H-->>S: state running, pid
  S-->>C: running
  P-->>H: stdout / stderr
  H-->>S: output lines
  S-->>C: hxe.<node>.program.<id>.output
  Note over S: server stops or crashes
  P-->>H: keeps running, output buffered
  Note over S: server starts again
  S->>H: reads state.json, connects to the socket
  H-->>S: replays missed output
```

## Shims

The server doesn't run programs itself. For each program it starts a small supervisor, the
shim: the same `hxe` binary, started with `HXE_SHIM` set to the program's state directory
(`programs/run/<id>`). The shim runs in its own session, so it isn't killed when the server stops
or crashes.

The shim owns the program: it runs preExec, starts the program in its own process group, holds
its stdin, reads its stdout and stderr into a buffer and the log file, collects its metrics,
restarts it per `retries` and runs postExec. It records its state in `state.json` on every
change, and its buffered output in `output.json` when it finishes.

The server talks to each shim over a unix socket in the state directory, with newline-delimited
JSON: one request per connection (`status`, `stop`, `input`, `tail`, or `subscribe` for a stream
of output, state and metrics). If the state directory's path is too long for a socket address,
the socket goes in a private directory under the system temp directory instead.

When the server starts it reads each program's `state.json` and connects to the shims that are
still running. They replay the output it missed and carry on streaming, and stdin keeps working.
Programs that finished while it was down get their final state and output from the files.

## Requests

The programs service is a [NATS micro](https://pkg.go.dev/github.com/nats-io/nats.go/micro)
service named `programs`. Its subjects start with the server's node name (`node` in
`agent.hcl`, by default the host name), which is also its NATS server name. Requests are JSON:

| Subject | Request |
|---------|---------|
| `hxe.<node>.program.list` | |
| `hxe.<node>.program.get` | `{"program": {"id": 1}}` or `{"program": {"name": "web"}}` |
| `hxe.<node>.program.create`, `.update` | `{"program": {...}}` |
| `hxe.<node>.program.delete`, `.start`, `.stop`, `.restart` | `{"program": ref}` |
| `hxe.<node>.program.input` | `{"program": ref, "input": "text\n"}` |
| `hxe.<node>.program.tail` | `{"program": ref, "lines": 50, "after": 0}` |
| `hxe.<node>.program.stats` | |

Every response has a `status` with an HTTP-style `code` and a `message`, for example
`{"status": {"code": 409, "message": "program is already running"}}` (404 not found, 409
already running, and so on). A request that isn't valid JSON gets a 400 in the
`Nats-Service-Error-Code` header instead.

```bash
nats req hxe.web-1.program.list '{}' -s nats://127.0.0.1:3143
```

## NATS subjects

The server also publishes, for each program ID:

| Subject | Payload |
|---------|---------|
| `hxe.<node>.program.<id>.output` | output lines, batched: `[{"seq", "time", "stream", "text"}]` |
| `hxe.<node>.program.<id>.metrics` | the program with its current metrics, every `metrics_interval` |
| `hxe.<node>.program.<id>.events` | state changes |

Subscribe with `*` for all programs, or all nodes:

```bash
nats sub 'hxe.*.program.*.events' -s nats://127.0.0.1:3143
```

## Performance

Shims push status and metrics only while the server is subscribed, and the server answers
`list` and `get` from memory without touching the shims. Output is sent in batches.
