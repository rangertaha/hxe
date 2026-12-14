/*
 * HXE - Host-based Process Execution Engine
 * Copyright (C) 2025 Rangertaha <rangertaha@gmail.com>
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package main

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/hxe/internal/mcpserver"
	"github.com/urfave/cli/v3"
)

var mcpCmd = &cli.Command{
	Name:  "mcp",
	Usage: "Serve the Model Context Protocol on stdio, so AI agents can manage programs",
	Description: `Runs an MCP server over stdin/stdout that connects to an hxe server like the
CLI does. Register it with an MCP client, for example:

  claude mcp add hxe -- hxe mcp
  claude mcp add hxe -- hxe mcp --profile prod

Agents get the same operations as "hxe program": list, get, create, update,
delete, start, stop, restart, send input, read output, load files and stats.`,
	Flags:  clientFlags(),
	Before: connect,
	After:  disconnect,
	Action: func(ctx context.Context, cmd *cli.Command) error {
		return mcpserver.New(hxeClient.Programs).Run(ctx, &mcp.StdioTransport{})
	},
}
