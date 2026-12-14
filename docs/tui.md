# 6. The terminal UI

```mermaid
flowchart LR
  subgraph screen["hxe tui"]
    direction LR
    servers["servers pane<br/>(clusters only)"] --- main["programs table<br/>or one program's stats"] --- logs["logs pane<br/>(slides in with l)"]
  end
  server["hxe server(s)"] -->|"metrics, every metrics_interval"| main
  server -->|"state changes"| main
  server -->|"output of the selected program"| logs
  main -->|"s, x, r, i, d"| server
```

`hxe tui` is an htop-like view of your programs: a table with live CPU, memory, uptime,
restarts and output size, a view of one program's live stats, and its logs streaming in a pane
that slides in from the right. In a cluster, a thin pane on the left lists the servers.

```bash
hxe tui
hxe tui --profile prod
hxe tui --theme gruvbox
```

It takes the same connection flags as `hxe program`. It's push driven: rows change when the
server publishes metrics (every `metrics_interval`) or a state change, and the logs pane gets
each line as the program writes it.

```{raw} html
<video class="hxe-video" controls muted loop playsinline preload="metadata"
  poster="_static/videos/tui.jpg" src="_static/videos/tui.mp4"></video>
<p class="hxe-caption">A tour: the table, live stats, the logs pane, stdin, filtering, sorting and help.</p>
```

## The programs table

![hxe tui](images/tui.png)

The header shows the server, the number of programs in each state, and their total CPU and
memory. Each row is a program. The `CPU` column is a sparkline of its last ten samples, and the
column the table is sorted by has a `▾`. Columns that don't fit are dropped, least useful first,
so it works in a narrow terminal too.

`j` and `k` (or the arrow keys) move between rows, `g` and `G` jump to the first and last.
`s`, `x` and `r` start, stop and restart the selected program, and `d` deletes it after asking.
`/` filters by name, state or server as you type, and `o` changes the sort order.

The most recent state change shows at the bottom right of the table.

## One program's stats

`space` (or `enter`) switches the main pane to the selected program alone: its state, PID,
uptime, restarts and starts, charts of its CPU and memory since the TUI opened, and its
command, output sizes and settings. `j` and `k` still move to the next and previous program.
`esc` goes back to the table.

![hxe tui showing one program's stats](images/tui-stats.png)

## The logs pane

`l` opens the logs pane. It slides in from the right with the last 500 lines of the selected
program's output and then follows it. Lines written to stderr are in the theme's error color.
The pane follows the selection, so moving in the table switches the logs to that program.

![hxe tui with the logs pane open](images/tui-logs.png)

With the pane open, `h` and `l` move the focus between the table and the logs; the focused pane
has a bright border. In the logs pane, `j` and `k` scroll a line, `pgup` and `pgdown` half a
page, `g` goes to the top and `G` to the bottom. Scrolling up pauses following; `G` or `f`
resumes it. `esc` closes the pane.

`i` sends a line to the selected program's stdin, from either pane. Its reply shows in the logs:

![hxe tui sending a line to stdin](images/tui-input.png)

## Clusters

When the client sees more than one server, a thin servers pane appears on the left. Its first
row, overview, shows every program on every server, with a `SERVER` column. Each server below
it shows how many of its programs are running.

![hxe tui in a cluster](images/tui-cluster.png)

`h` moves the focus to the servers pane. Moving onto a server shows only that server's
programs, with its CPU, memory and version under the list; `l` or `esc` goes back to the table.

![hxe tui showing one server](images/tui-cluster-node.png)

## Themes

`t` cycles through the themes, and `--theme` (or `HXE_THEME`) picks one at start. They follow
popular Neovim colorschemes. `terminal` uses your terminal's own colors.

```{raw} html
<video class="hxe-video" controls muted loop playsinline preload="metadata"
  poster="_static/videos/themes.jpg" src="_static/videos/themes.mp4"></video>
```

| | | |
|-|-|-|
| ![tokyonight](images/themes/tokyonight.png) | ![catppuccin-mocha](images/themes/catppuccin-mocha.png) | ![catppuccin-latte](images/themes/catppuccin-latte.png) |
| `tokyonight` | `catppuccin-mocha` | `catppuccin-latte` |
| ![gruvbox](images/themes/gruvbox.png) | ![kanagawa](images/themes/kanagawa.png) | ![rose-pine](images/themes/rose-pine.png) |
| `gruvbox` | `kanagawa` | `rose-pine` |
| ![nord](images/themes/nord.png) | ![onedark](images/themes/onedark.png) | ![terminal](images/themes/terminal.png) |
| `nord` | `onedark` | `terminal` |

```bash
export HXE_THEME=kanagawa   # in your shell profile
```

## Keys

`?` shows the keys and themes.

![hxe tui help](images/tui-help.png)

| Key | Action |
|-----|--------|
| `j` `k`, `↓` `↑` | move between rows |
| `h` `l`, `←` `→` | move between panes; `l` opens the logs pane |
| `tab` | next pane |
| `space`, `enter` | one program's live stats |
| `esc` | go back: close the logs pane, leave the stats view, clear the filter |
| `g` `G` | first, last |
| `s` `x` `r` | start, stop, restart |
| `d` | delete (asks first) |
| `i` | send a line to stdin |
| `f` | follow or pause the logs |
| `pgup` `pgdown` | scroll the logs |
| `/` | filter by name, state or server |
| `o` | sort by id, name, cpu, mem or state |
| `t` | next theme |
| `R` | refresh now |
| `?` | help |
| `q` | quit |

The full program list is also reloaded every 5 seconds, which picks up programs created or
deleted elsewhere and servers joining or leaving.
