// Package client calls the programs service over NATS.
package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rs/zerolog"
)

// DefaultTimeout is used when New is given a zero timeout.
const DefaultTimeout = 10 * time.Second

// Client is a typed client for the programs service of one node. By
// default that is the server it is connected to; On picks another.
type Client struct {
	nc      *nats.Conn
	timeout time.Duration
	node    string
	log     zerolog.Logger
}

func New(nc *nats.Conn, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	// The default node is the server nc is connected to now. It stays the
	// same if nc later fails over to another server in the cluster, so a
	// command never lands on a same-named program on another machine.
	return &Client{
		nc:      nc,
		timeout: timeout,
		node:    nc.ConnectedServerName(),
		log:     log.With().Str("client", "programs").Logger(),
	}
}

// On returns a client for the programs on node. An empty node means the
// server the connection was made to.
func (c *Client) On(node string) *Client {
	cp := *c
	if node == "" {
		node = c.home()
	}
	cp.node = node
	return &cp
}

// Node is the node requests go to.
func (c *Client) Node() string {
	if c.node != "" {
		return c.node
	}
	return c.home()
}

// home is the node of the server the connection is on. Each hxe server's
// NATS server name is its node name.
func (c *Client) home() string {
	return c.nc.ConnectedServerName()
}

// Target parses a program reference that may name its node, "node:name"
// or "node:id", and returns the client for that node with the reference.
func (c *Client) Target(arg string) (*Client, *models.Program, error) {
	node, rest, found := strings.Cut(arg, ":")
	if !found {
		ref, err := models.Ref(arg)
		return c, ref, err
	}
	if !models.ValidNode(node) {
		return nil, nil, fmt.Errorf("invalid node name %q", node)
	}
	ref, err := models.Ref(rest)
	return c.On(node), ref, err
}

// Node describes one hxe server.
type Node struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	ID      string `json:"id"`
}

// Nodes finds the servers reachable from this connection: every node in
// the cluster, or just this one. It waits up to the client's timeout, or
// less once replies stop coming.
func (c *Client) Nodes() ([]Node, error) {
	inbox := c.nc.NewRespInbox()
	replies := make(chan *nats.Msg, 64)
	sub, err := c.nc.ChanSubscribe(inbox, replies)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sub.Unsubscribe() }()
	if err := c.nc.PublishRequest("$SRV.PING."+serviceName, inbox, nil); err != nil {
		return nil, err
	}

	var nodes []Node
	deadline := time.After(c.timeout)
	// Replies over cluster routes can lag the local one a little.
	quiet := 500 * time.Millisecond
	for {
		var idle <-chan time.Time
		if len(nodes) > 0 {
			idle = time.After(quiet)
		}
		select {
		case m := <-replies:
			var ping micro.Ping
			if json.Unmarshal(m.Data, &ping) != nil || ping.Metadata["node"] == "" {
				continue
			}
			nodes = append(nodes, Node{Name: ping.Metadata["node"], Version: ping.Version, ID: ping.ID})
		case <-idle:
			return sortNodes(nodes), nil
		case <-deadline:
			if len(nodes) == 0 {
				return nil, errors.New("no hxe servers answered")
			}
			return sortNodes(nodes), nil
		}
	}
}

// serviceName is the programs service's NATS micro name.
const serviceName = "programs"

func sortNodes(nodes []Node) []Node {
	slices.SortFunc(nodes, func(a, b Node) int { return strings.Compare(a.Name, b.Name) })
	return nodes
}

// ListAll lists the programs on every node, asking them all at once. A node
// that fails or doesn't answer in time is reported in the error, and the
// programs of the others are still returned.
func (c *Client) ListAll() ([]*models.Program, error) {
	nodes, err := c.Nodes()
	if err != nil {
		return nil, err
	}
	return c.ListOn(nodes)
}

// ListOn lists the programs on the given nodes, the way ListAll does.
func (c *Client) ListOn(nodes []Node) ([]*models.Program, error) {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		progs []*models.Program
		errs  []error
	)
	for _, n := range nodes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := c.On(n.Name).List()
			if err == nil {
				err = resp.Err()
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("node %s: %w", n.Name, err))
				return
			}
			progs = append(progs, resp.Programs...)
		}()
	}
	wg.Wait()
	slices.SortStableFunc(progs, func(a, b *models.Program) int {
		if n := strings.Compare(a.Node, b.Node); n != 0 {
			return n
		}
		return int(a.ID) - int(b.ID)
	})
	return progs, errors.Join(errs...)
}

// List returns every program with its runtime state.
func (c *Client) List() (*models.Response, error) {
	return c.request("list", nil)
}

// Get, Delete, Start, Stop and Restart take a program reference with
// either an ID or a name set (see models.Ref).

func (c *Client) Get(ref *models.Program) (*models.Response, error) {
	return c.request("get", ref)
}

func (c *Client) Create(prog *models.Program) (*models.Response, error) {
	return c.request("create", prog)
}

func (c *Client) Update(prog *models.Program) (*models.Response, error) {
	return c.request("update", prog)
}

func (c *Client) Delete(ref *models.Program) (*models.Response, error) {
	return c.request("delete", ref)
}

func (c *Client) Start(ref *models.Program) (*models.Response, error) {
	return c.request("start", ref)
}

func (c *Client) Stop(ref *models.Program) (*models.Response, error) {
	return c.request("stop", ref)
}

func (c *Client) Restart(ref *models.Program) (*models.Response, error) {
	return c.request("restart", ref)
}

// Input writes data to the program's stdin.
func (c *Client) Input(ref *models.Program, data string) (*models.Response, error) {
	return c.send("input", models.Request{Program: ref, Input: data})
}

// Tail returns up to n buffered output lines after sequence number after.
func (c *Client) Tail(ref *models.Program, n int, after uint64) (*models.Response, error) {
	return c.send("tail", models.Request{Program: ref, Lines: n, After: after})
}

// Stats returns request statistics for the program endpoints.
func (c *Client) Stats() (*models.Response, error) {
	return c.send("stats", models.Request{})
}

// Follow calls fn for each output line of the program with this ID until
// the returned subscription is unsubscribed. Use "*" for all programs.
func (c *Client) Follow(id string, fn func(models.Line)) (*nats.Subscription, error) {
	return c.nc.Subscribe(models.OutputSubject(c.Node(), id), func(m *nats.Msg) {
		var lines []models.Line
		if json.Unmarshal(m.Data, &lines) == nil {
			for _, l := range lines {
				fn(l)
			}
		}
	})
}

// Watch calls fn with the program (status and metrics) each time the
// server publishes its metrics. Use "*" for all programs, and On("*") for
// all nodes.
func (c *Client) Watch(id string, fn func(*models.Program)) (*nats.Subscription, error) {
	return c.nc.Subscribe(models.MetricsSubject(c.Node(), id), func(m *nats.Msg) {
		p := &models.Program{}
		if json.Unmarshal(m.Data, p) == nil {
			p.Node = models.SubjectNode(m.Subject)
			fn(p)
		}
	})
}

// Events calls fn for each program state change. Use "*" for all programs.
func (c *Client) Events(id string, fn func(models.Event)) (*nats.Subscription, error) {
	return c.nc.Subscribe(models.EventSubject(c.Node(), id), func(m *nats.Msg) {
		var ev models.Event
		if json.Unmarshal(m.Data, &ev) == nil {
			ev.Node = models.SubjectNode(m.Subject)
			fn(ev)
		}
	})
}

func (c *Client) request(method string, prog *models.Program) (*models.Response, error) {
	return c.send(method, models.Request{Program: prog})
}

// stopGrace is added to the timeout of requests that stop a program: the
// server waits up to the program's stop timeout (10s) before SIGKILL, then
// runs postExec.
const stopGrace = 30 * time.Second

func (c *Client) send(method string, req models.Request) (*models.Response, error) {
	node := c.Node()
	if node == "" {
		return nil, fmt.Errorf("not connected to an hxe server (%s)", c.nc.Status())
	}
	if !models.ValidNode(node) {
		return nil, fmt.Errorf("invalid node name %q", node)
	}
	subject := models.EndpointPrefix(node) + "." + method
	timeout := c.timeout
	switch method {
	case "stop", "restart", "delete":
		timeout += stopGrace
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encoding %s request: %w", subject, err)
	}

	c.log.Debug().Str("subject", subject).RawJSON("request", data).Msg("request")
	msg, err := c.nc.Request(subject, data, timeout)
	if errors.Is(err, nats.ErrNoResponders) {
		return nil, fmt.Errorf("no hxe server for node %q is reachable from %s: %w", node, c.nc.ConnectedUrl(), err)
	}
	if err != nil {
		return nil, fmt.Errorf("%s on %s: %w", subject, c.nc.ConnectedUrl(), err)
	}
	if code := msg.Header.Get("Nats-Service-Error-Code"); code != "" {
		return nil, fmt.Errorf("%s: %s %s", subject, code, msg.Header.Get("Nats-Service-Error"))
	}

	resp := &models.Response{}
	if err := json.Unmarshal(msg.Data, resp); err != nil {
		return nil, fmt.Errorf("decoding %s response: %w", subject, err)
	}
	for _, p := range resp.Programs {
		p.Node = node
	}
	return resp, nil
}
