# 5. The command line

```mermaid
flowchart LR
  conf["client.hcl profile<br/>or flags"] --> cli["hxe program / hxe nodes"]
  cli -->|"NATS request"| server["hxe server<br/>(the node connected to,<br/>or --node / node:name)"]
  server -->|"streams: logs -f, events"| cli
```

```
hxe server            Start the server
hxe program (p, prog) Manage programs
hxe nodes             List the servers in a cluster
hxe tui               Terminal UI
hxe mcp               MCP server for AI agents
```

`--debug` on any command prints debug logs.

## Connecting

`hxe program`, `hxe nodes`, `hxe tui` and `hxe mcp` read `client.hcl` from your user config directory
(`~/.config/hxe/client.hcl` on Linux), or the file given with `--config`. Each `client` block is
a profile, picked with `--profile`.

```hcl
client "default" {
  host = "127.0.0.1"
  port = 3143
}

client "prod" {
  url      = "nats://10.0.0.5:3143"
  username = "admin"
  password = "secret"
  # token  = "s3cr3t"
  timeout  = seconds(5)
}
```

Flags override the profile:

```
--config FILE, -c FILE   client config file
--profile NAME, -p NAME  profile (default "default")
--url URL                e.g. nats://127.0.0.1:3143
--username, -u
--password
--timeout DURATION       request timeout (default 10s)
--node NAME              cluster node to manage (default: the one connected to)
```

## Programs

Commands that take a program accept its ID or name, and most accept several. In a
[cluster](cluster.md), `node:name` or `node:id` refers to a program on another server.

```bash
hxe program list                       # all programs, with state, CPU, memory and uptime
hxe program list --all                 # on every node in the cluster
hxe program get web                    # definition, state and metrics
hxe program create programs.hcl        # add the programs in a file
hxe program update programs.hcl        # update them, matched by name
hxe program delete web                 # stop it and delete it

hxe program start web worker
hxe program stop web
hxe program restart web
```

## Output and input

```bash
hxe program logs web             # last 50 lines
hxe program logs -n 0 web        # everything buffered
hxe program logs -f web          # then keep following
hxe program logs --stream web    # prefix lines with stdout/stderr
```

![hxe program logs](images/logs.png)

The program's stdout is written to stdout and its stderr to stderr, so they can be redirected
separately.

`send` writes to the program's stdin. Text from the arguments is sent as one line; without
arguments each line read from stdin is sent.

```bash
hxe program send echo hello
printf 'a\nb\n' | hxe program send echo
hxe program send -N echo "no newline"
```

## Events and stats

```bash
hxe program events          # state changes of every program, as they happen
hxe program events web      # just one
hxe program events --all    # every node in the cluster
hxe program stats           # request counts and latency per server endpoint
```
