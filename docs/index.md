# The hxe book

```mermaid
flowchart LR
  cli["hxe program"] --> nats
  tui["hxe tui"] --> nats
  mcp["hxe mcp<br/>(AI agents)"] --> nats
  prom["Prometheus"] -->|/metrics| server
  subgraph server["hxe server"]
    nats["NATS"] --- svc["programs service"] --- db[("SQLite")]
  end
  svc --> s1["shim"] --> p1["program"]
  svc --> s2["shim"] --> p2["program"]
```

hxe (Host eXecution Engine) runs and supervises programs on a host: long running services and
short lived tasks. You describe programs in HCL files, and hxe starts them, restarts them when
they fail, keeps their output, takes input for them and reports their CPU and memory. Programs
keep running when the hxe server stops or crashes, and several servers can be joined into a
cluster and managed from one place.

```{raw} html
<video class="hxe-video" controls muted loop playsinline preload="metadata"
  poster="_static/videos/tui.jpg" src="_static/videos/tui.mp4"></video>
<p class="hxe-caption">hxe tui: the program table, live stats for one program, the logs pane and stdin.</p>
```

## How this book is laid out

[Part I](intro.md) explains what hxe is and gets it running. [Part II](programs.md) covers day
to day use: program files, the command line, the terminal UI and the server's configuration.
[Part III](reliability.md) is about running hxe for real: how programs survive the server,
system services, security, monitoring and clusters. [Part IV](mcp.md) covers the ways other
software talks to hxe, AI agents through MCP and anything through NATS. [Part V](architecture.md)
explains how hxe works inside. The appendices have the full configuration reference and help
for when things go wrong.

If you just want to try it, read [Installation](install.md) and then the
[Quick start](quickstart.md).

## Videos

Each of these is a real session, recorded from a terminal with the scripts in
[docs/media](https://github.com/rangertaha/hxe/tree/main/docs/media).

| Video | Chapter |
|-------|---------|
| Creating, starting and following programs from the shell | [Quick start](quickstart.md) |
| A tour of `hxe tui` | [The terminal UI](tui.md) |
| Every color theme | [The terminal UI](tui.md#themes) |
| Killing the server while programs keep running | [Programs outlive the server](reliability.md) |
| Three servers managed as one | [Clusters](cluster.md) |

```{toctree}
:caption: Part I. Getting started
:maxdepth: 2
:hidden:

intro
install
quickstart
```

```{toctree}
:caption: Part II. Using hxe
:maxdepth: 2
:hidden:

programs
cli
tui
server
```

```{toctree}
:caption: Part III. Running in production
:maxdepth: 2
:hidden:

reliability
service
security
metrics
cluster
```

```{toctree}
:caption: Part IV. Integrations
:maxdepth: 2
:hidden:

mcp
api
```

```{toctree}
:caption: Part V. Internals
:maxdepth: 2
:hidden:

architecture
shim
development
```

```{toctree}
:caption: Appendices
:maxdepth: 1
:hidden:

reference
troubleshooting
changelog
```
