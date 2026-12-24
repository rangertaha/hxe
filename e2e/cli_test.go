//go:build e2e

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

package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/creack/pty"
)

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func contains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

const echo = `
program "echo" {
  description = "Answers its stdin"
  exec        = "while read -r line; do echo \"you said: $line\"; echo \"err: $line\" >&2; done"
  enabled     = true
}
`

func TestProgramCommands(t *testing.T) {
	t.Parallel()
	n := startNode(t)
	contains(t, n.ok("list"), "No programs found")

	n.create(echo + `
program "off" {
  exec = "sleep 60"
}
`)
	contains(t, n.ok("list"), "echo", "off", "stopped", "TOTAL")
	contains(t, n.ok("get", "echo"), "Answers its stdin", "| PID ")
	n.fails("off", "start", "off") // not enabled

	contains(t, n.ok("start", "echo"), "echo")
	n.waitStatus("echo", "running")
	contains(t, n.ok("list"), "running", "iB", "%")
	pid := n.property("echo", "PID")

	n.ok("send", "echo", "one", "two")
	if r := n.runInput("three\nfour\n", "send", "echo"); r.code != 0 {
		t.Fatal(r.err)
	}
	n.ok("send", "--no-newline", "echo", "fi")
	n.ok("send", "1", "ve") // by ID
	n.waitFor("the output", func() bool { return strings.Contains(n.ok("logs", "echo"), "you said: five") })
	contains(t, n.ok("logs", "echo"), "you said: one two\n", "you said: three\n", "you said: four\n")
	if got := n.ok("logs", "-n", "1", "--stream", "echo"); strings.Count(got, "\n") > 1 {
		t.Errorf("logs -n 1 printed %q", got)
	}
	contains(t, n.ok("logs", "--stream", "echo"), "stdout you said: one two")
	contains(t, n.run("logs", "echo").err, "err: one two")

	follow := n.stream("logs", "-f", "echo")
	follow.waitFor("you said: five")
	n.ok("send", "echo", "live")
	follow.waitFor("you said: live")
	follow.interrupt()

	n.ok("restart", "echo")
	n.waitStatus("echo", "running")
	if n.property("echo", "PID") == pid {
		t.Error("restart kept the PID")
	}

	n.ok("update", n.write("programs.hcl", strings.Replace(echo, "Answers its stdin", "Changed", 1)))
	contains(t, n.ok("get", "echo"), "Changed")

	n.ok("stop", "echo")
	n.waitStatus("echo", "stopped")
	contains(t, n.ok("stats"), "ENDPOINT", "| restart ", "program is disabled")
	n.ok("delete", "echo", "off")
	contains(t, n.ok("list"), "No programs found")
}

func TestEvents(t *testing.T) {
	t.Parallel()
	n := startNode(t)
	n.create(`
program "flaky" {
  exec    = "sleep 0.2; exit 3"
  enabled = true
  retries = 1
}
program "broken" {
  exec    = "true"
  preExec = "exit 4"
  enabled = true
}
program "done" {
  exec    = "true"
  enabled = true
}
`)
	all, one, every := n.stream("events"), n.stream("events", "flaky"), n.stream("events", "--all")
	// A subscription makes no sound, so send events until each one has some.
	for _, s := range []*stream{all, every} {
		n.waitFor("events", func() bool { n.run("start", "done"); return strings.Contains(s.out.String(), "done") })
	}
	n.waitFor("events of flaky", func() bool { n.run("start", "flaky"); return strings.Contains(one.out.String(), "flaky") })
	n.waitStatus("flaky", "failed (3)")
	n.run("start", "broken")
	all.waitFor("error=")
	one.waitFor("restarts=1")
	one.waitFor("code=3")
	every.waitFor(":flaky")
	if strings.Contains(one.out.String(), "done") {
		t.Errorf("events flaky has other programs:\n%s", one.out)
	}
	for _, s := range []*stream{all, one, every} {
		s.interrupt()
	}
}

// Programs keep running without the server, and the next one finds them.
func TestServerRestart(t *testing.T) {
	t.Parallel()
	for name, sig := range map[string]os.Signal{"stopped": syscall.SIGTERM, "killed": syscall.SIGKILL} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			n := startNode(t)
			n.create(echo + `
program "auto" {
  exec      = "sleep 60"
  enabled   = true
  autostart = true
}
program "short" {
  exec    = "sleep 1; echo finished; exit 5"
  enabled = true
}
`)
			n.ok("start", "echo", "short")
			n.waitStatus("echo", "running")
			pid := n.property("echo", "PID")
			n.ok("send", "echo", "before")

			n.stop(sig)
			if r := n.run("--timeout", "1s", "list"); r.code != 1 || r.err == "" {
				t.Errorf("list without a server: exit %d, %q", r.code, r.err)
			}
			n.start()

			if got := n.property("echo", "PID"); got != pid {
				t.Errorf("echo has PID %s after the restart, want %s", got, pid)
			}
			n.ok("send", "echo", "after")
			n.waitFor("the output", func() bool { return strings.Contains(n.ok("logs", "echo"), "you said: after") })
			contains(t, n.ok("logs", "echo"), "you said: before")
			n.waitStatus("auto", "running")
			n.waitStatus("short", "failed (5)")
			contains(t, n.ok("logs", "short"), "finished")
		})
	}
}

func TestStopOnExit(t *testing.T) {
	t.Parallel()
	n := newNode(t, "", "stop_on_exit = true")
	n.start()
	n.create(echo)
	n.ok("start", "echo")
	n.waitStatus("echo", "running")
	var pid int
	if _, err := fmt.Sscan(n.property("echo", "PID"), &pid); err != nil {
		t.Fatal(err)
	}
	n.stop(syscall.SIGTERM)
	n.waitFor("echo to end", func() bool { return syscall.Kill(pid, 0) != nil })
}

func TestCluster(t *testing.T) {
	t.Parallel()
	route := freePort(t)
	a := newNode(t, fmt.Sprintf("node = \"a\"\n cluster {\n host = \"127.0.0.1\"\n port = %d\n }", route), "")
	b := newNode(t, fmt.Sprintf("node = \"b\"\n cluster {\n host = \"127.0.0.1\"\n port = %d\n routes = [\"nats://127.0.0.1:%d\"]\n }", freePort(t), route), "")
	a.start()
	b.start()
	a.waitFor("both nodes", func() bool {
		out := a.ok("nodes")
		return strings.Contains(out, "| a ") && strings.Contains(out, "| b ")
	})
	contains(t, a.ok("nodes"), "connected")
	b.create(echo)

	contains(t, a.ok("list", "--all"), "| b ", "echo")
	contains(t, a.ok("list"), "No programs found")
	a.ok("start", "b:echo")
	b.waitStatus("echo", "running")
	contains(t, a.ok("--node", "b", "list"), "echo")
	a.ok("send", "b:echo", "hi")
	a.waitFor("the output", func() bool { return strings.Contains(a.ok("logs", "b:echo"), "you said: hi") })
}

func TestErrors(t *testing.T) {
	t.Parallel()
	n := startNode(t)
	for _, cmd := range []string{"get", "start", "stop", "restart", "delete", "logs", "events"} {
		n.fails("not found", cmd, "nope")
	}
	n.fails("required", "get")
	n.fails("required", "create")
	n.fails("missing.hcl does not exist", "create", "missing.hcl")
	n.fails("bad.hcl", "create", n.write("bad.hcl", `program "x" {`))
	n.fails("invalid node name", "--node", "a b", "list")
	n.fails("invalid node name", "get", "a b:x")
	n.fails("invalid node name", "logs", "a b:x")
	n.fails("invalid node name", "send", "a b:x", "hi")
	n.fails("invalid node name", "events", "a b:x")
	n.fails("not found", "send", "nope", "hi")
	if r := n.runInput("hi\n", "send", "nope"); r.code != 1 {
		t.Errorf("send from stdin to a missing program: exit %d", r.code)
	}
	n.create(echo)
	n.fails("echo", "create", n.write("programs.hcl", echo)) // it exists
	n.fails("not running", "send", "echo", "hi")

	for want, args := range map[string][]string{
		`profile "nope" not found`: {"program", "--profile", "nope", "list"},
		"error parsing config":     {"program", "--config", n.write("client.hcl", "client {"), "list"},
		"does not exist":           {"server", "--config", "missing.hcl"},
		"error parsing":            {"server", "--config", n.write("server.hcl", "server {")},
		"Host eXecution Engine":    {},
		"Manage programs":          append([]string{"program"}, n.args...),
	} {
		if r := n.raw("", args...); r.code != 1 || !strings.Contains(strings.ToLower(r.out+r.err), strings.ToLower(want)) {
			t.Errorf("hxe %v: exit %d, %q, want exit 1 and %q", args, r.code, r.out+r.err, want)
		}
	}
	// The port is taken.
	if r := n.raw("", "--debug", "server", "--config", "agent.hcl"); r.code != 1 {
		t.Errorf("second server on the same port: exit %d", r.code)
	}
}

// A server with a wrong config doesn't start, and says why.
func TestBadServerConfig(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ server, service, more, want string }{
		"service":   {more: `service "nope" {}`, want: "nope"},
		"attribute": {service: "colour = 1", want: "colour"},
		"interval":  {service: `metrics_interval = "soon"`, want: "metrics_interval"},
		"node":      {server: `node = "a b"`, want: "a b"},
		"route":     {server: "cluster {\n routes = [\"nowhere\"]\n }", want: "cluster route"},
		"data":      {more: `data = "agent.hcl/data"`, want: "data directory"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			n := &node{t: t, home: t.TempDir(), port: freePort(t)}
			conf := fmt.Sprintf(agentHCL, n.port, tt.server, tt.service)
			if name == "interval" {
				conf = strings.Replace(conf, `metrics_interval = "100ms"`, "", 1)
			}
			n.write("agent.hcl", conf+tt.more+"\n")
			if r := n.raw("", "server", "--config", "agent.hcl"); r.code != 1 || !strings.Contains(r.err, tt.want) {
				t.Errorf("exit %d, %q, want exit 1 and %q", r.code, r.err, tt.want)
			}
		})
	}
}

// Everything a program block can set, except user and group, which need root.
func TestProgramSettings(t *testing.T) {
	t.Parallel()
	n := newNode(t, "debug = true", "")
	n.start()
	n.write("bin/greet", "#!/bin/sh\necho \"$GREETING $1 from $(basename \"$PWD\")\"\n")
	if err := os.Chmod(n.home+"/bin/greet", 0o755); err != nil {
		t.Fatal(err)
	}
	n.write("work/file", "")
	n.create(`
program "greet" {
  exec     = "greet"
  args     = ["you"]
  env      = { GREETING = "hello" }
  path     = "` + n.home + `/bin"
  pwd      = "work"
  preExec  = "touch pre"
  postExec = "touch post; exit 1"
  enabled  = true
}
program "stubborn" {
  exec    = "trap '' TERM; echo ready; while :; do sleep 0.1; done"
  enabled = true
}
`)
	n.ok("start", "greet", "stubborn")
	n.waitStatus("greet", "exited (0)")
	contains(t, n.ok("logs", "greet"), "hello you from work")
	for _, file := range []string{"work/pre", "work/post", "programs/logs/greet.log"} {
		n.waitFor(file, func() bool { _, err := os.Stat(n.home + "/" + file); return err == nil })
	}
	n.waitFor("stubborn to ignore SIGTERM", func() bool { return strings.Contains(n.ok("logs", "stubborn"), "ready") })
	n.run("--timeout", "20s", "stop", "stubborn") // SIGKILL after 10 seconds
	n.waitStatus("stubborn", "stopped")
}

func TestLogin(t *testing.T) {
	t.Parallel()
	n := newNode(t, "username = \"ann\"\n password = \"secret\"", "")
	url := n.args
	n.args = append(n.args, "--username", "ann", "--password", "secret")
	n.start()
	n.ok("list")
	for _, args := range [][]string{url, append(url[:2:2], "--username", "ann", "--password", "wrong")} {
		r := n.raw("", append(append([]string{"program"}, args...), "list")...)
		if r.code != 1 || !strings.Contains(strings.ToLower(r.err), "authorization") {
			t.Errorf("list with %v: exit %d, %q", args[2:], r.code, r.err)
		}
	}
}

// Without flags the config files are written on the first run.
func TestDefaultConfig(t *testing.T) {
	t.Parallel()
	n := startNode(t)
	n.write("config/hxe/client.hcl", fmt.Sprintf("client \"default\" {\n port = %d\n}\n", n.port))
	if r := n.raw("", "program", "list"); r.code != 0 || !strings.Contains(r.out, "No programs found") {
		t.Errorf("exit %d, %s%s", r.code, r.out, r.err)
	}
	if r := n.raw("", "--version"); r.code != 0 || !strings.Contains(r.out, "hxe version") {
		t.Errorf("exit %d, %s%s", r.code, r.out, r.err)
	}
}

func TestMCP(t *testing.T) {
	t.Parallel()
	n := startNode(t)
	cmd := n.command(t.Context(), append([]string{"mcp"}, n.args...)...)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 1<<20)
	id := 0
	request := func(method string, params any) string {
		t.Helper()
		id++
		msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		fmt.Fprintf(in, "%s\n", msg)
		if !lines.Scan() {
			t.Fatalf("no answer to %s", msg)
		}
		return lines.Text()
	}
	tool := func(name string, args map[string]any) string {
		t.Helper()
		return request("tools/call", map[string]any{"name": name, "arguments": args})
	}
	request("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "e2e", "version": "1"}})
	fmt.Fprintln(in, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)

	contains(t, request("tools/list", nil), "list_programs", "load_program_file", "server_stats")
	contains(t, tool("load_program_file", map[string]any{"path": n.write("programs.hcl", echo)}), "echo")
	contains(t, tool("start_program", map[string]any{"program": "echo"}), "echo")
	n.waitStatus("echo", "running")
	contains(t, tool("send_input", map[string]any{"program": "echo", "text": "hi"}), `"result"`)
	n.waitFor("the output", func() bool {
		return strings.Contains(tool("read_output", map[string]any{"program": "echo"}), "you said: hi")
	})
	contains(t, tool("list_programs", nil), "running")
	contains(t, tool("get_program", map[string]any{"program": "echo"}), "Answers its stdin")
	contains(t, tool("list_nodes", nil), `"name"`)
	contains(t, tool("server_stats", nil), "requests")
	contains(t, tool("restart_program", map[string]any{"program": "echo"}), "echo")
	contains(t, tool("stop_program", map[string]any{"program": "echo"}), "echo")
	contains(t, tool("create_program", map[string]any{"name": "new", "exec": "true"}), "new")
	contains(t, tool("update_program", map[string]any{"name": "new", "exec": "false"}), "false")
	contains(t, tool("load_program_file", map[string]any{"path": n.write("programs.hcl", echo), "update": true}), "echo")
	contains(t, tool("delete_program", map[string]any{"program": "new"}), "new")
	for name, args := range map[string]map[string]any{
		"get_program":       {"program": "nope"},
		"start_program":     {"program": "a b:x"},
		"stop_program":      {"program": "nope"},
		"restart_program":   {"program": "nope"},
		"delete_program":    {"program": "nope"},
		"send_input":        {"program": "echo", "text": "hi"}, // stopped
		"read_output":       {"program": "nope"},
		"create_program":    {"name": "echo", "exec": "true"}, // exists
		"update_program":    {"name": "nope", "exec": "true"},
		"load_program_file": {"path": "missing.hcl"},
	} {
		contains(t, tool(name, args), `"isError":true`)
	}

	in.Close() // the client is gone
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
}

func TestTUI(t *testing.T) {
	t.Parallel()
	n := startNode(t)
	n.create(echo)
	cmd := n.command(t.Context(), append([]string{"tui"}, n.args...)...)
	tty, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 140})
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	screen := &syncBuffer{}
	go func() {
		buf := make([]byte, 4096)
		for {
			k, err := tty.Read(buf)
			if err != nil {
				return
			}
			_, _ = screen.Write(buf[:k])
		}
	}()
	n.waitFor("echo on the screen", func() bool { return strings.Contains(screen.String(), "echo") })
	fmt.Fprint(tty, "s")
	n.waitStatus("echo", "running")
	fmt.Fprint(tty, "x")
	n.waitStatus("echo", "stopped")
	fmt.Fprint(tty, "q")
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
	if r := n.run("tui", "--theme", "nope"); r.code == 0 {
		t.Error("tui accepted an unknown theme")
	}
}
