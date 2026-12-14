# hxe tui

`hxe tui` shows every program with live CPU, memory, uptime, restarts and output size, and the
selected program's logs. It takes the same connection flags as `hxe program`.

```bash
hxe tui
hxe tui --profile prod
```

![hxe tui](images/tui.png)

| Key        | Action |
|------------|--------|
| `↑`/`k`, `↓`/`j` | select a program |
| `g`, `G`   | first, last |
| `s`        | start |
| `x`        | stop |
| `r`        | restart |
| `d`        | delete (asks first) |
| `i`        | send a line to stdin |
| `l`, `enter` | show or hide logs |
| `f`        | follow logs |
| `pgup`, `pgdown` | scroll logs |
| `/`        | filter by name or state |
| `o`        | sort by id, name, cpu, mem or state |
| `R`        | refresh now |
| `?`        | help |
| `q`        | quit |

Rows update from the server's metrics stream (every `metrics_interval`), states from its event
stream and the log pane from the program's output stream. The full list is also reloaded every
5 seconds.
