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
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/rangertaha/hxe/internal/client"
	"github.com/rangertaha/hxe/internal/config"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/urfave/cli/v3"
)

// hxeClient is connected in programCmd's Before hook.
var hxeClient *client.Client

var programCmd = &cli.Command{
	Name:    "program",
	Aliases: []string{"p", "prog"},
	Usage:   "Manage programs",
	Flags:   clientFlags(),
	Before:  connect,
	After:   disconnect,
	Action: func(ctx context.Context, cmd *cli.Command) error {
		cli.ShowSubcommandHelpAndExit(cmd, 1)
		return nil
	},
	Commands: []*cli.Command{
		{
			Name:  "list",
			Usage: "List all programs and their status",
			Flags: []cli.Flag{
				&cli.BoolFlag{Name: "all", Aliases: []string{"a"}, Usage: "List the programs on every node in the cluster"},
			},
			Action: func(ctx context.Context, cmd *cli.Command) error {
				if cmd.Bool("all") {
					progs, err := hxeClient.Programs.ListAll()
					if err != nil && len(progs) == 0 {
						return err
					}
					printList(progs, true)
					return err
				}
				resp, err := hxeClient.Programs.List()
				if err = check(resp, err); err != nil {
					return err
				}
				printList(resp.Programs, false)
				return nil
			},
		},
		refCommand("get", "Show a program", (*pclient.Client).Get),
		fileCommand("create", "Add the programs defined in an HCL file", (*pclient.Client).Create),
		fileCommand("update", "Update the programs defined in an HCL file", (*pclient.Client).Update),
		refCommand("delete", "Stop and delete a program", (*pclient.Client).Delete),
		refCommand("start", "Start a program", (*pclient.Client).Start),
		refCommand("stop", "Stop a program", (*pclient.Client).Stop),
		refCommand("restart", "Restart a program", (*pclient.Client).Restart),
		logsCmd,
		sendCmd,
		eventsCmd,
		statsCmd,
	},
}

var logsCmd = &cli.Command{
	Name:      "logs",
	Aliases:   []string{"tail"},
	Usage:     "Show a program's recent output, and follow it with -f",
	ArgsUsage: "<[node:]id|name>",
	Flags: []cli.Flag{
		&cli.IntFlag{Name: "lines", Aliases: []string{"n"}, Value: 50, Usage: "Lines of history to show (0 for all buffered)"},
		&cli.BoolFlag{Name: "follow", Aliases: []string{"f"}, Usage: "Keep streaming new output"},
		&cli.BoolFlag{Name: "stream", Usage: "Prefix lines with their stream (stdout/stderr)"},
	},
	Action: func(ctx context.Context, cmd *cli.Command) error {
		c, ref, err := hxeClient.Programs.Target(cmd.Args().First())
		if err != nil {
			return err
		}

		// Resolve the ID first so we can subscribe before reading history,
		// then skip lines already printed.
		resp, err := c.Get(ref)
		if err = check(resp, err); err != nil {
			return err
		}
		id := resp.Programs[0].ID
		print := func(l models.Line) {
			out := os.Stdout
			if l.Stream == models.Stderr {
				out = os.Stderr
			}
			if cmd.Bool("stream") {
				fmt.Fprintf(out, "%s %s\n", l.Stream, l.Text)
				return
			}
			fmt.Fprintln(out, l.Text)
		}

		live := make(chan models.Line, 1024)
		if cmd.Bool("follow") {
			sub, err := c.Follow(models.IDString(id), func(l models.Line) { live <- l })
			if err != nil {
				return err
			}
			defer func() { _ = sub.Unsubscribe() }()
		}

		resp, err = c.Tail(&models.Program{ID: id}, cmd.Int("lines"), 0)
		if err = check(resp, err); err != nil {
			return err
		}
		var last uint64
		for _, l := range resp.Lines {
			print(l)
			last = l.Seq
		}
		if !cmd.Bool("follow") {
			return nil
		}

		ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case l := <-live:
				if l.Seq > last {
					print(l)
					last = l.Seq
				}
			}
		}
	},
}

var sendCmd = &cli.Command{
	Name:      "send",
	Usage:     "Send text to a program's stdin (from args, or line by line from stdin)",
	ArgsUsage: "<[node:]id|name> [text...]",
	Flags: []cli.Flag{
		&cli.BoolFlag{Name: "no-newline", Aliases: []string{"N"}, Usage: "Do not append a newline"},
	},
	Action: func(ctx context.Context, cmd *cli.Command) error {
		c, ref, err := hxeClient.Programs.Target(cmd.Args().First())
		if err != nil {
			return err
		}
		nl := "\n"
		if cmd.Bool("no-newline") {
			nl = ""
		}
		send := func(text string) error {
			resp, err := c.Input(ref, text+nl)
			return check(resp, err)
		}

		if cmd.Args().Len() > 1 {
			return send(strings.Join(cmd.Args().Slice()[1:], " "))
		}
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if err := send(scanner.Text()); err != nil {
				return err
			}
		}
		return scanner.Err()
	},
}

var eventsCmd = &cli.Command{
	Name:      "events",
	Usage:     "Stream program state changes",
	ArgsUsage: "[[node:]id|name]",
	Flags: []cli.Flag{
		&cli.BoolFlag{Name: "all", Aliases: []string{"a"}, Usage: "Stream the events of every node in the cluster"},
	},
	Action: func(ctx context.Context, cmd *cli.Command) error {
		id, c := "*", hxeClient.Programs
		if cmd.Bool("all") {
			c = c.On("*")
		}
		if arg := cmd.Args().First(); arg != "" {
			var ref *models.Program
			var err error
			if c, ref, err = hxeClient.Programs.Target(arg); err != nil {
				return err
			}
			resp, err := c.Get(ref)
			if err = check(resp, err); err != nil {
				return err
			}
			id = models.IDString(resp.Programs[0].ID)
		}

		sub, err := c.Events(id, func(ev models.Event) {
			name := ev.Program
			if cmd.Bool("all") {
				name = ev.Node + ":" + name
			}
			line := fmt.Sprintf("%s  %-20s %-9s", time.UnixMilli(ev.Time).Format(time.DateTime), name, ev.State)
			if ev.PID != 0 {
				line += fmt.Sprintf(" pid=%d", ev.PID)
			}
			if ev.State == models.StateExited || ev.State == models.StateFailed {
				line += fmt.Sprintf(" code=%d", ev.ExitCode)
			}
			if ev.Restarts > 0 {
				line += fmt.Sprintf(" restarts=%d", ev.Restarts)
			}
			if ev.Error != "" {
				line += " error=" + strconv.Quote(ev.Error)
			}
			fmt.Println(line)
		})
		if err != nil {
			return err
		}
		defer func() { _ = sub.Unsubscribe() }()

		ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		<-ctx.Done()
		return nil
	},
}

var statsCmd = &cli.Command{
	Name:  "stats",
	Usage: "Show request statistics for the program endpoints",
	Action: func(ctx context.Context, cmd *cli.Command) error {
		resp, err := hxeClient.Programs.Stats()
		if err = check(resp, err); err != nil {
			return err
		}
		printStats(resp.Endpoints)
		return nil
	},
}

type programCall func(*pclient.Client, *models.Program) (*models.Response, error)

// refCommand builds a command that takes program IDs or names.
func refCommand(name, usage string, call programCall) *cli.Command {
	return &cli.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "<[node:]id|name>...",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return errors.New("at least one program ID or name is required")
			}
			var errs []error
			for _, arg := range cmd.Args().Slice() {
				c, ref, err := hxeClient.Programs.Target(arg)
				if err == nil {
					var resp *models.Response
					resp, err = call(c, ref)
					if err = check(resp, err); err == nil {
						printDetail(resp.Programs)
					}
				}
				if err != nil {
					errs = append(errs, fmt.Errorf("%s %s: %w", name, arg, err))
				}
			}
			return errors.Join(errs...)
		},
	}
}

// fileCommand builds a command that sends every program in an HCL file.
func fileCommand(name, usage string, call programCall) *cli.Command {
	return &cli.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "<file.hcl>",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			file := cmd.Args().First()
			if file == "" {
				return errors.New("a program file is required")
			}
			programs, err := config.LoadProgramConfig(file)
			if err != nil {
				return err
			}

			var errs []error
			for _, prog := range programs {
				resp, err := call(hxeClient.Programs, prog)
				if err = check(resp, err); err != nil {
					errs = append(errs, fmt.Errorf("%s %s: %w", name, prog.Name, err))
					continue
				}
				fmt.Printf("%s: %s\n", prog.Name, resp.Status.Message)
			}
			return errors.Join(errs...)
		},
	}
}

// check turns a failed request or a non-success status into an error.
func check(resp *models.Response, err error) error {
	if err != nil {
		return err
	}
	return resp.Err()
}

// clientFlags are the connection flags of every command that talks to a
// server.
func clientFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "config", Aliases: []string{"c"}, Usage: "Client configuration from `FILE`"},
		&cli.StringFlag{Name: "profile", Aliases: []string{"p"}, Value: "default", Usage: "Client profile to use"},
		&cli.StringFlag{Name: "url", Usage: "Server URL, e.g. nats://127.0.0.1:3143"},
		&cli.StringFlag{Name: "username", Aliases: []string{"u"}, Usage: "Username for authentication"},
		&cli.StringFlag{Name: "password", Usage: "Password for authentication"},
		&cli.DurationFlag{Name: "timeout", Value: 10 * time.Second, Usage: "Timeout for requests"},
		&cli.StringFlag{Name: "node", Usage: "Cluster node to manage (default: the one connected to)"},
	}
}

// connect is a Before hook that connects hxeClient using clientFlags.
func connect(ctx context.Context, cmd *cli.Command) (context.Context, error) {
	conf, err := clientConfig(ctx, cmd)
	if err != nil {
		return ctx, err
	}
	if hxeClient, err = client.New(conf); err != nil {
		return ctx, err
	}
	if node := cmd.String("node"); node != "" {
		if !models.ValidNode(node) {
			return ctx, fmt.Errorf("invalid node name %q", node)
		}
		hxeClient.Programs = hxeClient.Programs.On(node)
	}
	return ctx, nil
}

var nodesCmd = &cli.Command{
	Name:   "nodes",
	Usage:  "List the hxe servers in the cluster",
	Flags:  clientFlags(),
	Before: connect,
	After:  disconnect,
	Action: func(ctx context.Context, cmd *cli.Command) error {
		nodes, err := hxeClient.Programs.Nodes()
		if err != nil {
			return err
		}
		printNodes(nodes, hxeClient.Programs.On("").Node())
		return nil
	},
}

func disconnect(ctx context.Context, cmd *cli.Command) error {
	if hxeClient != nil {
		hxeClient.Close()
	}
	return nil
}

// clientConfig loads the client profile from --config, or from the
// default client.hcl, then applies flags.
func clientConfig(ctx context.Context, cmd *cli.Command) (*config.Client, error) {
	opts := []func(*config.ClientConfig) error{}
	if cmd.String("config") == "" {
		opts = append(opts, config.ClientDefaultOptions())
	}
	opts = append(opts,
		config.ClientProfileOpts(cmd.String("profile")),
		config.ClientCliOpts(ctx, cmd),
	)
	return config.NewClientConfig(opts...)
}
