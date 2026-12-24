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

// Package e2e runs the real hxe binary: a server, its shims and every CLI
// command. Run it with "make e2e", which also adds up the coverage.
package e2e

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hxe is the binary under test, built with -cover.
var hxe string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "hxe")
	if err != nil {
		panic(err)
	}
	hxe = filepath.Join(dir, "hxe")
	build := exec.Command("go", "build", "-cover", "-coverpkg=github.com/rangertaha/hxe/cmd/...,github.com/rangertaha/hxe/internal/...", "-o", hxe, "../cmd/hxe")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building hxe: %v\n%s", err, out)
		os.Exit(1)
	}
	// The binaries write their coverage here when they exit.
	if os.Getenv("GOCOVERDIR") == "" {
		cover := filepath.Join(dir, "cover")
		_ = os.Mkdir(cover, 0o755)
		_ = os.Setenv("GOCOVERDIR", cover)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// node is one hxe server and the home directory its CLI runs in.
type node struct {
	t    *testing.T
	home string
	port int
	cmd  *exec.Cmd
	log  *bytes.Buffer
	args []string // client flags added to every command
}

const agentHCL = `
banner = false
server "hxe" {
  host    = "127.0.0.1"
  port    = %d
  metrics = "off"
  %s
}
service "programs" {
  metrics_interval = "100ms"
  %s
}
`

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// newNode writes the config of a server. Programs are stopped with it at the
// end of the test.
func newNode(t *testing.T, server, service string) *node {
	t.Helper()
	n := &node{t: t, home: t.TempDir(), port: freePort(t)}
	n.write("agent.hcl", fmt.Sprintf(agentHCL, n.port, server, service))
	n.args = []string{"--url", fmt.Sprintf("nats://127.0.0.1:%d", n.port)}
	return n
}

func startNode(t *testing.T) *node {
	t.Helper()
	n := newNode(t, "", "")
	n.start()
	return n
}

func (n *node) write(name, content string) string {
	n.t.Helper()
	path := filepath.Join(n.home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		n.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		n.t.Fatal(err)
	}
	return path
}

func (n *node) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, hxe, args...)
	cmd.Dir = n.home
	cmd.Env = append(os.Environ(), "HOME="+n.home, "XDG_CONFIG_HOME="+n.home+"/config", "TERM=xterm-256color")
	return cmd
}

func (n *node) start() {
	n.t.Helper()
	n.log = &bytes.Buffer{}
	n.cmd = n.command(context.Background(), "server", "--config", "agent.hcl")
	n.cmd.Stderr = n.log
	if err := n.cmd.Start(); err != nil {
		n.t.Fatal(err)
	}
	cmd := n.cmd
	n.t.Cleanup(func() {
		if n.cmd == cmd && cmd.ProcessState == nil {
			n.deleteAll()
			n.stop(syscall.SIGTERM)
		}
	})
	n.waitFor("the server", func() bool { return n.run("nodes").code == 0 })
}

// stop ends the server with sig and waits for it.
func (n *node) stop(sig os.Signal) {
	n.t.Helper()
	if err := n.cmd.Process.Signal(sig); err != nil {
		n.t.Fatal(err)
	}
	err := n.cmd.Wait()
	if sig != syscall.SIGKILL && err != nil {
		n.t.Errorf("server: %v\n%s", err, n.log)
	}
}

func (n *node) deleteAll() {
	for _, m := range regexp.MustCompile(`(?m)^\| +(\d+) \|`).FindAllStringSubmatch(n.run("list").out, -1) {
		n.run("delete", m[1])
	}
}

type result struct {
	out, err string
	code     int
}

// run runs "hxe program <args>", or another command when the first argument
// is one.
func (n *node) run(args ...string) result {
	n.t.Helper()
	return n.runInput("", args...)
}

func (n *node) runInput(stdin string, args ...string) result {
	n.t.Helper()
	switch args[0] {
	case "nodes", "mcp", "tui":
		args = append(append([]string{args[0]}, n.args...), args[1:]...)
	default:
		args = append(append([]string{"program"}, n.args...), args...)
	}
	return n.raw(stdin, args...)
}

// raw runs hxe with exactly args.
func (n *node) raw(stdin string, args ...string) result {
	n.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := n.command(ctx, args...)
	var out, errb bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		n.t.Fatal(err)
	}
	return result{out.String(), errb.String(), cmd.ProcessState.ExitCode()}
}

// ok runs a command that has to succeed and returns its output.
func (n *node) ok(args ...string) string {
	n.t.Helper()
	r := n.run(args...)
	if r.code != 0 {
		n.t.Fatalf("hxe %s: exit %d\n%s%s", strings.Join(args, " "), r.code, r.out, r.err)
	}
	return r.out
}

// fails runs a command that has to fail with an error containing want.
func (n *node) fails(want string, args ...string) {
	n.t.Helper()
	r := n.run(args...)
	if r.code != 1 || !strings.Contains(r.err, want) {
		n.t.Errorf("hxe %s: exit %d, error %q, want exit 1 and %q", strings.Join(args, " "), r.code, r.err, want)
	}
}

func (n *node) create(hcl string) {
	n.t.Helper()
	n.ok("create", n.write("programs.hcl", hcl))
}

// property reads a row of "hxe program get".
func (n *node) property(program, name string) string {
	n.t.Helper()
	m := regexp.MustCompile(`(?m)^\| ` + name + ` +\| (.*?) *\|$`).FindStringSubmatch(n.ok("get", program))
	if m == nil {
		n.t.Fatalf("%s has no %s", program, name)
	}
	return m[1]
}

func (n *node) waitStatus(program, want string) {
	n.t.Helper()
	n.waitFor(program+" to be "+want, func() bool { return n.property(program, "Status") == want })
}

func (n *node) waitFor(what string, cond func() bool) {
	n.t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if cond() {
			return
		}
	}
	n.t.Fatalf("timed out waiting for %s\n%s", what, n.log)
}

// stream runs a command that doesn't end by itself, like "logs -f".
type stream struct {
	n   *node
	cmd *exec.Cmd
	out *syncBuffer
}

func (n *node) stream(args ...string) *stream {
	n.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	n.t.Cleanup(cancel)
	s := &stream{n: n, out: &syncBuffer{}}
	s.cmd = n.command(ctx, append(append([]string{"program"}, n.args...), args...)...)
	s.cmd.Stdout, s.cmd.Stderr = s.out, s.out
	if err := s.cmd.Start(); err != nil {
		n.t.Fatal(err)
	}
	return s
}

func (s *stream) waitFor(want string) {
	s.n.t.Helper()
	s.n.waitFor(fmt.Sprintf("%q in %v", want, s.cmd.Args[1:]), func() bool { return strings.Contains(s.out.String(), want) })
}

// interrupt sends Ctrl-C, which has to end the command without an error.
func (s *stream) interrupt() {
	s.n.t.Helper()
	_ = s.cmd.Process.Signal(os.Interrupt)
	if err := s.cmd.Wait(); err != nil {
		s.n.t.Errorf("%v: %v\n%s", s.cmd.Args[1:], err, s.out)
	}
}
