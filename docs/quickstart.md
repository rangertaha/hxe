# 3. Quick start

```mermaid
flowchart LR
  a["hxe server"] --> b["hxe program create"] --> c["hxe program start"]
  c --> d["hxe program logs -f"]
  c --> e["hxe program send"]
  c --> f["hxe tui"]
```

This chapter starts a server, loads a few example programs and works with them from the shell
and the terminal UI. It takes about five minutes.

```{raw} html
<video class="hxe-video" controls muted loop playsinline preload="metadata"
  poster="_static/videos/quickstart.jpg" src="_static/videos/quickstart.mp4"></video>
<p class="hxe-caption">The steps in this chapter, recorded.</p>
```

## Start the server

In one terminal:

```bash
hxe server
```

On first run it writes a default config to `~/.config/hxe/agent.hcl` and listens on
`127.0.0.1:3143`. Leave it running. Everything below happens in a second terminal.

## Load the example programs

The repository has a file of small programs that run anywhere,
[examples/configs/demo.hcl](https://github.com/rangertaha/hxe/blob/main/examples/configs/demo.hcl).
One of them:

```hcl
program "ticker" {
  description = "Prints a counter, and a warning to stderr every 5th tick"
  exec        = "i=0; while true; do i=$((i+1)); echo tick $i; [ $((i % 5)) -eq 0 ] && echo warn $i >&2; sleep 1; done"
  enabled     = true
}
```

Load them into the server, start two, and list them:

```bash
hxe program create examples/configs/demo.hcl
hxe program start ticker echo
hxe program list
```

![hxe program list](images/list.png)

## Read output, send input

`logs -f` shows the recent output and then follows it. Lines the program wrote to stderr go to
your stderr. Press `Ctrl-C` to stop following; the program keeps running.

```bash
hxe program logs -f ticker
```

`echo` answers each line it reads from stdin. Send it one and read the answer:

```bash
hxe program send echo 'hello from the shell'
hxe program logs echo
```

![hxe program logs](images/logs.png)

## Watch it in the terminal UI

```bash
hxe tui
```

Move with `j` and `k`, press `space` for one program's live stats, `l` for its logs and `?` for
every key. [The terminal UI](tui.md) has the details.

## Stop

```bash
hxe program stop ticker echo
```

Stopping the server with `Ctrl-C` leaves programs running, and the next server picks them up
again. That's covered in [Programs outlive the server](reliability.md).

## Next

* [Programs](programs.md) describes every setting a program can have.
* [Running as a service](service.md) sets hxe up to start with the machine.
