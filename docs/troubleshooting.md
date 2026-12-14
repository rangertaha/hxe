# B. Troubleshooting

```mermaid
flowchart TD
  a["a command fails"] --> b{"can it connect?"}
  b -- "no servers available" --> c["is hxe server running?<br/>right host, port, profile?"]
  b -- "authorization violation" --> d["login in client.hcl<br/>matches agent.hcl?"]
  b -- yes --> e{"what does the server say?"}
  e -- "program is disabled" --> f["enabled = true"]
  e -- "already running / not running" --> g["check hxe program list"]
  e -- "no hxe server for node" --> h["that node is down,<br/>or the name is wrong"]
```

## Connecting

`connecting to nats://127.0.0.1:3143: nats: no servers available for connection`

No server is listening there. Check that `hxe server` is running (`systemctl status hxe` for the
service), and that the client's profile or `--url` has the host and port from the server's
`agent.hcl`.

`nats: authorization violation`

The server has a login and the client's doesn't match. Set the same `username` and `password`,
or `token`, in the client's profile. See [Security](security.md).

`not connected to an hxe server`

The client lost its connection and is trying to reconnect. Commands work again once it's back.

## Programs

`program is disabled`

Only programs with `enabled = true` can be started. Change the program file and run
`hxe program update <file>`.

`program is already running`, `program is not running`

The program was already in that state. `hxe program list` shows the current states.

`program has no exec command`

The program block has no `exec`.

`pwd must be an absolute path`

A program created through the API, or by `hxe mcp`, gave a relative `pwd`. Program files can use
a relative `pwd`, which is resolved against the file; requests can't, since the server doesn't
know what it's relative to.

A program fails right away

`hxe program logs <name>` shows its output, and stderr lines often say why. `hxe program get
<name>` shows the exit code. Common causes are a command that isn't on the server's `PATH` (set
`path`, or use a full path) and a `pwd` that doesn't exist. Remember the program runs as the
server's user, with the server's environment plus `env`.

A program keeps restarting

It exits with a non-zero code and `retries` is above zero. The `RST` column in `hxe tui` and
`restarts` in `hxe program list` count the restarts. Once they're used up it stays `failed`.

## Clusters

`no hxe server for node "web-2" is reachable from nats://...`

No server named `web-2` answered. `hxe nodes` lists the ones that can be reached. The node may
be down, its routes may not reach the server you're connected to, or the name may be wrong.

`cluster route "...": want nats://host:port`

A `routes` entry in the `cluster` block isn't a `nats://host:port` URL.

`node name "..." may only have letters, digits, - and _`

Set `node` in the `server` block. The default is the host name, which may have other characters
on some machines.

## The server

`metrics listener: ... address already in use`

Something else is on the metrics port. Change `metrics` in `agent.hcl`, or set it to `"off"`.

Programs didn't stop when the server stopped

That's by design; see [Programs outlive the server](reliability.md). Set `stop_on_exit = true` to
stop them with the server, or stop them first with `hxe program stop`.

`socket path ... is too long; set TMPDIR to a shorter directory`

The shim's socket path is too long even under the temp directory. Set `TMPDIR` to a short
directory such as `/tmp` for the server.

## Getting more detail

`--debug` works with every command and prints each request and reply. The server's log goes to
stderr (`journalctl -u hxe` for the service), and each shim writes `shim.log` in its run
directory, `programs/run/<id>/`.
