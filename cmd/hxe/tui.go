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
	"strings"

	"github.com/rangertaha/hxe/internal/tui"
	"github.com/urfave/cli/v3"
)

var tuiCmd = &cli.Command{
	Name:  "tui",
	Usage: "Interactive view of programs: live metrics, logs and controls",
	Flags: append(clientFlags(), &cli.StringFlag{
		Name:    "theme",
		Usage:   "Color theme: " + strings.Join(tui.ThemeNames(), ", "),
		Value:   tui.ThemeNames()[0],
		Sources: cli.EnvVars("HXE_THEME"),
	}),
	Before: connect,
	After:  disconnect,
	Action: func(ctx context.Context, cmd *cli.Command) error {
		return tui.Run(ctx, hxeClient.Programs, hxeClient.Config.Url, cmd.String("theme"))
	},
}
