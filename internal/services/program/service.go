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

// Package program stores program definitions and runs their processes.
package program

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/hxe/internal"
	"github.com/rangertaha/hxe/internal/log"
	"github.com/rangertaha/hxe/internal/services"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rangertaha/hxe/internal/services/program/runner"
	"github.com/rangertaha/hxe/internal/shim"
	"github.com/rs/zerolog"
)

// Name is the name the service is registered and configured under.
const Name = "programs"

// Config is the service's block in agent.hcl.
type Config struct {
	// StopOnExit stops all programs when the server shuts down. By default
	// they keep running and the next server reattaches to them.
	StopOnExit bool `hcl:"stop_on_exit,optional"`
	// MetricsInterval is how often running programs' metrics are published
	// on NATS, e.g. "5s". "0" turns it off.
	MetricsInterval string `hcl:"metrics_interval,optional"`
}

func init() {
	services.Add(Name, func(d services.Deps) (services.Service, error) {
		var cfg Config
		if d.Decode != nil {
			if err := d.Decode(&cfg); err != nil {
				return nil, err
			}
		}
		return New(d, cfg, runner.New(filepath.Join(d.Dir, "run"), filepath.Join(d.Dir, "logs")))
	})
}

// Service exposes the program.* endpoints over NATS and supervises the
// programs it stores through the runner.
type Service struct {
	deps     services.Deps
	cfg      Config
	interval time.Duration
	micro    micro.Service
	store    *models.Store
	runner   *runner.Runner
	stop     chan struct{}
	log      zerolog.Logger

	endpointStats sync.Map // endpoint name -> *endpointStats
	inFlight      chan struct{}
}

func New(d services.Deps, cfg Config, r *runner.Runner) (*Service, error) {
	if d.Conn == nil || d.DB == nil {
		return nil, fmt.Errorf("%s: NATS connection and database are required", Name)
	}
	if d.Node == "" {
		d.Node = d.Conn.ConnectedServerName()
	}
	if !models.ValidNode(d.Node) {
		return nil, fmt.Errorf("%s: invalid node name %q", Name, d.Node)
	}
	interval := 5 * time.Second
	if cfg.MetricsInterval != "" {
		var err error
		if interval, err = time.ParseDuration(cfg.MetricsInterval); err != nil {
			return nil, fmt.Errorf("%s: metrics_interval: %w", Name, err)
		}
	}

	s := &Service{
		deps:     d,
		cfg:      cfg,
		interval: interval,
		store:    models.NewStore(d.DB),
		runner:   r,
		stop:     make(chan struct{}),
		inFlight: make(chan struct{}, maxInFlight),
		log:      log.With().Str("service", Name).Logger(),
	}
	r.OnOutput = s.publishOutput
	if r.StatusInterval == 0 {
		r.StatusInterval = statusInterval(interval)
	}
	r.OnStatus = s.publishEvent
	return s, nil
}

// statusInterval is how often shims push status and metrics: as often as
// metrics are published, but no faster than 100ms nor slower than 5s
// (state changes are pushed at once). With publishing off it is 5s.
func statusInterval(metrics time.Duration) time.Duration {
	if metrics <= 0 {
		return 5 * time.Second
	}
	return min(max(metrics, 100*time.Millisecond), 5*time.Second)
}

// Init migrates the tables, reattaches to programs still running from a
// previous server, then registers metrics and the endpoints. Reattaching
// first means no request ever sees a running program as stopped, or
// starts a second copy of it.
func (s *Service) Init() (err error) {
	if err = s.store.Migrate(); err != nil {
		return err
	}
	progs, status := s.store.List(nil)
	if !status.OK() {
		return fmt.Errorf("listing programs: %s", status.Message)
	}
	s.runner.Recover(progs)

	if s.deps.Metrics != nil {
		if err := s.deps.Metrics.Register(collector{s}); err != nil {
			return fmt.Errorf("registering metrics: %w", err)
		}
		if err := s.deps.Metrics.Register(requestLatency); err != nil {
			return fmt.Errorf("registering metrics: %w", err)
		}
	}

	s.micro, err = micro.AddService(s.deps.Conn, micro.Config{
		Name:        Name,
		Version:     internal.SemVer(),
		Description: "Program process manager",
		Metadata:    map[string]string{"node": s.deps.Node},
	})
	if err != nil {
		return fmt.Errorf("registering %s service: %w", Name, err)
	}

	group := s.micro.AddGroup(models.EndpointPrefix(s.deps.Node))
	for name, h := range s.endpoints() {
		if err := group.AddEndpoint(name, s.jsonHandler(name, h)); err != nil {
			return fmt.Errorf("adding endpoint %s: %w", name, err)
		}
	}
	return nil
}

// Start starts enabled autostart programs that are not already running.
func (s *Service) Start() error {
	progs, status := s.store.List(nil)
	if !status.OK() {
		return fmt.Errorf("listing programs: %s", status.Message)
	}

	// Launch autostart programs in parallel; each launch mostly waits on
	// its shim coming up.
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	for _, p := range progs {
		if !p.Enabled || !p.Autostart || s.runner.Running(p.ID) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(p *models.Program) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := s.runner.Start(p); err != nil {
				s.log.Error().Err(err).Str("program", p.Name).Msg("autostart")
			}
		}(p)
	}
	wg.Wait()

	if s.interval > 0 {
		go s.streamMetrics(s.interval, s.stop)
	}
	return nil
}

// Stop stops the endpoints and either stops the programs (stop_on_exit) or
// detaches from them, leaving them running.
func (s *Service) Stop() error {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	if s.cfg.StopOnExit {
		s.runner.StopAll()
	}
	s.runner.Detach()
	if s.micro != nil {
		return s.micro.Stop()
	}
	return nil
}

func (s *Service) publishOutput(prog *models.Program, lines []models.Line) {
	if data, err := json.Marshal(lines); err == nil {
		_ = s.deps.Conn.Publish(models.OutputSubject(s.deps.Node, models.IDString(prog.ID)), data)
	}
}

func (s *Service) publishEvent(prog *models.Program, st shim.Status) {
	ev := models.Event{
		Time: time.Now().UnixMilli(), Program: prog.Name, ID: prog.ID, State: st.State,
		PID: st.PID, ExitCode: st.ExitCode, Restarts: st.Restarts, Error: st.Error,
	}
	s.log.Info().Str("program", prog.Name).Str("state", st.State).Int("pid", st.PID).Msg("state")
	if data, err := json.Marshal(ev); err == nil {
		_ = s.deps.Conn.Publish(models.EventSubject(s.deps.Node, models.IDString(prog.ID)), data)
	}
}
