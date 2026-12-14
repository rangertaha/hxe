# MCP server

`hxe mcp` serves the [Model Context Protocol](https://modelcontextprotocol.io) on stdin and
stdout, so AI agents can manage programs. It connects to the hxe server like the CLI does and
takes the same connection flags.

Register it with an MCP client, for example Claude Code:

```bash
claude mcp add hxe -- hxe mcp
claude mcp add hxe-prod -- hxe mcp --profile prod
```

Or in a client's JSON config:

```json
{
  "mcpServers": {
    "hxe": { "command": "hxe", "args": ["mcp"] }
  }
}
```

## Tools

| Tool | Does |
|------|------|
| `list_programs` | List all programs with their state, PID, CPU, memory and uptime; `all` lists every node |
| `list_nodes` | The servers in the cluster, and which one hxe mcp is connected to |
| `get_program` | One program's definition, state and metrics |
| `create_program` | Define a new program (not started) |
| `update_program` | Replace a program's definition, matched by name |
| `delete_program` | Stop a program if running and delete it |
| `start_program` | Start a program |
| `stop_program` | Stop a program |
| `restart_program` | Stop a program if running, then start it |
| `send_input` | Write text to a program's stdin |
| `read_output` | Read recent output; `after` returns only new lines and `wait_ms` waits for them |
| `load_program_file` | Create or update programs from an HCL file, like `hxe program create` |
| `server_stats` | Request counts and latencies of the server's endpoints |

Programs are referred to by ID or name. `load_program_file` reads the file on the machine running
`hxe mcp`.
