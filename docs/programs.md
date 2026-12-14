# 4. Programs

```mermaid
stateDiagram-v2
  [*] --> stopped: create
  stopped --> starting: start
  starting --> running: preExec ok, process up
  starting --> failed: preExec or spawn failed
  starting --> stopped: stop
  running --> exited: exit 0
  running --> starting: exit non-zero, retries left
  running --> failed: exit non-zero, no retries left
  running --> stopped: stop
  exited --> starting: start
  failed --> starting: start
```

Programs are defined in HCL files and loaded into the server's database with
`hxe program create <file>`. `hxe program update <file>` updates them by name. A file can hold
any number of `program` blocks.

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

| Attribute     | Default | Description |
|---------------|---------|-------------|
| `exec`        |         | The command. Required. |
| `description` |         | Shown by `hxe program get`. |
| `args`        | `[]`    | Arguments added to the command. |
| `env`         | `{}`    | Environment variables, added to the server's environment. |
| `pwd`         |         | Working directory. |
| `path`        |         | Directories searched before the rest of `PATH`, separated by `:`. |
| `user`, `group` |       | Run as this user and group. The server must run as root. |
| `preExec`     |         | Command run before each start. If it fails, the program fails. |
| `postExec`    |         | Command run after each exit. A failure is logged. |
| `enabled`     | `false` | Only enabled programs can be started. |
| `autostart`   | `false` | Start the program when the server starts. |
| `retries`     | `0`     | Restart it up to this many times when it exits with a non-zero code. |

## How a program is run

`exec` is run with `/bin/sh -c`, so pipes, `&&`, loops and variables work. A plain command such
as `redis-server --port 6380` is run with `exec`, so the shell is replaced by the program and
signals go straight to it. `args` are appended to a plain command, and are `$1`, `$2`, ... in a
script.

A relative `pwd` is relative to the program file it's in.

Each program runs in its own process group. Stopping it sends `SIGTERM` to the whole group, and
`SIGKILL` 10 seconds later if anything in the group is left.

After a non-zero exit the program is restarted after 1 second, up to `retries` times. The state
it ends in is:

* `exited`: it exited with code 0
* `failed`: it exited non-zero after its retries, or `preExec` failed
* `stopped`: it was stopped

While it runs the state is `starting` (preExec, or waiting to restart) or `running`.

## Output

stdout and stderr are kept separately. The last 1000 lines are kept in memory for
`hxe program logs` and `hxe tui`, and everything is appended to
`programs/logs/<name>.log` in the server's data directory.

## Examples

[examples/configs/demo.hcl](https://github.com/rangertaha/hxe/blob/main/examples/configs/demo.hcl)
has programs that run anywhere, for trying hxe out:

```hcl
program "echo" {
  description = "Answers lines sent to its stdin"
  exec        = "while read -r line; do echo \"you said: $line\"; done"
  enabled     = true
}

program "flaky" {
  description = "Fails after 3 seconds; restarted up to 3 times"
  exec        = "echo starting; sleep 3; echo failing >&2; exit 1"
  enabled     = true
  retries     = 3
}

program "hooks" {
  description = "Shows preExec/postExec and environment"
  preExec     = "echo preparing"
  exec        = "echo \"hello $GREETING\"; sleep 2"
  postExec    = "echo cleaned up"
  env         = { GREETING = "from hxe" }
  enabled     = true
}
```

There are more in [examples](https://github.com/rangertaha/hxe/tree/main/examples), with small
programs in several languages.
