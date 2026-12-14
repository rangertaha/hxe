# hxe

hxe (Host eXecution Engine) runs and supervises programs on a host: long running services and
short lived tasks. It's inspired by [Supervisord](http://supervisord.org/),
[PM2](https://pm2.keymetrics.io/), [Pueue](https://github.com/Nukesor/pueue) and
[systemd](https://systemd.io/).

* Programs are defined in HCL files and kept in a SQLite database
* Start, stop, restart, retries, and preExec/postExec hooks
* Send text to a program's stdin and stream its stdout and stderr
* Programs keep running when the server stops or crashes, and the server reattaches when it comes back
* Live CPU, memory and uptime for each program, plus a Prometheus `/metrics` endpoint
* `hxe top`, a terminal UI with live metrics, logs and controls
* `hxe mcp`, an MCP server so AI agents can manage programs the same way the CLI does

![hxe program list](images/list.png)

The server embeds a [NATS](https://nats.io/) server. The CLI, `hxe top` and `hxe mcp` are all NATS
clients of it, so anything one of them can do, the others can too.

## Quick start

```bash
hxe server &
hxe program create examples/configs/demo.hcl
hxe program start ticker echo
hxe program logs -f ticker
hxe program send echo hello
hxe top
```
