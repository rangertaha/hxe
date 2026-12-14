package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nats-io/nats.go"
	"github.com/rangertaha/hxe/internal/agent"
	"github.com/rangertaha/hxe/internal/config"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/shim"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv(shim.EnvShim); dir != "" {
		if err := shim.Main(dir); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// session starts an hxe agent and an MCP client session connected to it.
func session(t *testing.T) *mcp.ClientSession {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "agent.hcl")
	os.WriteFile(file, []byte(`
banner = false
server "hxe" {
  node    = "box"
  port    = -1
  metrics = "off"
}
service "programs" {
  stop_on_exit = true
}
`), 0o644)
	cfg, err := config.NewAgentConfig(config.AgentFileOpts(file))
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	nc, err := nats.Connect(a.URL())
	if err != nil {
		t.Fatal(err)
	}
	server := New(pclient.New(nc, 5*time.Second))
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		nc.Close()
		cancel()
		<-done
	})
	return cs
}

// call invokes a tool and decodes its structured result into out.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out != nil && !res.IsError {
		data, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: decoding %s: %v", name, data, err)
		}
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestAgentWorkflow(t *testing.T) {
	cs := session(t)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 13 {
		t.Errorf("got %d tools, want 13", len(tools.Tools))
	}

	var created ProgramResult
	call(t, cs, "create_program", map[string]any{
		"name": "repl", "exec": `echo ready; while read -r l; do echo "you said $l"; done`,
	}, &created)
	if created.Program == nil || created.Program.ID == 0 {
		t.Fatalf("create: %+v", created)
	}

	var started ProgramResult
	call(t, cs, "start_program", map[string]any{"program": "repl"}, &started)
	if started.Program.Status != "running" {
		t.Fatalf("start: %+v", started.Program)
	}

	// Read output incrementally with the cursor.
	var out OutputResult
	call(t, cs, "read_output", map[string]any{"program": "repl", "wait_ms": 3000}, &out)
	if len(out.Lines) != 1 || out.Lines[0].Text != "ready" {
		t.Fatalf("first read: %+v", out)
	}
	cursor := out.NextAfter

	call(t, cs, "send_input", map[string]any{"program": "repl", "text": "hi"}, nil)
	call(t, cs, "read_output", map[string]any{"program": "repl", "after": cursor, "wait_ms": 3000}, &out)
	if len(out.Lines) != 1 || out.Lines[0].Text != "you said hi" {
		t.Fatalf("read after cursor: %+v", out)
	}
	cursor = out.NextAfter

	// Paging with a small limit returns every line, oldest first.
	for _, w := range []string{"a", "b", "c", "d", "e"} {
		call(t, cs, "send_input", map[string]any{"program": "repl", "text": w}, nil)
	}
	var paged []string
	for len(paged) < 5 {
		call(t, cs, "read_output", map[string]any{"program": "repl", "after": cursor, "lines": 2, "wait_ms": 3000}, &out)
		if len(out.Lines) == 0 || len(out.Lines) > 2 {
			t.Fatalf("page: %+v", out)
		}
		for _, l := range out.Lines {
			paged = append(paged, strings.TrimPrefix(l.Text, "you said "))
		}
		cursor = out.NextAfter
	}
	if got := strings.Join(paged, ""); got != "abcde" {
		t.Errorf("paged output = %q", got)
	}

	var list ProgramList
	call(t, cs, "list_programs", nil, &list)
	if len(list.Programs) != 1 || list.Programs[0].PID == 0 {
		t.Fatalf("list: %+v", list)
	}

	// Cluster tools on a single node.
	var nodes NodeList
	call(t, cs, "list_nodes", nil, &nodes)
	if nodes.Connected != "box" || len(nodes.Nodes) != 1 || nodes.Nodes[0].Name != "box" {
		t.Fatalf("list_nodes: %+v", nodes)
	}
	call(t, cs, "list_programs", map[string]any{"all": true}, &list)
	if len(list.Programs) != 1 || list.Programs[0].Node != "box" {
		t.Fatalf("list all: %+v", list)
	}
	var got ProgramResult
	call(t, cs, "get_program", map[string]any{"program": "box:repl"}, &got)
	if got.Program == nil || got.Program.Name != "repl" || got.Program.Node != "box" {
		t.Fatalf("get box:repl: %+v", got)
	}

	// Errors surface as tool errors the agent can read.
	res := call(t, cs, "start_program", map[string]any{"program": "repl"}, nil)
	if !res.IsError || !strings.Contains(text(res), "already running") {
		t.Errorf("double start: error=%v %q", res.IsError, text(res))
	}
	res = call(t, cs, "get_program", map[string]any{"program": "missing"}, nil)
	if !res.IsError || !strings.Contains(text(res), "not found") {
		t.Errorf("missing program: error=%v %q", res.IsError, text(res))
	}

	var stopped ProgramResult
	call(t, cs, "stop_program", map[string]any{"program": "repl"}, &stopped)
	if stopped.Program.Status != "stopped" {
		t.Errorf("stop: %+v", stopped.Program)
	}

	// Load a program file, like "hxe program create file.hcl".
	file := filepath.Join(t.TempDir(), "p.hcl")
	os.WriteFile(file, []byte(`program "job" {
  exec    = "echo done"
  enabled = true
}`), 0o644)
	var loaded LoadResult
	call(t, cs, "load_program_file", map[string]any{"path": file}, &loaded)
	if len(loaded.Results) != 1 || !strings.Contains(loaded.Results[0], "job: created") {
		t.Errorf("load: %+v", loaded)
	}

	var stats StatsResult
	call(t, cs, "server_stats", nil, &stats)
	if len(stats.Endpoints) == 0 {
		t.Error("no endpoint stats")
	}

	call(t, cs, "delete_program", map[string]any{"program": "repl"}, nil)
	call(t, cs, "list_programs", nil, &list)
	if len(list.Programs) != 1 || list.Programs[0].Name != "job" {
		t.Errorf("after delete: %+v", list)
	}
}
