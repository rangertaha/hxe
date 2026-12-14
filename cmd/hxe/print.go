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
	"fmt"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"os"
	"strings"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

// printDetail prints each program as a property/value table.
func printDetail(progs []*models.Program) {
	if len(progs) == 0 {
		fmt.Println("No program found")
		return
	}
	for _, p := range progs {
		t := table.NewWriter()
		t.SetOutputMirror(os.Stdout)
		t.AppendHeader(table.Row{"Property", "Value"})
		t.AppendRows([]table.Row{
			{"ID", p.ID},
			{"Name", p.Name},
			{"Description", p.Desc},
			{"Status", status(p)},
			{"PID", pid(p)},
			{"Restarts", p.Restarts},
			{"Enabled", p.Enabled},
			{"Autostart", p.Autostart},
			{"Retries", p.Retries},
			{"Directory", p.Dir},
			{"User", p.User},
			{"Group", p.Group},
			{"PreExec", p.PreExec},
			{"Exec", p.Exec},
			{"PostExec", p.PostExec},
			{"Args", strings.Join(p.Args, " ")},
			{"Created", timestamp(p.Created)},
			{"Updated", timestamp(p.Updated)},
		})
		if m := p.Metrics; m != nil {
			t.AppendSeparator()
			t.AppendRows([]table.Row{
				{"Started", timestampMs(m.StartedAt)},
				{"Uptime", (time.Duration(m.UptimeMs) * time.Millisecond).String()},
				{"CPU", fmt.Sprintf("%.1f%% (%s total)", m.CPUPercent, time.Duration(m.CPUTimeMs)*time.Millisecond)},
				{"Memory", bytesHuman(m.RSSBytes)},
				{"Starts", m.Starts},
				{"Stdout", bytesHuman(m.StdoutBytes)},
				{"Stderr", bytesHuman(m.StderrBytes)},
				{"Stdin", bytesHuman(m.StdinBytes)},
				{"Spawn time", fmt.Sprintf("%.1fms", m.StartMs)},
			})
		}
		t.Render()
	}
}

// printList prints programs as one table, one row each.
// printList prints programs as a table, with a node column when withNode.
func printList(progs []*models.Program, withNode bool) {
	if len(progs) == 0 {
		fmt.Println("No programs found")
		return
	}
	trim := func(n int) text.Transformer {
		return func(val interface{}) string { return text.Trim(fmt.Sprint(val), n) }
	}

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.SetColumnConfigs([]table.ColumnConfig{
		{Name: "Name", WidthMax: 24},
		{Name: "Command", Transformer: trim(30)},
	})
	header := table.Row{"#", "Name", "Status", "PID", "CPU", "Mem", "Uptime", "Command", "Autostart", "Enabled"}
	if withNode {
		header = append(table.Row{"Node"}, header...)
	}
	t.AppendHeader(header)
	for _, p := range progs {
		cpu, mem, up := "-", "-", "-"
		if m := p.Metrics; m != nil && p.PID != 0 {
			cpu = fmt.Sprintf("%.1f%%", m.CPUPercent)
			mem = bytesHuman(m.RSSBytes)
			up = (time.Duration(m.UptimeMs) * time.Millisecond).Truncate(time.Second).String()
		}
		row := table.Row{p.ID, p.Name, status(p), pid(p), cpu, mem, up, strings.Join(strings.Fields(p.Exec), " "), p.Autostart, p.Enabled}
		if withNode {
			row = append(table.Row{p.Node}, row...)
		}
		t.AppendRow(row)
	}
	footer := table.Row{"TOTAL", len(progs)}
	if withNode {
		footer = table.Row{"TOTAL", "", len(progs)}
	}
	t.AppendFooter(footer)
	t.Render()
}

func status(p *models.Program) string {
	if p.Status == "" {
		return models.StateStopped
	}
	if p.Status == models.StateFailed || p.Status == models.StateExited {
		return fmt.Sprintf("%s (%d)", p.Status, p.ExitCode)
	}
	return p.Status
}

func pid(p *models.Program) string {
	if p.PID == 0 {
		return "-"
	}
	return fmt.Sprint(p.PID)
}

func timestamp(unix int64) string {
	if unix == 0 {
		return "-"
	}
	return time.Unix(unix, 0).Format(time.DateTime)
}

func timestampMs(ms int64) string {
	if ms == 0 {
		return "-"
	}
	return time.UnixMilli(ms).Format(time.DateTime)
}

func bytesHuman(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// printStats prints per-endpoint request statistics.
func printStats(eps []models.EndpointStats) {
	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"Endpoint", "Requests", "Errors", "Avg ms", "Max ms", "Total ms", "Last error"})
	for _, e := range eps {
		t.AppendRow(table.Row{e.Name, e.Requests, e.Errors,
			fmt.Sprintf("%.2f", e.AvgMs), fmt.Sprintf("%.2f", e.MaxMs), fmt.Sprintf("%.1f", e.TotalMs), e.LastError})
	}
	t.SortBy([]table.SortBy{{Name: "Endpoint"}})
	t.Render()
}

func printNodes(nodes []pclient.Node, current string) {
	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"Node", "Version", "ID", ""})
	for _, n := range nodes {
		mark := ""
		if n.Name == current {
			mark = "connected"
		}
		t.AppendRow(table.Row{n.Name, n.Version, n.ID, mark})
	}
	t.Render()
}
