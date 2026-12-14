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

	"github.com/rangertaha/hxe/internal"
	"github.com/rangertaha/hxe/internal/agent"
	"github.com/rangertaha/hxe/internal/config"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rs/zerolog"
	"github.com/urfave/cli/v3"
)

var serverCmd = &cli.Command{
	Name:        "server",
	Usage:       "Start the Hxe server",
	Description: `Start the Hxe server.`,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "config",
			Aliases: []string{"c"},
			Usage:   "Configuration from `FILE`",
		},
	},
	Action: func(ctx context.Context, cmd *cli.Command) error {
		conf, err := config.NewAgentConfig(config.AgentCliOpts(ctx, cmd))
		if err != nil {
			return err
		}
		if conf.Debug || cmd.Bool("debug") {
			log.SetGlobalLevel(zerolog.DebugLevel)
		} else {
			log.SetGlobalLevel(zerolog.InfoLevel)
		}
		if conf.Banner {
			internal.PrintBanner()
		}

		a, err := agent.New(conf)
		if err != nil {
			return err
		}
		return a.Run(ctx)
	},
}
