package shim

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rs/zerolog"
)

const (
	// RestartDelay is the pause before a crashed program is restarted.
	RestartDelay = time.Second
	// DefaultStopTimeout is how long a stop waits after SIGTERM before SIGKILL.
	DefaultStopTimeout = 10 * time.Second
	// outputWaitDelay is how long to keep reading output after the program
	// exits while a child still holds its stdout or stderr.
	outputWaitDelay = 2 * time.Second
	// stdinTimeout bounds how long an input op waits on a full stdin pipe.
	stdinTimeout = 5 * time.Second
	// subscriberBuffer is how many events a slow subscriber may lag behind
	// before it is disconnected (it can resubscribe and replay).
	subscriberBuffer = 4096
	// maxBatch is the most lines sent to a subscriber in one event.
	maxBatch = 512
	// DefaultStatusInterval is how often subscribers get fresh metrics.
	DefaultStatusInterval = time.Second
)

type shim struct {
	dir  string
	spec Spec
	log  zerolog.Logger

	mu       sync.Mutex
	status   Status
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stopping bool
	stopCh   chan struct{} // closed on the first stop request
	stopBy   time.Time     // when a stop escalates to SIGKILL
	finished chan struct{} // closed once the final status is set
	subs     map[chan Event]struct{}
	emitMu   sync.Mutex // numbers and publishes a line as one step

	output                 *Ring
	started                time.Time
	spawnTook              time.Duration
	stdout, stderr, stdinN atomic.Uint64
	sampleAt               time.Time
	sampleCPU              time.Duration
	conns                  sync.WaitGroup
}

// Main runs a shim for the state directory dir and returns when the
// program is finished: stopped, exited, or out of restarts.
func Main(dir string) error {
	logf, err := os.OpenFile(filepath.Join(dir, LogFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer logf.Close()
	logger := zerolog.New(logf).With().Timestamp().Int("shim", os.Getpid()).Logger()

	var spec Spec
	data, err := os.ReadFile(filepath.Join(dir, SpecFile))
	if err == nil {
		err = json.Unmarshal(data, &spec)
	}
	if err != nil {
		logger.Error().Err(err).Msg("reading spec")
		return fmt.Errorf("reading spec: %w", err)
	}
	if spec.StopTimeout <= 0 {
		spec.StopTimeout = DefaultStopTimeout
	}
	if spec.BufferLines <= 0 {
		spec.BufferLines = DefaultBufferLines
	}
	if spec.StatusInterval <= 0 {
		spec.StatusInterval = DefaultStatusInterval
	}

	s := &shim{
		dir:      dir,
		spec:     spec,
		log:      logger.With().Str("program", spec.Program.Name).Logger(),
		stopCh:   make(chan struct{}),
		finished: make(chan struct{}),
		subs:     map[chan Event]struct{}{},
		output:   newOutput(spec.BufferLines),
		status:   Status{State: models.StateStarting, ShimPID: os.Getpid()},
	}

	sock, err := SocketPath(dir)
	if err != nil {
		s.log.Error().Err(err).Msg("socket path")
		return err
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		s.log.Error().Err(err).Msg("listening")
		return err
	}
	defer os.Remove(sock)
	served := make(chan struct{})
	go func() { s.serve(ln); close(served) }()

	// The shim lives in its own session; hangups and ^C aimed at the server
	// must not reach it. They are caught and dropped rather than ignored,
	// because ignored signals stay ignored in the program. SIGTERM stops the
	// program like a stop request.
	sigs := make(chan os.Signal, 8)
	signal.Notify(sigs, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE, syscall.SIGTERM)
	go func() {
		for sig := range sigs {
			if sig == syscall.SIGTERM {
				s.requestStop()
			}
		}
	}()

	s.writeState()
	go s.tick()
	s.supervise()

	// Stop accepting first (state.json and output.json are written by now),
	// then let replies and subscribers drain, but don't hang on a stuck
	// client.
	ln.Close()
	<-served // no conns.Add after this
	waited := make(chan struct{})
	go func() { s.conns.Wait(); close(waited) }()
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
	}
	return nil
}

// tick pushes a status with fresh metrics to subscribers while the
// program runs. Sampling only happens when someone is listening.
func (s *shim) tick() {
	t := time.NewTicker(s.spec.StatusInterval)
	defer t.Stop()
	for {
		select {
		case <-s.finished:
			return
		case <-t.C:
			s.mu.Lock()
			listening := len(s.subs) > 0
			s.mu.Unlock()
			if listening {
				s.publishStatus()
			}
		}
	}
}

// supervise runs the program, restarting it per its retries, until it is
// stopped or finishes for good.
func (s *shim) supervise() {
	prog := &s.spec.Program
	for {
		began := time.Now()
		if err := s.hook("preExec", prog.PreExec); err != nil {
			s.finish(models.StateFailed, -1, err)
			return
		}
		cmd, closeOut, err := s.spawn(began)
		if err != nil {
			s.finish(models.StateFailed, -1, err)
			return
		}

		// Wait returns once the process exited and its output pipes are
		// drained; then flush any trailing partial lines.
		code := exitCode(cmd.Wait())
		closeOut()
		s.reapGroup(cmd)
		s.log.Info().Int("code", code).Dur("uptime", time.Since(s.started)).Msg("exited")

		s.mu.Lock()
		s.stdin = nil
		s.status.PID = 0
		s.status.ExitCode = code
		s.mu.Unlock()

		if err := s.hook("postExec", prog.PostExec); err != nil {
			s.log.Warn().Err(err).Msg("postExec")
		}

		s.mu.Lock()
		stopping := s.stopping
		retry := !stopping && code != 0 && s.status.Restarts < prog.Retries
		if retry {
			s.status.Restarts++
			s.status.State = models.StateStarting
		}
		s.mu.Unlock()

		switch {
		case stopping:
			s.finish(models.StateStopped, code, nil)
			return
		case code == 0:
			s.finish(models.StateExited, code, nil)
			return
		case !retry:
			s.finish(models.StateFailed, code, nil)
			return
		}

		s.writeState()
		s.publishStatus()
		select {
		case <-time.After(RestartDelay):
		case <-s.stopCh:
			s.finish(models.StateStopped, code, nil)
			return
		}
	}
}

// script turns exec into a sh -c script. A simple command is exec'd so the
// program replaces the shell and gets signals directly; anything with
// shell syntax (lists, pipes, loops, assignments) runs as written.
func script(exec string) string {
	if isSimple(exec) {
		return "exec " + exec + ` "$@"`
	}
	return exec
}

func isSimple(cmd string) bool {
	if strings.ContainsAny(cmd, ";&|()`\n{}<>") {
		return false
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 || strings.Contains(fields[0], "=") {
		return false
	}
	switch fields[0] {
	case "if", "for", "while", "until", "case", "!", "exec",
		// builtins with no binary to exec
		"exit", "return", "cd", "export", "set", "unset", "source", ".",
		"eval", "trap", "read", "wait", "shift", "ulimit", "umask", "alias":
		return false
	}
	return true
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func (s *shim) command(script string, args ...string) (*exec.Cmd, error) {
	prog := &s.spec.Program
	// "exec" replaces the shell so signals reach the program directly, and
	// "$@" passes args through without another round of shell parsing.
	cmd := exec.Command("/bin/sh", append([]string{"-c", script, prog.Name}, args...)...)
	cmd.Dir = prog.Dir
	cmd.Env = os.Environ()
	for i, kv := range cmd.Env {
		if len(kv) > len(EnvShim) && kv[:len(EnvShim)+1] == EnvShim+"=" {
			cmd.Env = append(cmd.Env[:i:i], cmd.Env[i+1:]...)
			break
		}
	}
	for k, v := range prog.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if prog.Path != "" {
		// Prepended to PATH. When a key repeats in Env, exec uses the last.
		path := os.Getenv("PATH")
		if v, ok := prog.Env["PATH"]; ok {
			path = v
		}
		if path != "" {
			path = prog.Path + string(os.PathListSeparator) + path
		} else {
			path = prog.Path
		}
		cmd.Env = append(cmd.Env, "PATH="+path)
	}
	attr, err := sysProcAttr(prog)
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = attr
	return cmd, nil
}

// attach sends the command's stdout and stderr to the log file, the
// output buffer and subscribers. The returned func flushes and closes.
func (s *shim) attach(cmd *exec.Cmd) (func(), error) {
	var file *os.File
	if s.spec.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(s.spec.LogFile), 0o755); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(s.spec.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, err
		}
		file = f
	}
	stdout := &lineWriter{stream: models.Stdout, count: &s.stdout, emit: s.emit}
	stderr := &lineWriter{stream: models.Stderr, count: &s.stderr, emit: s.emit}
	if file != nil {
		stdout.file, stderr.file = file, file
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return func() {
		stdout.flush()
		stderr.flush()
		if file != nil {
			file.Close()
		}
	}, nil
}

func (s *shim) hook(name, script string) error {
	if script == "" {
		return nil
	}
	cmd, err := s.command(script)
	if err != nil {
		return err
	}
	closeOut, err := s.attach(cmd)
	if err != nil {
		return err
	}
	defer closeOut()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return nil
}

// spawn starts the program and returns once it is running, with a func
// that flushes and closes its output.
func (s *shim) spawn(began time.Time) (*exec.Cmd, func(), error) {
	prog := &s.spec.Program
	cmd, err := s.command(script(prog.Exec), prog.Args...)
	if err != nil {
		return nil, nil, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	closeOut, err := s.attach(cmd)
	if err != nil {
		return nil, nil, err
	}

	// A background child that keeps stdout open must not hide the
	// program's exit: stop waiting for the output pipes 2s after it.
	cmd.WaitDelay = outputWaitDelay

	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		closeOut()
		return nil, nil, errStopped
	}
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		closeOut()
		return nil, nil, fmt.Errorf("starting %s: %w", prog.Name, err)
	}
	s.cmd, s.stdin = cmd, stdin
	s.started, s.spawnTook = time.Now(), time.Since(began)
	s.sampleAt, s.sampleCPU = time.Time{}, 0
	s.status.State, s.status.PID, s.status.ExitCode = models.StateRunning, cmd.Process.Pid, 0
	s.status.Metrics.Starts++
	s.mu.Unlock()

	s.log.Info().Int("pid", cmd.Process.Pid).Dur("took", s.spawnTook).Msg("started")
	s.writeState()
	s.publishStatus()
	return cmd, closeOut, nil
}

var errStopped = errors.New("stopped before start")

// newOutput numbers lines from the shim's start time in microseconds. The
// server keeps these numbers, so they stay the same when it reattaches and
// keep growing when the program is started again by a new shim, and a
// client's cursor stays valid across both. They fit in 2^53 for JSON.
func newOutput(size int) *Ring {
	r := NewRing(size)
	r.StartAfter(uint64(time.Now().UnixMicro()))
	return r
}

// reapGroup is called after the program exits. When it is being stopped,
// anything left in its process group gets the rest of the stop timeout to
// exit, then SIGKILL.
func (s *shim) reapGroup(cmd *exec.Cmd) {
	s.mu.Lock()
	stopping, by := s.stopping, s.stopBy
	s.mu.Unlock()
	if !stopping {
		return
	}
	for groupAlive(cmd) && time.Now().Before(by) {
		time.Sleep(50 * time.Millisecond)
	}
	if groupAlive(cmd) {
		s.log.Warn().Msg("processes left after stop, killing")
		_ = kill(cmd)
	}
}

// requestStop stops the program: SIGTERM now, SIGKILL after StopTimeout.
func (s *shim) requestStop() {
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return
	}
	s.stopping = true
	s.stopBy = time.Now().Add(s.spec.StopTimeout)
	close(s.stopCh)
	cmd, pid := s.cmd, s.status.PID
	s.mu.Unlock()

	if cmd == nil || pid == 0 {
		return
	}
	s.log.Info().Msg("stopping")
	_ = terminate(cmd)
	go func() {
		select {
		case <-s.finished:
		case <-time.After(s.spec.StopTimeout):
			s.log.Warn().Msg("did not stop in time, killing")
			_ = kill(cmd)
		}
	}()
}

func (s *shim) finish(state string, code int, err error) {
	if errors.Is(err, errStopped) {
		state, err = models.StateStopped, nil
	}
	s.mu.Lock()
	s.status.State, s.status.ExitCode, s.status.PID, s.status.Final = state, code, 0, true
	if err != nil {
		s.status.Error = err.Error()
		s.log.Error().Err(err).Msg(state)
	}
	s.mu.Unlock()
	// Output first: a reader that sees the final state can rely on it.
	s.writeOutput()
	s.writeState()
	s.publishStatus()
	close(s.finished)

	s.mu.Lock()
	for ch := range s.subs {
		close(ch)
		delete(s.subs, ch)
	}
	s.mu.Unlock()
}

// snapshot returns the current status with fresh metrics.
func (s *shim) snapshot() Status {
	s.mu.Lock()
	defer s.mu.Unlock()

	st := s.status
	m := &st.Metrics
	m.StdoutBytes, m.StderrBytes, m.StdinBytes = s.stdout.Load(), s.stderr.Load(), s.stdinN.Load()
	m.StartMs = float64(s.spawnTook.Microseconds()) / 1000
	if st.PID == 0 {
		return st
	}
	now := time.Now()
	m.StartedAt = s.started.UnixMilli()
	m.UptimeMs = now.Sub(s.started).Milliseconds()

	cpu, rss, err := groupStat(st.PID)
	if err != nil {
		return st
	}
	m.CPUTimeMs, m.RSSBytes = cpu.Milliseconds(), rss

	// CPU% since the previous sample, or since start for the first one.
	since, base := s.started, time.Duration(0)
	fresh := now.Sub(s.sampleAt) > 100*time.Millisecond
	if !s.sampleAt.IsZero() && fresh {
		since, base = s.sampleAt, s.sampleCPU
	}
	if wall := now.Sub(since); wall > 0 {
		m.CPUPercent = float64(cpu-base) / float64(wall) * 100
	}
	if fresh {
		s.sampleAt, s.sampleCPU = now, cpu
	}
	return st
}

func (s *shim) writeState() {
	st := s.snapshot()
	data, _ := json.Marshal(st)
	tmp := filepath.Join(s.dir, StateFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, filepath.Join(s.dir, StateFile))
	}
}

// writeOutput saves the buffered output, so a server that wasn't
// subscribed when the program ended (a short task, or the server was down)
// can still show it after the shim exits.
func (s *shim) writeOutput() {
	data, err := json.Marshal(s.output.Tail(0, 0))
	if err != nil {
		return
	}
	tmp := filepath.Join(s.dir, OutputFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, filepath.Join(s.dir, OutputFile))
	}
}

// emit adds a line to the buffer and sends it to subscribers. stdout and
// stderr are read by separate goroutines, and subscribers skip seqs they
// have already seen, so lines must be published in seq order.
func (s *shim) emit(stream, text string) {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	line := s.output.Add(stream, text)
	s.publish(Event{Type: EventLine, Line: &line})
}

func (s *shim) publishStatus() {
	st := s.snapshot()
	s.publish(Event{Type: EventStatus, Status: &st})
}

func (s *shim) publish(ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- ev:
		default:
			// Too slow: drop it. It can resubscribe and replay.
			close(ch)
			delete(s.subs, ch)
		}
	}
}

func (s *shim) serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		s.conns.Add(1)
		go func() {
			defer s.conns.Done()
			defer conn.Close()
			s.handle(conn)
		}()
	}
}

func (s *shim) handle(conn net.Conn) {
	var req Request
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&req); err != nil {
		return
	}
	enc := json.NewEncoder(conn)
	reply := func(ev Event) bool { return enc.Encode(ev) == nil }

	switch req.Op {
	case OpStatus:
		st := s.snapshot()
		reply(Event{Type: EventStatus, Status: &st})

	case OpStop:
		s.requestStop()
		<-s.finished
		st := s.snapshot()
		reply(Event{Type: EventStatus, Status: &st})

	case OpInput:
		if err := s.input([]byte(req.Data)); err != nil {
			reply(Event{Type: EventError, Error: err.Error()})
			return
		}
		reply(Event{Type: EventOK})

	case OpTail:
		reply(Event{Type: EventLines, Lines: s.output.Tail(req.Lines, req.After)})

	case OpSubscribe:
		s.subscribe(conn, reply, req.After)

	default:
		reply(Event{Type: EventError, Error: "unknown op " + req.Op})
	}
}

func (s *shim) subscribe(conn net.Conn, reply func(Event) bool, after uint64) {
	ch := make(chan Event, subscriberBuffer)
	s.mu.Lock()
	final := s.status.Final
	if !final {
		s.subs[ch] = struct{}{}
	}
	s.mu.Unlock()

	// Replay, then the current status, then live events. Lines that arrive
	// during the replay are in both; the client skips seqs it has seen.
	if !reply(Event{Type: EventLines, Lines: s.output.Tail(0, after)}) {
		s.unsubscribe(ch)
		return
	}
	st := s.snapshot()
	if !reply(Event{Type: EventStatus, Status: &st}) || final {
		s.unsubscribe(ch)
		return
	}

	// Notice the client going away even when there is nothing to send.
	gone := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, conn); close(gone) }()
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				s.unsubscribe(ch)
				return
			}
			// Coalesce lines that are already queued into one write: a
			// chatty program costs one encode and syscall per batch, not
			// per line.
			if ev.Type == EventLine {
				ev, ok = batch(ev, ch)
			}
			if !reply(ev) {
				s.unsubscribe(ch)
				return
			}
			if !ok {
				s.unsubscribe(ch)
				return
			}
		case <-gone:
			s.unsubscribe(ch)
			return
		}
	}
}

// batch turns a line event plus the line events queued behind it into one
// EventLines. A status event ends the batch and is carried in it. ok is
// false when ch was closed.
func batch(first Event, ch chan Event) (Event, bool) {
	lines := []models.Line{*first.Line}
	for len(lines) < maxBatch {
		select {
		case ev, ok := <-ch:
			if !ok {
				return Event{Type: EventLines, Lines: lines}, false
			}
			if ev.Type != EventLine {
				// Only status events are published besides lines; it rides
				// along and applies after the lines.
				return Event{Type: EventLines, Lines: lines, Status: ev.Status}, true
			}
			lines = append(lines, *ev.Line)
		default:
			return Event{Type: EventLines, Lines: lines}, true
		}
	}
	return Event{Type: EventLines, Lines: lines}, true
}

func (s *shim) unsubscribe(ch chan Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
}

func (s *shim) input(data []byte) error {
	s.mu.Lock()
	stdin := s.stdin
	s.mu.Unlock()
	if stdin == nil {
		return errors.New("program is not running")
	}

	// A program that never reads stdin would block the write forever once
	// the pipe is full. The abandoned write ends when the program exits.
	errc := make(chan error, 1)
	go func() {
		_, err := stdin.Write(data)
		errc <- err
	}()
	select {
	case err := <-errc:
		if err != nil {
			return fmt.Errorf("writing to stdin: %w", err)
		}
		s.stdinN.Add(uint64(len(data)))
		return nil
	case <-time.After(stdinTimeout):
		return errors.New("program is not reading its stdin")
	}
}
