// Package client calls the programs service over NATS.
package client

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rs/zerolog"
)

// DefaultTimeout is used when New is given a zero timeout.
const DefaultTimeout = 10 * time.Second

// Client is a typed client for the program.* endpoints.
type Client struct {
	nc      *nats.Conn
	timeout time.Duration
	log     zerolog.Logger
}

func New(nc *nats.Conn, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Client{nc: nc, timeout: timeout, log: log.With().Str("client", "programs").Logger()}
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
	return c.nc.Subscribe(models.OutputSubject(id), func(m *nats.Msg) {
		var lines []models.Line
		if json.Unmarshal(m.Data, &lines) == nil {
			for _, l := range lines {
				fn(l)
			}
		}
	})
}

// Watch calls fn with the program (status and metrics) each time the
// server publishes its metrics. Use "*" for all programs.
func (c *Client) Watch(id string, fn func(*models.Program)) (*nats.Subscription, error) {
	return c.nc.Subscribe(models.MetricsSubject(id), func(m *nats.Msg) {
		p := &models.Program{}
		if json.Unmarshal(m.Data, p) == nil {
			fn(p)
		}
	})
}

// Events calls fn for each program state change. Use "*" for all programs.
func (c *Client) Events(id string, fn func(models.Event)) (*nats.Subscription, error) {
	return c.nc.Subscribe(models.EventSubject(id), func(m *nats.Msg) {
		var ev models.Event
		if json.Unmarshal(m.Data, &ev) == nil {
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
	subject := "program." + method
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
	return resp, nil
}
