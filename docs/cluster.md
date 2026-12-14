# 12. Clusters

```mermaid
flowchart LR
  cli["hxe program list --all"] -->|connected to| n1
  subgraph cluster["NATS routes, port 6222"]
    n1["hxe server<br/>web-1"] <--> n2["hxe server<br/>web-2"]
    n2 <--> n3["hxe server<br/>web-3"]
    n1 <--> n3
  end
  n1 --- p1["programs on web-1"]
  n2 --- p2["programs on web-2"]
  n3 --- p3["programs on web-3"]
```

hxe servers on several machines can be joined into a cluster. Each server still runs its own
programs, with its own database, and any client connected to one of them can manage the programs
on all of them.

```{raw} html
<video class="hxe-video" controls muted loop playsinline preload="metadata"
  poster="_static/videos/cluster.jpg" src="_static/videos/cluster.mp4"></video>
<p class="hxe-caption">Three servers: hxe nodes, list --all, a program on n3 driven from n1, and hxe tui's servers pane.</p>
```

## Setup

Give each server a `node` name and a `cluster` block that lists the others. The servers connect to
each other with [NATS routes](https://docs.nats.io/running-a-nats-service/configuration/clustering)
on the cluster port.

```hcl
server "hxe" {
  node = "web-1"         # default: the host name
  host = "10.0.0.1"
  port = 3143
  # token = "s3cr3t"     # set a login when the server listens beyond localhost

  cluster {
    port     = 6222      # route port (default 6222)
    # host   = "10.0.0.1" # route address (default 0.0.0.0)
    routes   = ["nats://10.0.0.2:6222", "nats://10.0.0.3:6222"]
    username = "route"   # optional login for the routes
    password = "secret"
  }
}
```

The other servers have the same block with their own `node` and `host`, and routes to the rest.
Node names must be unique and can only have letters, digits, `-` and `_`, and program names
can't contain `:`. The route port listens on all interfaces unless `host` is set in the
`cluster` block, so set `username` and `password`, or keep it behind a firewall. Listing every other
server in `routes` is simplest, but one route to any member is enough to join.

## Using it

The client connects to one server, and commands act on that server's node unless told otherwise.
If that server goes down and the client reconnects to another one, commands still go to the
first node (and fail until it's back), so they never act on a same-named program elsewhere.

![hxe nodes](images/nodes.png)

![hxe program list --all](images/list-all.png)

```bash
hxe nodes                          # the servers in the cluster
hxe program list --all             # programs on every node, with a NODE column
hxe program start web-2:api        # node:name or node:id
hxe program logs -f web-3:worker
hxe program --node web-2 create programs.hcl
hxe program events --all           # state changes from every node
```

`--node` works with every `program` command, and with `hxe tui` and `hxe mcp`. In `hxe mcp`,
`list_nodes` shows the servers, program arguments take `node:name`, `list_programs` takes
`all`, and `create_program` and `load_program_file` take `node`.

`list --all` asks every node at once. A node that is down drops out of the list. A node that
answers discovery but not the list within the timeout is reported as an error after the
programs of the others.

## In the terminal UI

`hxe tui` shows a servers pane when it sees more than one server. The overview lists every
program with a `SERVER` column; moving onto a server shows only its programs. See
[The terminal UI](tui.md#clusters).

![hxe tui in a cluster](images/tui-cluster.png)

## How it works

Each server registers its endpoints and streams under its node name, `hxe.<node>.program.*`
(see [The NATS API](api.md)), so a request for a node always reaches that
server wherever the client is connected. The NATS server name is the node name, which is how a
client knows the node it's connected to. `hxe nodes` sends a `$SRV.PING.programs` and collects
the replies, each of which has the node name in its metadata.
