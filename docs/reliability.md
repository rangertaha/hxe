# 8. Programs outlive the server

```mermaid
sequenceDiagram
  participant S as hxe server
  participant H as shim
  participant P as program
  S->>H: start (own session)
  H->>P: run
  Note over S: crash, kill -9, upgrade
  P-->>H: output, kept in a buffer
  Note over H,P: program keeps running
  Note over S: server starts again
  S->>H: reconnect (state.json, socket)
  H-->>S: state, missed output
```

Restarting a process supervisor usually restarts everything it supervises. hxe doesn't. Each
program runs under its own shim, in its own session, so the server can stop, crash or be
replaced by a new version while programs keep running. When a server starts again it reconnects
to every shim that's still there.

```{raw} html
<video class="hxe-video" controls muted loop playsinline preload="metadata"
  poster="_static/videos/survive.jpg" src="_static/videos/survive.mp4"></video>
<p class="hxe-caption">The server is killed with SIGKILL. The programs keep running, and the next server shows them with the same PIDs and uptime.</p>
```

## What carries over

When the server comes back, for each program that was running:

* it is still running, with the same PID, uptime and restart count
* the output written while the server was down is replayed to it, so `hxe program logs` has no
  gap
* stdin still works
* CPU and memory metrics continue

A program that finished while the server was down shows its exit state, exit code and last
output, read from the files its shim left. A program that was set to restart on failure was
restarted by its shim, which doesn't need the server for that.

![hxe program list after a restart](images/survive.png)

## Stopping programs with the server

Sometimes you do want the programs to stop with the server, for example in a container where
nothing should outlive it. Set `stop_on_exit` in `agent.hcl`:

```hcl
service "programs" {
  stop_on_exit = true
}
```

The Docker image does this. The systemd service doesn't: stopping or restarting the service
leaves the programs running (`KillMode=process`).

## Upgrading

Because programs survive the server, upgrading hxe doesn't restart them. Replace the binary
(or install the new package) and restart the server. Running shims keep using the binary they
were started from; a program gets the new shim the next time it's started.

## When it can't

A shim runs on the same machine as its program, so a reboot or an out of memory kill of the
shim ends the program. Programs with `autostart = true` start again when the server starts.
