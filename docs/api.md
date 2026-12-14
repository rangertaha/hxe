# 14. The NATS API

```mermaid
flowchart LR
  you["your code<br/>(any NATS client)"] -->|"request: hxe.&lt;node&gt;.program.start"| svc["programs service"]
  svc -->|"reply: {status, programs}"| you
  svc -.->|"publish: hxe.&lt;node&gt;.program.&lt;id&gt;.output / .metrics / .events"| you
```

Everything the CLI, the TUI and the MCP server do goes through NATS, and so can your own code.
The server embeds a [NATS](https://nats.io/) server on its port (3143 by default), so any NATS
client library, in any language, can manage programs and stream their output.

## Requests

The programs service is a [NATS micro](https://pkg.go.dev/github.com/nats-io/nats.go/micro)
service named `programs`. Its subjects start with the server's node name (`node` in
`agent.hcl`, by default the host name). `hxe nodes` shows it. Requests and replies are JSON.

| Subject | Request |
|---------|---------|
| `hxe.<node>.program.list` | `{}` |
| `hxe.<node>.program.get` | `{"program": {"id": 1}}` or `{"program": {"name": "web"}}` |
| `hxe.<node>.program.create`, `.update` | `{"program": {...}}`, the program's settings |
| `hxe.<node>.program.delete`, `.start`, `.stop`, `.restart` | `{"program": ref}` |
| `hxe.<node>.program.input` | `{"program": ref, "input": "text\n"}` |
| `hxe.<node>.program.tail` | `{"program": ref, "lines": 50, "after": 0}` |
| `hxe.<node>.program.stats` | `{}` |

A `ref` is `{"id": 1}` or `{"name": "web"}`. In `tail`, `after` is a line's `seq`: only lines
after it are returned, which is how to page through output without repeats.

Every reply has a `status` with an HTTP-style `code` and a `message`, and then `programs`,
`lines` or `endpoints` depending on the request:

```json
{
  "status": {"code": 200, "message": "OK"},
  "programs": [
    {"id": 1, "name": "web", "exec": "python3 -m http.server", "enabled": true,
     "status": "running", "pid": 4123, "restarts": 0,
     "metrics": {"uptimeMs": 74075, "cpuPercent": 0.5, "rssBytes": 22020096}}
  ]
}
```

Errors use the same codes: 400 for a bad request, 404 for a program that doesn't exist, 409
for one that's already running, and so on, for example
`{"status": {"code": 409, "message": "program is already running"}}`. A request that isn't valid
JSON gets a 400 in the `Nats-Service-Error-Code` header instead.

## Streams

The server publishes, for each program ID:

| Subject | Payload |
|---------|---------|
| `hxe.<node>.program.<id>.output` | output lines, batched: `[{"seq", "time", "stream", "text"}]` |
| `hxe.<node>.program.<id>.metrics` | the program with its current metrics, every `metrics_interval` |
| `hxe.<node>.program.<id>.events` | state changes: `{"time", "program", "id", "state", "pid", "exitCode", "restarts"}` |

`time` is in Unix milliseconds and `stream` is `stdout` or `stderr`. Subscribe with `*` for every
program, or every node:

```bash
nats sub 'hxe.*.program.*.events' -s nats://127.0.0.1:3143
```

## From the shell

With the [nats CLI](https://github.com/nats-io/natscli):

```bash
nats req hxe.web-1.program.list '{}' -s nats://127.0.0.1:3143
nats req hxe.web-1.program.start '{"program": {"name": "ticker"}}' -s nats://127.0.0.1:3143
nats sub 'hxe.web-1.program.*.output' -s nats://127.0.0.1:3143
```

## From Go

```go
package main

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

func main() {
	nc, err := nats.Connect("nats://127.0.0.1:3143")
	if err != nil {
		panic(err)
	}
	defer nc.Close()
	node := nc.ConnectedServerName() // each hxe server's NATS name is its node name

	msg, err := nc.Request("hxe."+node+".program.list", []byte("{}"), 5*time.Second)
	if err != nil {
		panic(err)
	}
	var resp struct {
		Programs []struct {
			ID     uint   `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"programs"`
	}
	if err := json.Unmarshal(msg.Data, &resp); err != nil {
		panic(err)
	}
	for _, p := range resp.Programs {
		fmt.Println(p.ID, p.Name, p.Status)
	}
}
```

## From Python

With [nats-py](https://github.com/nats-io/nats.py):

```python
import asyncio, json
import nats

async def main():
    nc = await nats.connect("nats://127.0.0.1:3143")
    node = "web-1"  # the server's node name; hxe nodes shows it

    reply = await nc.request(f"hxe.{node}.program.list", b"{}", timeout=5)
    for p in json.loads(reply.data).get("programs", []):
        print(p["id"], p["name"], p.get("status"))

    async def on_output(msg):
        for line in json.loads(msg.data):
            print(line["stream"], line["text"])

    await nc.subscribe(f"hxe.{node}.program.*.output", cb=on_output)
    await asyncio.sleep(10)
    await nc.drain()

asyncio.run(main())
```

## Logins

If the server has a login (see [Security](security.md)), pass it the way your client library
does: `nats.UserInfo(user, pass)` or `nats.Token(token)` in Go, `user=`, `password=` or
`token=` in nats-py, and `--user`, `--password` or `--creds` with the nats CLI.
