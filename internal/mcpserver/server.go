// Package mcpserver exposes hxe to AI agents over the Model Context
// Protocol. Every tool calls the same typed client the CLI uses, so an
// agent can do what a person at the terminal can.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/hxe/internal"
	"github.com/rangertaha/hxe/internal/config"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

const instructions = `hxe is a process manager. Programs are long-running services or short tasks
on this host, identified by numeric ID or by name.

Typical flow: list_programs to see what exists and its state, then start/stop/restart.
To watch a program, call read_output with after=0, then pass back next_after to get only
new lines; set wait_ms to wait for output instead of polling. send_input writes to the
program's stdin. Programs keep running when the hxe server restarts.

In a cluster of hxe servers, list_nodes shows them. Tools act on the server hxe mcp is
connected to; refer to a program on another node as node:name (or node:id), list every
node's programs with list_programs all=true, and pass node to create_program.`

// New returns an MCP server whose tools act through c.
func New(c *pclient.Client) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "hxe", Version: internal.VERSION},
		&mcp.ServerOptions{Instructions: instructions})
	t := &tools{c: c}

	mcp.AddTool(s, &mcp.Tool{Name: "list_programs", Description: "List all programs with their state, PID, CPU, memory and uptime.",
		Annotations: readOnly}, t.list)
	mcp.AddTool(s, &mcp.Tool{Name: "list_nodes", Description: "List the hxe servers (nodes) in the cluster, or just this one.",
		Annotations: readOnly}, t.nodes)
	mcp.AddTool(s, &mcp.Tool{Name: "get_program", Description: "Show one program's full definition, state and metrics.",
		Annotations: readOnly}, t.get)
	mcp.AddTool(s, &mcp.Tool{Name: "create_program", Description: "Define a new program. It is not started; call start_program."}, t.create)
	mcp.AddTool(s, &mcp.Tool{Name: "update_program", Description: "Replace a program's definition (matched by name). A running program keeps its old settings until restarted."}, t.update)
	mcp.AddTool(s, &mcp.Tool{Name: "delete_program", Description: "Stop a program if running and delete its definition.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(true)}}, t.delete)
	mcp.AddTool(s, &mcp.Tool{Name: "start_program", Description: "Start a program."}, t.start)
	mcp.AddTool(s, &mcp.Tool{Name: "stop_program", Description: "Stop a program (SIGTERM, then SIGKILL after its stop timeout)."}, t.stop)
	mcp.AddTool(s, &mcp.Tool{Name: "restart_program", Description: "Stop a program if running, then start it."}, t.restart)
	mcp.AddTool(s, &mcp.Tool{Name: "send_input", Description: "Write text to a running program's stdin."}, t.input)
	mcp.AddTool(s, &mcp.Tool{Name: "read_output", Description: "Read a program's recent stdout/stderr lines. Pass after=next_after from the previous call to get only new lines; wait_ms waits for new output.",
		Annotations: readOnly}, t.output)
	mcp.AddTool(s, &mcp.Tool{Name: "load_program_file", Description: "Create or update programs from an HCL program file on the machine running hxe mcp, like `hxe program create|update <file>`."}, t.load)
	mcp.AddTool(s, &mcp.Tool{Name: "server_stats", Description: "Request counts and latencies of the hxe server's endpoints.",
		Annotations: readOnly}, t.stats)
	return s
}

var readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true}

func ptr[T any](v T) *T { return &v }

type tools struct{ c *pclient.Client }

// Inputs and outputs

type Ref struct {
	Program string `json:"program" jsonschema:"program ID or name; node:name for a program on another cluster node"`
}

type ListArgs struct {
	All bool `json:"all,omitempty" jsonschema:"list the programs on every node in the cluster"`
}

type NodeList struct {
	Nodes     []pclient.Node `json:"nodes"`
	Connected string         `json:"connected" jsonschema:"the node hxe mcp is connected to"`
}

type Empty struct{}

type ProgramDef struct {
	Node        string            `json:"node,omitempty" jsonschema:"cluster node to put it on (default: the connected server)"`
	Name        string            `json:"name" jsonschema:"unique program name"`
	Exec        string            `json:"exec" jsonschema:"command to run, interpreted by /bin/sh"`
	Description string            `json:"description,omitempty"`
	Dir         string            `json:"dir,omitempty" jsonschema:"working directory"`
	User        string            `json:"user,omitempty" jsonschema:"run as this user (server must be root)"`
	Group       string            `json:"group,omitempty"`
	Args        []string          `json:"args,omitempty" jsonschema:"extra arguments appended to exec"`
	Env         map[string]string `json:"env,omitempty" jsonschema:"environment variables"`
	PreExec     string            `json:"pre_exec,omitempty" jsonschema:"command run before each start"`
	PostExec    string            `json:"post_exec,omitempty" jsonschema:"command run after each exit"`
	Autostart   bool              `json:"autostart,omitempty" jsonschema:"start when the server starts"`
	Disabled    bool              `json:"disabled,omitempty" jsonschema:"create disabled (cannot be started)"`
	Retries     int               `json:"retries,omitempty" jsonschema:"restarts after a non-zero exit"`
}

func (d ProgramDef) program() *models.Program {
	return &models.Program{
		Name: d.Name, Exec: d.Exec, Desc: d.Description, Dir: d.Dir, User: d.User, Group: d.Group,
		Args: d.Args, Env: d.Env, PreExec: d.PreExec, PostExec: d.PostExec,
		Autostart: d.Autostart, Enabled: !d.Disabled, Retries: d.Retries,
	}
}

type Program struct {
	Node        string          `json:"node,omitempty"`
	ID          uint            `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Exec        string          `json:"exec"`
	Status      string          `json:"status"`
	PID         int             `json:"pid,omitempty"`
	ExitCode    int             `json:"exit_code,omitempty"`
	Restarts    int             `json:"restarts,omitempty"`
	Enabled     bool            `json:"enabled"`
	Autostart   bool            `json:"autostart"`
	Metrics     *models.Metrics `json:"metrics,omitempty"`
}

func summarize(p *models.Program) Program {
	return Program{
		Node: p.Node, ID: p.ID, Name: p.Name, Description: p.Desc, Exec: p.Exec, Status: p.Status, PID: p.PID,
		ExitCode: p.ExitCode, Restarts: p.Restarts, Enabled: p.Enabled, Autostart: p.Autostart, Metrics: p.Metrics,
	}
}

type ProgramList struct {
	Programs []Program `json:"programs"`
	Errors   []string  `json:"errors,omitempty" jsonschema:"nodes that could not be listed"`
}

// Detail is a program's full definition plus its state.
type Detail struct {
	Program
	Dir      string            `json:"dir,omitempty"`
	User     string            `json:"user,omitempty"`
	Group    string            `json:"group,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	PreExec  string            `json:"pre_exec,omitempty"`
	PostExec string            `json:"post_exec,omitempty"`
	Retries  int               `json:"retries,omitempty"`
}

func detail(p *models.Program) *Detail {
	if p == nil {
		return nil
	}
	return &Detail{
		Program: summarize(p), Dir: p.Dir, User: p.User, Group: p.Group, Args: p.Args, Env: p.Env,
		PreExec: p.PreExec, PostExec: p.PostExec, Retries: p.Retries,
	}
}

type ProgramResult struct {
	Message string  `json:"message"`
	Program *Detail `json:"program,omitempty"`
}

type InputArgs struct {
	Program   string `json:"program" jsonschema:"program ID or name; node:name for a program on another cluster node"`
	Text      string `json:"text" jsonschema:"text to write"`
	NoNewline bool   `json:"no_newline,omitempty" jsonschema:"do not append a newline"`
}

type OutputArgs struct {
	Program string `json:"program" jsonschema:"program ID or name; node:name for a program on another cluster node"`
	Lines   int    `json:"lines,omitempty" jsonschema:"most lines to return (default 100): the newest, or with after, the oldest after the cursor"`
	After   uint64 `json:"after,omitempty" jsonschema:"only lines after this cursor (next_after of a previous call)"`
	WaitMs  int    `json:"wait_ms,omitempty" jsonschema:"wait up to this long for new lines (max 30000)"`
}

type OutputResult struct {
	Program   string        `json:"program"`
	Status    string        `json:"status"`
	Lines     []models.Line `json:"lines"`
	NextAfter uint64        `json:"next_after"`
}

type LoadArgs struct {
	Node   string `json:"node,omitempty" jsonschema:"cluster node to put them on (default: the connected server)"`
	Path   string `json:"path" jsonschema:"path of an HCL program file on the machine running hxe mcp"`
	Update bool   `json:"update,omitempty" jsonschema:"update existing programs instead of creating"`
}

type LoadResult struct {
	Results []string `json:"results"`
}

type StatsResult struct {
	Endpoints []models.EndpointStats `json:"endpoints"`
}

// Tool handlers

func check(resp *models.Response, err error) (*models.Response, error) {
	if err != nil {
		return nil, err
	}
	return resp, resp.Err()
}

func first(resp *models.Response) *models.Program {
	if len(resp.Programs) == 0 {
		return nil
	}
	return resp.Programs[0]
}

func (t *tools) list(ctx context.Context, _ *mcp.CallToolRequest, in ListArgs) (*mcp.CallToolResult, ProgramList, error) {
	out := ProgramList{Programs: []Program{}}
	var progs []*models.Program
	if in.All {
		var err error
		progs, err = t.c.ListAll()
		if err != nil {
			if len(progs) == 0 {
				return nil, ProgramList{}, err
			}
			// Some nodes answered: return what they have.
			out.Errors = strings.Split(err.Error(), "\n")
		}
	} else {
		resp, err := check(t.c.List())
		if err != nil {
			return nil, ProgramList{}, err
		}
		progs = resp.Programs
	}
	for _, p := range progs {
		out.Programs = append(out.Programs, summarize(p))
	}
	return nil, out, nil
}

func (t *tools) nodes(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, NodeList, error) {
	nodes, err := t.c.Nodes()
	if err != nil {
		return nil, NodeList{}, err
	}
	return nil, NodeList{Nodes: nodes, Connected: t.c.Node()}, nil
}

// on returns the client for node, or the default one when node is empty.
func (t *tools) on(node string) (*pclient.Client, error) {
	if node == "" {
		return t.c, nil
	}
	if !models.ValidNode(node) {
		return nil, fmt.Errorf("invalid node name %q", node)
	}
	return t.c.On(node), nil
}

type programCall func(*pclient.Client, *models.Program) (*models.Response, error)

// call runs a client action on a program reference.
func (t *tools) call(arg string, action programCall) (*mcp.CallToolResult, ProgramResult, error) {
	c, ref, err := t.c.Target(arg)
	if err != nil {
		return nil, ProgramResult{}, err
	}
	resp, err := check(action(c, ref))
	if err != nil {
		return nil, ProgramResult{}, err
	}
	return nil, ProgramResult{Message: resp.Status.Message, Program: detail(first(resp))}, nil
}

func (t *tools) get(ctx context.Context, _ *mcp.CallToolRequest, in Ref) (*mcp.CallToolResult, ProgramResult, error) {
	return t.call(in.Program, (*pclient.Client).Get)
}

func (t *tools) create(ctx context.Context, _ *mcp.CallToolRequest, in ProgramDef) (*mcp.CallToolResult, ProgramResult, error) {
	if in.Name == "" || in.Exec == "" {
		return nil, ProgramResult{}, errors.New("name and exec are required")
	}
	c, err := t.on(in.Node)
	if err != nil {
		return nil, ProgramResult{}, err
	}
	resp, err := check(c.Create(in.program()))
	if err != nil {
		return nil, ProgramResult{}, err
	}
	return nil, ProgramResult{Message: resp.Status.Message, Program: detail(first(resp))}, nil
}

func (t *tools) update(ctx context.Context, _ *mcp.CallToolRequest, in ProgramDef) (*mcp.CallToolResult, ProgramResult, error) {
	c, err := t.on(in.Node)
	if err != nil {
		return nil, ProgramResult{}, err
	}
	resp, err := check(c.Update(in.program()))
	if err != nil {
		return nil, ProgramResult{}, err
	}
	return nil, ProgramResult{Message: resp.Status.Message, Program: detail(first(resp))}, nil
}

func (t *tools) delete(ctx context.Context, _ *mcp.CallToolRequest, in Ref) (*mcp.CallToolResult, ProgramResult, error) {
	return t.call(in.Program, (*pclient.Client).Delete)
}

func (t *tools) start(ctx context.Context, _ *mcp.CallToolRequest, in Ref) (*mcp.CallToolResult, ProgramResult, error) {
	return t.call(in.Program, (*pclient.Client).Start)
}

func (t *tools) stop(ctx context.Context, _ *mcp.CallToolRequest, in Ref) (*mcp.CallToolResult, ProgramResult, error) {
	return t.call(in.Program, (*pclient.Client).Stop)
}

func (t *tools) restart(ctx context.Context, _ *mcp.CallToolRequest, in Ref) (*mcp.CallToolResult, ProgramResult, error) {
	return t.call(in.Program, (*pclient.Client).Restart)
}

func (t *tools) input(ctx context.Context, _ *mcp.CallToolRequest, in InputArgs) (*mcp.CallToolResult, ProgramResult, error) {
	text := in.Text
	if !in.NoNewline {
		text += "\n"
	}
	return t.call(in.Program, func(c *pclient.Client, ref *models.Program) (*models.Response, error) { return c.Input(ref, text) })
}

func (t *tools) output(ctx context.Context, _ *mcp.CallToolRequest, in OutputArgs) (*mcp.CallToolResult, OutputResult, error) {
	c, ref, err := t.c.Target(in.Program)
	if err != nil {
		return nil, OutputResult{}, err
	}
	n := in.Lines
	if n <= 0 {
		n = 100
	}
	wait := time.Duration(min(max(in.WaitMs, 0), 30000)) * time.Millisecond
	deadline := time.Now().Add(wait)

	// Without a cursor, return the newest n lines. With one, return the
	// oldest n after it, so paging with next_after doesn't skip any.
	tailN := n
	if in.After > 0 {
		tailN = 0
	}
	for {
		resp, err := check(c.Tail(ref, tailN, in.After))
		if err != nil {
			return nil, OutputResult{}, err
		}
		prog := first(resp)
		lines := resp.Lines
		if len(lines) > n {
			lines = lines[:n]
		}
		out := OutputResult{Lines: lines, NextAfter: in.After}
		if prog != nil {
			out.Program, out.Status = prog.Name, prog.Status
		}
		if out.Lines == nil {
			out.Lines = []models.Line{}
		}
		if len(out.Lines) > 0 {
			out.NextAfter = out.Lines[len(out.Lines)-1].Seq
		}
		if len(out.Lines) > 0 || time.Now().After(deadline) || ctx.Err() != nil {
			return nil, out, nil
		}
		select {
		case <-ctx.Done():
			return nil, out, nil
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (t *tools) load(ctx context.Context, _ *mcp.CallToolRequest, in LoadArgs) (*mcp.CallToolResult, LoadResult, error) {
	progs, err := config.LoadProgramConfig(in.Path)
	if err != nil {
		return nil, LoadResult{}, err
	}
	c, err := t.on(in.Node)
	if err != nil {
		return nil, LoadResult{}, err
	}
	call := c.Create
	if in.Update {
		call = c.Update
	}
	out := LoadResult{}
	var errs []string
	for _, p := range progs {
		resp, err := check(call(p))
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", p.Name, err))
			continue
		}
		out.Results = append(out.Results, fmt.Sprintf("%s: %s", p.Name, resp.Status.Message))
	}
	if len(errs) > 0 {
		return nil, out, errors.New(strings.Join(errs, "; "))
	}
	return nil, out, nil
}

func (t *tools) stats(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, StatsResult, error) {
	resp, err := check(t.c.Stats())
	if err != nil {
		return nil, StatsResult{}, err
	}
	return nil, StatsResult{Endpoints: resp.Endpoints}, nil
}
