package program

import (
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rangertaha/hxe/internal/services/program/runner"
)

type handler func(*models.Request) *models.Response

func (s *Service) endpoints() map[string]handler {
	return map[string]handler{
		"list":    s.list,
		"get":     s.get,
		"create":  s.create,
		"update":  s.update,
		"delete":  s.delete,
		"start":   s.control(s.runner.Start),
		"stop":    s.control(func(p *models.Program) error { return s.runner.Stop(p.ID) }),
		"restart": s.control(s.runner.Restart),
		"input":   s.input,
		"tail":    s.tail,
		"stats":   s.stats,
	}
}

// input writes req.Input to the program's stdin.
func (s *Service) input(req *models.Request) *models.Response {
	return s.control(func(p *models.Program) error {
		return s.runner.Input(p.ID, []byte(req.Input))
	})(req)
}

// tail returns the program's recent output lines.
func (s *Service) tail(req *models.Request) *models.Response {
	prog, status := s.store.Get(req.Program)
	if !status.OK() {
		return s.respond(nil, status)
	}
	resp := s.respond(prog, status)
	resp.Lines = s.runner.Tail(prog.ID, req.Lines, req.After)
	return resp
}

// stats returns request statistics for every endpoint.
func (s *Service) stats(*models.Request) *models.Response {
	resp := &models.Response{Status: models.StatusOK}
	for name := range s.endpoints() {
		resp.Endpoints = append(resp.Endpoints, s.epStats(name).snapshot(name))
	}
	return resp
}

// endpointStats accumulates one endpoint's request timings.
type endpointStats struct {
	mu         sync.Mutex
	requests   int
	errors     int
	total, max time.Duration
	lastError  string
}

func (e *endpointStats) record(took time.Duration, code int, msg string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.requests++
	e.total += took
	if took > e.max {
		e.max = took
	}
	if code >= 400 {
		e.errors++
		e.lastError = msg
	}
}

func (e *endpointStats) snapshot(name string) models.EndpointStats {
	e.mu.Lock()
	defer e.mu.Unlock()
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	st := models.EndpointStats{
		Name: name, Requests: e.requests, Errors: e.errors,
		TotalMs: ms(e.total), MaxMs: ms(e.max), LastError: e.lastError,
	}
	if e.requests > 0 {
		st.AvgMs = ms(e.total / time.Duration(e.requests))
	}
	return st
}

func (s *Service) epStats(name string) *endpointStats {
	v, _ := s.endpointStats.LoadOrStore(name, &endpointStats{})
	return v.(*endpointStats)
}

func (s *Service) respond(prog *models.Program, status *models.Status) *models.Response {
	if prog == nil {
		return &models.Response{Status: status}
	}
	s.runner.Fill(prog)
	return &models.Response{Programs: []*models.Program{prog}, Status: status}
}

func (s *Service) list(req *models.Request) *models.Response {
	progs, status := s.store.List(req.Program)
	for _, p := range progs {
		s.runner.Fill(p)
	}
	return &models.Response{Programs: progs, Status: status}
}

func (s *Service) get(req *models.Request) *models.Response {
	return s.respond(s.store.Get(req.Program))
}

func (s *Service) create(req *models.Request) *models.Response {
	return s.respond(s.store.Create(req.Program))
}

// update changes the stored definition. A running program keeps its old
// settings until it is restarted.
func (s *Service) update(req *models.Request) *models.Response {
	return s.respond(s.store.Update(req.Program))
}

// delete stops the program if it is running, then removes it.
func (s *Service) delete(req *models.Request) *models.Response {
	prog, status := s.store.Get(req.Program)
	if !status.OK() {
		return s.respond(nil, status)
	}
	// Keep the definition if the program couldn't be stopped, so it isn't
	// left running with nothing to manage it by.
	if err := s.runner.Stop(prog.ID); err != nil && !errors.Is(err, runner.ErrNotRunning) {
		return s.respond(prog, models.Errorf(500, "stopping before delete: %s", err))
	}
	prog, status = s.store.Delete(prog)
	if status.OK() {
		s.runner.Forget(prog.ID)
	}
	return s.respond(prog, status)
}

// control looks the program up and applies a runner action to it.
func (s *Service) control(action func(*models.Program) error) handler {
	return func(req *models.Request) *models.Response {
		prog, status := s.store.Get(req.Program)
		if !status.OK() {
			return s.respond(nil, status)
		}
		if err := action(prog); err != nil {
			code := 500
			if errors.Is(err, runner.ErrRunning) || errors.Is(err, runner.ErrNotRunning) || errors.Is(err, runner.ErrDisabled) {
				code = 409
			}
			status = models.Errorf(code, "%s", err)
		}
		return s.respond(prog, status)
	}
}

// slowRequest is the handling time above which a request is logged.
const slowRequest = time.Second

// maxInFlight bounds requests handled at once.
const maxInFlight = 64

// jsonHandler decodes the request, calls h, encodes its response, and
// records how long that took. NATS delivers an endpoint's requests one at
// a time, so each is handled in its own goroutine: a stop waiting out a
// slow program must not hold up other requests.
func (s *Service) jsonHandler(name string, h handler) micro.HandlerFunc {
	return func(msg micro.Request) {
		s.inFlight <- struct{}{}
		go func() {
			defer func() { <-s.inFlight }()
			s.handle(name, h, msg)
		}()
	}
}

func (s *Service) handle(name string, h handler, msg micro.Request) {
	began := time.Now()
	var req models.Request
	if len(msg.Data()) > 0 {
		if err := json.Unmarshal(msg.Data(), &req); err != nil {
			_ = msg.Error("400", "invalid request: "+err.Error(), nil)
			s.observe(name, 400, err.Error(), began)
			return
		}
	}
	resp := h(&req)
	_ = msg.RespondJSON(resp)

	code, text := 200, ""
	if resp.Status != nil {
		code, text = resp.Status.Code, resp.Status.Message
	}
	s.observe(name, code, text, began)
}

func (s *Service) observe(name string, code int, msg string, began time.Time) {
	took := time.Since(began)
	requestLatency.WithLabelValues(name, strconv.Itoa(code)).Observe(took.Seconds())
	s.epStats(name).record(took, code, msg)
	if took > slowRequest {
		s.log.Warn().Str("endpoint", name).Dur("took", took).Int("code", code).Msg("slow request")
	} else {
		s.log.Debug().Str("endpoint", name).Dur("took", took).Int("code", code).Msg("request")
	}
}
