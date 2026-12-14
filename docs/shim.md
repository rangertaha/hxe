# 16. The shim

```mermaid
stateDiagram-v2
  [*] --> launched: server starts hxe with HXE_SHIM
  launched --> preExec
  preExec --> running: ok
  preExec --> failed: error
  running --> waiting: exit non-zero, retries left
  waiting --> running: after 1s
  running --> postExec: exit, or stop
  postExec --> done
  done --> [*]: state.json, output.json written
```

The server doesn't run programs itself. For each program it starts a shim, a small supervisor
that owns that one program. The shim is the same `hxe` binary, started with the `HXE_SHIM`
environment variable set to the program's run directory, in a new session (`setsid`), so
nothing that happens to the server reaches it.

## What a shim does

* runs `preExec`, then the program with `/bin/sh -c`, in its own process group
* holds the program's stdin open, so input can be sent at any time
* reads stdout and stderr line by line into a buffer of the last 1000 lines, the log file and any
  subscribers
* samples CPU and memory from `/proc` (Linux)
* restarts the program after a non-zero exit, 1 second later, up to `retries` times
* runs `postExec` after each exit
* on stop, sends `SIGTERM` to the program's process group, and `SIGKILL` 10 seconds later to
  whatever is left
* records its state in `state.json` on every change, and its buffered output in `output.json`
  when it ends

## Files

Each program has a run directory, `programs/run/<id>/` under the server's data directory:

| File | What |
|------|------|
| `spec.json` | what the shim runs: command, environment, user, retries, hooks |
| `state.json` | the last state: state, PID, exit code, restarts, start time |
| `output.json` | the buffered output, written when the shim ends |
| `shim.log` | the shim's own log |
| `shim.sock` | the unix socket the server talks to |

If the run directory's path is too long for a unix socket address, the socket goes in a private
directory under the system temp directory instead, named from a hash of the run directory's path
so the server finds it again.

## The socket protocol

The server talks to a shim over its unix socket with newline-delimited JSON. Each connection
carries one request:

| Request | Reply |
|---------|-------|
| `status` | one status event: state, PID, exit code, restarts, metrics |
| `stop` | a status event once the program has stopped |
| `input` | writes the data to the program's stdin; an ok event |
| `tail` | the buffered lines |
| `subscribe` | the lines after a given `seq`, then a stream of line and status events for as long as the connection is open |

Lines are numbered with a `seq` that only goes up, starting from the shim's start time in
microseconds. That's what lets a server, after a restart, ask for exactly the lines it missed.

## Reattaching

```mermaid
sequenceDiagram
  participant S as new server
  participant F as run/<id>/
  participant H as shim
  S->>F: read state.json
  alt shim alive
    S->>H: subscribe after last seq
    H-->>S: missed lines, then live lines and status
  else shim gone
    S->>F: read output.json
    Note over S: final state and output from the files
  end
```

When the server starts, it reads each program's `state.json`. If the shim is still running it
subscribes, gets the lines it missed and carries on as if nothing happened; stdin works as
before. If the shim answers its socket slowly but is alive, the server keeps it rather than
starting a second one. If the shim is gone, the program finished while the server was down, and
its final state and output come from `state.json` and `output.json`.
