/*
 * HXE - Host-based Process Execution Agent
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

// Package agent runs the hxe server: an embedded NATS server, the SQLite
// database and the services configured in agent.hcl.
package agent

import (
	"context"
	"errors"
	"fmt"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rangertaha/hxe/internal/config"
	"github.com/rangertaha/hxe/internal/db"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rangertaha/hxe/internal/services"
	"github.com/rs/zerolog"
	"gorm.io/gorm"

	_ "github.com/rangertaha/hxe/internal/services/all"
)

// Agent is the hxe server.
type Agent struct {
	started  chan struct{} // closed by Run once services have started
	conf     *config.AgentConfig
	log      zerolog.Logger
	ns       *server.Server
	nc       *nats.Conn
	db       *gorm.DB
	services []namedService
	registry *prometheus.Registry
	http     *http.Server
}

type namedService struct {
	name string
	services.Service
}

// New opens the database, starts the messaging server and initializes
// every configured service. Call Close if Run is never called.
func New(cfg *config.AgentConfig) (_ *Agent, err error) {
	a := &Agent{
		started:  make(chan struct{}),
		conf:     cfg,
		log:      log.With().Str("component", "agent").Logger(),
		registry: prometheus.NewRegistry(),
	}
	a.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	defer func() {
		if err != nil {
			_ = a.Close()
		}
	}()

	if err = os.MkdirAll(cfg.Dir(), 0o700); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	a.log.Info().Str("file", cfg.DatabaseFile()).Msg("opening database")
	if a.db, err = db.Open(cfg.DatabaseFile()); err != nil {
		return nil, err
	}

	if a.ns, a.nc, err = newMessaging(&cfg.Server); err != nil {
		return nil, err
	}

	if err = a.load(); err != nil {
		return nil, err
	}

	for _, svc := range a.services {
		if err = svc.Init(); err != nil {
			return nil, fmt.Errorf("initializing %s: %w", svc.name, err)
		}
	}
	// Make sure the endpoints' subscriptions reach the server before New
	// returns, so the first request finds them.
	if err = a.nc.Flush(); err != nil {
		return nil, fmt.Errorf("registering endpoints: %w", err)
	}

	if err = a.serveMetrics(); err != nil {
		return nil, err
	}
	return a, nil
}

// serveMetrics serves Prometheus metrics on server.metrics, if set.
func (a *Agent) serveMetrics() error {
	addr := a.conf.Server.Metrics
	if addr == "" || addr == "off" {
		return nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("metrics listener: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(a.registry, promhttp.HandlerOpts{Registry: a.registry}))
	a.http = &http.Server{Addr: ln.Addr().String(), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := a.http.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.log.Error().Err(err).Msg("metrics server")
		}
	}()
	a.log.Info().Str("addr", "http://"+a.http.Addr+"/metrics").Msg("serving metrics")
	return nil
}

// MetricsAddr is the address /metrics is served on, or "" when disabled.
// With port 0 in the config it has the port actually picked.
func (a *Agent) MetricsAddr() string {
	if a.http == nil {
		return ""
	}
	return a.http.Addr
}

// load creates the services listed in the config.
func (a *Agent) load() error {
	for _, svc := range a.conf.Services {
		creator, err := services.Get(svc.ID)
		if err != nil {
			return err
		}

		// Services decode the rest of their block; one that doesn't still
		// gets unknown attributes rejected.
		decoded := false
		body := svc.Config
		decode := func(v any) error {
			decoded = true
			if diags := gohcl.DecodeBody(body, config.CtxFunctions, v); diags.HasErrors() {
				return fmt.Errorf("service %q: %s", svc.ID, diags.Error())
			}
			return nil
		}

		dir := svc.Directory
		if dir == "" {
			dir = svc.ID
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(a.conf.Dir(), dir)
		}

		s, err := creator(services.Deps{Node: a.conf.Server.NodeName(), Conn: a.nc, DB: a.db, Dir: dir, Metrics: a.registry, Decode: decode})
		if err != nil {
			return fmt.Errorf("creating %s: %w", svc.ID, err)
		}
		if !decoded {
			if err := decode(&struct{}{}); err != nil {
				return err
			}
		}
		a.services = append(a.services, namedService{name: svc.ID, Service: s})
	}
	return nil
}

// Run starts the services and blocks until ctx is cancelled or the process
// gets SIGINT/SIGTERM, then shuts everything down.
// Started is closed once Run has started the services (autostart programs
// launched), or failed to.
func (a *Agent) Started() <-chan struct{} { return a.started }

func (a *Agent) Run(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	a.log.Info().Str("url", a.ns.ClientURL()).Msg("starting agent")
	var startErr error
	for _, svc := range a.services {
		if err := svc.Start(); err != nil {
			startErr = fmt.Errorf("starting %s: %w", svc.name, err)
			break
		}
	}
	close(a.started)

	if startErr == nil {
		<-ctx.Done()
		a.log.Info().Msg("shutting down")
	}
	return errors.Join(startErr, a.Close())
}

// Close stops the services in reverse order and releases resources.
func (a *Agent) Close() error {
	var errs []error
	for i := len(a.services) - 1; i >= 0; i-- {
		if err := a.services[i].Stop(); err != nil {
			errs = append(errs, fmt.Errorf("stopping %s: %w", a.services[i].name, err))
		}
	}
	a.services = nil

	if a.http != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		errs = append(errs, a.http.Shutdown(ctx))
		cancel()
		a.http = nil
	}
	if a.nc != nil {
		a.nc.Close()
		a.nc = nil
	}
	if a.ns != nil {
		a.ns.Shutdown()
		a.ns.WaitForShutdown()
		a.ns = nil
	}
	if a.db != nil {
		if sqlDB, err := a.db.DB(); err == nil {
			errs = append(errs, sqlDB.Close())
		}
		a.db = nil
	}
	return errors.Join(errs...)
}

// URL is the address clients use to reach the messaging server.
func (a *Agent) URL() string {
	return a.ns.ClientURL()
}

// clusterOpts sets the NATS route listener and the routes to the other
// servers.
func clusterOpts(opts *server.Options, c *config.Cluster) error {
	opts.Cluster = server.ClusterOpts{
		Name:     c.Name,
		Host:     c.Host,
		Port:     c.Port,
		Username: c.Username,
		Password: c.Password,
	}
	if opts.Cluster.Name == "" {
		opts.Cluster.Name = "hxe"
	}
	if opts.Cluster.Host == "" {
		// Routes come from other machines.
		opts.Cluster.Host = "0.0.0.0"
	}
	if opts.Cluster.Port == 0 {
		opts.Cluster.Port = config.DefaultClusterPort
	}
	for _, r := range c.Routes {
		u, err := url.Parse(r)
		if err != nil || u.Host == "" {
			return fmt.Errorf("cluster route %q: want nats://host:port", r)
		}
		if u.User == nil && c.Username != "" {
			u.User = url.UserPassword(c.Username, c.Password)
		}
		opts.Routes = append(opts.Routes, u)
	}
	return nil
}

func newMessaging(cfg *config.Server) (*server.Server, *nats.Conn, error) {
	host := cfg.Host
	if host == "" {
		host = config.DefaultHost
	}
	node := cfg.NodeName()
	if !models.ValidNode(node) {
		return nil, nil, fmt.Errorf("node name %q may only have letters, digits, - and _", node)
	}
	opts := &server.Options{
		// Clients find the node they are connected to from this name.
		ServerName:    node,
		Host:          host,
		Port:          cfg.Port,
		Username:      cfg.Username,
		Password:      cfg.Password,
		Authorization: cfg.Token,
		NoSigs:        true,
	}
	if opts.Port == 0 {
		opts.Port = config.DefaultPort
	}
	if c := cfg.Cluster; c != nil {
		if err := clusterOpts(opts, c); err != nil {
			return nil, nil, err
		}
	}

	ns, err := server.NewServer(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create messaging server: %w", err)
	}
	if cfg.Debug {
		ns.SetLoggerV2(log.MsgLogger(), true, false, false)
	}
	go ns.Start()

	if !ns.ReadyForConnections(5 * time.Second) {
		ns.Shutdown()
		return nil, nil, fmt.Errorf("messaging server not ready on %s:%d", opts.Host, opts.Port)
	}

	connOpts := []nats.Option{
		nats.Name("hxe-server"),
		nats.InProcessServer(ns),
		nats.FlusherTimeout(5 * time.Second),
	}
	// The server's own connection needs the same credentials as clients.
	if cfg.Username != "" {
		connOpts = append(connOpts, nats.UserInfo(cfg.Username, cfg.Password))
	}
	if cfg.Token != "" {
		connOpts = append(connOpts, nats.Token(cfg.Token))
	}
	nc, err := nats.Connect(ns.ClientURL(), connOpts...)
	if err != nil {
		ns.Shutdown()
		return nil, nil, fmt.Errorf("failed to connect to messaging server: %w", err)
	}
	return ns, nc, nil
}
