# 1. Introduction

```mermaid
flowchart LR
  file["programs.hcl"] -->|hxe program create| server["hxe server"]
  server -->|starts, watches, restarts| progs["your programs"]
  progs -->|stdout, stderr, CPU, memory| server
  you["you, scripts, AI agents"] <-->|CLI, TUI, MCP, NATS| server
```

hxe runs programs for you and keeps an eye on them. A program can be a web server that should
always be up, a worker that should restart when it crashes, or a script you start by hand now and
then. You describe each one once, in an HCL file, and from then on you start, stop and watch
them by name.

It's for a single machine, or a handful of them. It's in the same family as
[Supervisord](http://supervisord.org/), [PM2](https://pm2.keymetrics.io/),
[Pueue](https://github.com/Nukesor/pueue) and [systemd](https://systemd.io/) services, and borrows
ideas from each.

## What it does

* Starts programs, stops them, restarts them on failure up to a number of retries, and runs
  `preExec` and `postExec` commands around them
* Keeps each program's stdout and stderr, in memory and in a log file, and streams it live
* Sends text to a program's stdin, so interactive programs can be driven from anywhere
* Reports each program's CPU, memory, uptime and output size, live and as Prometheus metrics
* Keeps programs running when the server stops, crashes or is upgraded, and picks them up again
  when it's back
* Joins servers on several machines into a cluster that any client can manage
* Gives AI agents the same controls through an MCP server

## The parts

The server (`hxe server`) holds the program definitions in a SQLite database and runs them.
It embeds a [NATS](https://nats.io/) server, and everything else talks to it over NATS.

A program is one command with its settings: working directory, environment, user, retries
and hooks. Programs have an ID and a unique name.

A shim is a small supervisor process the server starts for each running program. The shim
owns the program, so the program doesn't depend on the server staying up. See
[The shim](shim.md).

A client is anything that talks to the server: the `hxe program` commands, `hxe tui`,
`hxe mcp`, or your own code using NATS. Clients find the server through a profile in
`client.hcl` or flags.

A node is one server in a [cluster](cluster.md). Every server has a node name, by default
its host name.

## Where to go next

* [Installation](install.md) gets hxe onto your machine.
* [Quick start](quickstart.md) runs your first programs in about five minutes.
* [Architecture overview](architecture.md) explains the design, if you want that first.
