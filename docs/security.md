# 10. Security

```mermaid
flowchart LR
  subgraph trust["who can reach port 3143 can run commands as the server's user"]
    cli["hxe CLI / TUI"]
    mcp["hxe mcp + AI agent"]
    other["any NATS client"]
  end
  cli & mcp & other -->|"user/password or token"| server["hxe server<br/>127.0.0.1:3143"]
  server --> progs["programs<br/>(server's user, or user = ...)"]
  prom["Prometheus"] -->|"no login"| metrics["127.0.0.1:9143/metrics"]
  peer["other hxe servers"] -->|"route login"| routes["cluster port 6222"]
```

hxe runs commands. Anyone who can send requests to the server can create a program with any
`exec` and start it, so access to the server is access to the account it runs as. Treat the
server's port like an SSH login.

## The defaults

* The server listens on `127.0.0.1`, so only local users can reach it.
* The metrics endpoint listens on `127.0.0.1:9143`.
* There is no login until you set one.
* The packages run the server as an unprivileged `hxe` user, with its data directory readable only
  by that user.

On a shared machine, local users can reach `127.0.0.1` too. Set a login there as well.

## Logins

Set a username and password, or a token, in the `server` block of `agent.hcl`:

```hcl
server "hxe" {
  host     = "127.0.0.1"
  port     = 3143
  username = "admin"
  password = "a long random password"
  # or: token = "a long random token"
}
```

Clients then need the same in their profile in `client.hcl`:

```hcl
client "default" {
  host     = "127.0.0.1"
  port     = 3143
  username = "admin"
  password = "a long random password"
  # token  = "a long random token"
}
```

`--username` and `--password` override the profile on the command line. Keep `client.hcl`
readable only by you (`chmod 600`), since it holds the secret.

## Reaching a server from another machine

Connections aren't encrypted: hxe doesn't do TLS. To manage a server from another machine,
prefer a tunnel and keep the server on `127.0.0.1`:

```bash
ssh -N -L 3143:127.0.0.1:3143 user@server &
hxe program list --url nats://127.0.0.1:3143
```

A VPN such as WireGuard works too. If you do set `host` to a network address, set a login and
limit who can reach the port with a firewall.

## Programs and users

Programs run as the server's user. A program with `user` and `group` runs as that user instead,
which needs the server to run as root. Running the server as root lets anyone who can reach it
run commands as root, so do that only with a login set and the port closed to everyone else.

## AI agents

`hxe mcp` gives an AI agent the same controls as the CLI, including creating programs with any
command. Give an agent a profile for a server you're happy for it to run commands on, and keep
the approval prompts of your MCP client switched on for tools that create or start programs.

## Metrics

`/metrics` has no login. It shows program names, states and resource use, but no output or
commands. Keep it on `127.0.0.1`, or set it to `"off"`, unless Prometheus needs to reach it from
elsewhere.

## Clusters

The cluster port listens on all interfaces unless the `cluster` block sets `host`. Set a route
`username` and `password` on every server, and firewall the port to the other servers. See
[Clusters](cluster.md).

## Reporting a problem

See [SECURITY.md](https://github.com/rangertaha/hxe/blob/main/SECURITY.md) for how to report a
vulnerability.
