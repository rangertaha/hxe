// Package runner manages the shims that run programs: launching them,
// reattaching to them after a server restart, and relaying their output,
// state and metrics.
package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/rangertaha/hxe/internal/log"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rangertaha/hxe/internal/shim"
	"github.com/rs/zerolog"
)

var (
	ErrRunning    = errors.New("program is already running")
	ErrNotRunning = errors.New("program is not running")
	ErrDisabled   = errors.New("program is disabled")
)

// DefaultStopTimeout is how long a shim waits after SIGTERM before SIGKILL.
const DefaultStopTimeout = 10 * time.Second

type (
	// OutputFunc receives a program's output lines, in batches.
	OutputFunc func(prog *models.Program, lines []models.Line)
	// StatusFunc receives every state change of a program.
	StatusFunc func(prog *models.Program, st shim.Status)
)

// entry is what the runner knows about one program.
type entry struct {
	def     models.Program
	dir     string
	status  shim.Status
	output  *shim.Ring // the server's copy; outlives the shim
	lastSeq uint64     // last shim sequence number seen
	cancel  context.CancelFunc
	done    chan struct{} // closed when the subscription ends

	// launching is set while Start is between its checks and watch, so a
	// second Start for the same program can't launch another shim.
	launching bool
}

func (e *entry) live() bool {
	return e.launching || (e.cancel != nil && !e.status.Final)
}

// Runner keeps track of programs by ID.
type Runner struct {
	// Exe is the binary started as a shim; it must call shim.Main when
	// shim.EnvShim is set. Defaults to the running executable.
	Exe            string
	StopTimeout    time.Duration
	BufferLines    int
	StatusInterval time.Duration
	OnOutput       OutputFunc
	OnStatus       StatusFunc

	mu       sync.Mutex
	entries  map[uint]*entry
	stateDir string
	logDir   string
	log      zerolog.Logger
}

// New returns a runner keeping shim state in stateDir/<id> and program
// output in logDir/<name>.log.
func New(stateDir, logDir string) *Runner {
	exe, _ := os.Executable()
	return &Runner{
		Exe:         exe,
		StopTimeout: DefaultStopTimeout,
		BufferLines: shim.DefaultBufferLines,
		entries:     map[uint]*entry{},
		stateDir:    stateDir,
		logDir:      logDir,
		log:         log.With().Str("component", "runner").Logger(),
	}
}

func (r *Runner) dir(id uint) string {
	return filepath.Join(r.stateDir, strconv.FormatUint(uint64(id), 10))
}

func (r *Runner) entry(prog *models.Program) *entry {
	e, ok := r.entries[prog.ID]
	if !ok {
		e = &entry{dir: r.dir(prog.ID), output: shim.NewRing(r.BufferLines)}
		e.status.State = models.StateStopped
		r.entries[prog.ID] = e
	}
	e.def = *prog
	return e
}

// Recover reattaches to shims left running by a previous server and loads
// the final state of those that finished meanwhile. progs are the known
// programs; state for unknown IDs is reported and left alone.
func (r *Runner) Recover(progs []*models.Program) {
	byID := map[uint]*models.Program{}
	for _, p := range progs {
		byID[p.ID] = p
	}

	dirs, err := os.ReadDir(r.stateDir)
	if err != nil {
		return
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)
	for _, d := range dirs {
		id, err := strconv.ParseUint(d.Name(), 10, strconv.IntSize)
		if err != nil || !d.IsDir() {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(id uint) {
			defer wg.Done()
			defer func() { <-sem }()
			r.recover(id, byID[id])
		}(uint(id))
	}
	wg.Wait()
}

// recover reattaches to or loads the final state of one program's shim.
func (r *Runner) recover(id uint, prog *models.Program) {
	dir := r.dir(id)
	st, _ := shim.ReadState(dir)
	if prog == nil {
		if st != nil && !st.Final && shim.Alive(st.ShimPID) {
			r.log.Warn().Str("dir", dir).Msg("shim running for an unknown program, leaving it alone")
		}
		return
	}

	r.mu.Lock()
	e := r.entry(prog)
	if st != nil {
		e.status = *st
	}
	r.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	ev, err := shim.Call(ctx, dir, shim.Request{Op: shim.OpStatus})
	cancel()
	switch {
	case err == nil && ev.Status != nil && ev.Status.Final:
		// It finished while the server was down and the shim is only
		// draining before it exits. Take its output now rather than from a
		// subscription that fills it in later.
		r.mu.Lock()
		e.status = *ev.Status
		r.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		tail, err := shim.Call(ctx, dir, shim.Request{Op: shim.OpTail})
		cancel()
		if err == nil {
			r.event(e, prog, shim.Event{Type: shim.EventLines, Lines: tail.Lines})
		} else {
			r.loadOutput(e, prog)
		}
	case err == nil && ev.Status != nil:
		r.mu.Lock()
		e.status = *ev.Status
		r.mu.Unlock()
		r.log.Info().Str("program", prog.Name).Int("pid", ev.Status.PID).Msg("reattaching")
		r.watch(e)
	case st != nil && st.Final:
		// It finished while the server was down.
		r.loadOutput(e, prog)
	case st != nil && shim.Alive(st.ShimPID):
		// Alive but not answering yet: keep following it rather than
		// declaring it dead and starting a second copy.
		r.log.Warn().Err(err).Str("program", prog.Name).Msg("shim not answering, will keep trying")
		r.watch(e)
	case st != nil:
		// The shim died without recording a final state (e.g. killed).
		r.mu.Lock()
		e.status.State, e.status.PID, e.status.Final = models.StateFailed, 0, true
		e.status.Error = "shim exited unexpectedly"
		r.mu.Unlock()
	}
}

// Start launches a shim for the program.
func (r *Runner) Start(prog *models.Program) error {
	if !prog.Enabled {
		return ErrDisabled
	}
	if prog.Exec == "" {
		return errors.New("program has no exec command")
	}

	r.mu.Lock()
	e := r.entry(prog)
	if e.live() {
		r.mu.Unlock()
		return ErrRunning
	}
	e.launching = true
	defer func() {
		r.mu.Lock()
		e.launching = false
		r.mu.Unlock()
	}()
	if e.done != nil {
		// A finished subscription may still be draining.
		done := e.done
		r.mu.Unlock()
		<-done
		r.mu.Lock()
	}
	e.status = shim.Status{State: models.StateStarting}
	e.lastSeq = 0
	r.mu.Unlock()

	spec := shim.Spec{
		Program:        *prog,
		BufferLines:    r.BufferLines,
		StopTimeout:    r.StopTimeout,
		StatusInterval: r.StatusInterval,
	}
	if r.logDir != "" {
		spec.LogFile = filepath.Join(r.logDir, prog.Name+".log")
	}
	if err := shim.Launch(r.Exe, e.dir, spec); err != nil {
		r.mu.Lock()
		e.status = shim.Status{State: models.StateFailed, ExitCode: -1, Final: true, Error: err.Error()}
		r.mu.Unlock()
		return err
	}
	r.watch(e)

	// Report a failing preExec or exec right away rather than as "starting".
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		st := e.status
		r.mu.Unlock()
		if st.State == models.StateFailed && st.Final {
			if st.Error != "" {
				return errors.New(st.Error)
			}
			return fmt.Errorf("exited with code %d", st.ExitCode)
		}
		if st.State != models.StateStarting {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

// watch follows a shim's events until it finishes, reconnecting if the
// stream drops while the shim is still alive.
func (r *Runner) watch(e *entry) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	r.mu.Lock()
	e.cancel, e.done = cancel, done
	def := e.def
	r.mu.Unlock()

	go func() {
		defer close(done)
		defer cancel()
		for {
			r.mu.Lock()
			after := e.lastSeq
			r.mu.Unlock()

			err := shim.Subscribe(ctx, e.dir, after, func(ev shim.Event) { r.event(e, &def, ev) })
			if ctx.Err() != nil {
				return
			}

			r.mu.Lock()
			final := e.status.Final
			r.mu.Unlock()
			if final {
				return
			}
			if st, _ := shim.ReadState(e.dir); st != nil && (st.Final || !shim.Alive(st.ShimPID)) {
				r.loadOutput(e, &def)
				if !st.Final {
					st.State, st.PID, st.Final, st.Error = models.StateFailed, 0, true, "shim exited unexpectedly"
				}
				r.event(e, &def, shim.Event{Type: shim.EventStatus, Status: st})
				return
			}
			r.log.Debug().Err(err).Str("program", def.Name).Msg("shim stream dropped, reconnecting")
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}()
}

// loadOutput adds the output a finished shim saved that the runner hasn't
// seen yet.
func (r *Runner) loadOutput(e *entry, def *models.Program) {
	r.mu.Lock()
	after := e.lastSeq
	r.mu.Unlock()
	if lines, _ := shim.ReadOutput(e.dir, after); len(lines) > 0 {
		r.event(e, def, shim.Event{Type: shim.EventLines, Lines: lines})
	}
}

func (r *Runner) event(e *entry, def *models.Program, ev shim.Event) {
	lines := ev.Lines
	if ev.Line != nil {
		lines = append(lines, *ev.Line)
	}
	if len(lines) > 0 {
		r.mu.Lock()
		fresh := lines[:0:0]
		for _, l := range lines {
			if l.Seq > e.lastSeq {
				e.lastSeq = l.Seq
				fresh = append(fresh, l)
			}
		}
		r.mu.Unlock()
		for _, l := range fresh {
			e.output.Keep(l)
		}
		if len(fresh) > 0 && r.OnOutput != nil {
			r.OnOutput(def, fresh)
		}
	}

	if ev.Status != nil {
		r.mu.Lock()
		changed := e.status.State != ev.Status.State || e.status.PID != ev.Status.PID
		e.status = *ev.Status
		r.mu.Unlock()
		if changed && r.OnStatus != nil {
			r.OnStatus(def, *ev.Status)
		}
	}
}

func (r *Runner) lookup(id uint) (*entry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	return e, ok
}

// Stop asks the program's shim to stop it and waits until it has.
func (r *Runner) Stop(id uint) error {
	e, ok := r.lookup(id)
	if !ok {
		return ErrNotRunning
	}
	r.mu.Lock()
	live, done, def := e.live(), e.done, e.def
	r.mu.Unlock()
	if !live {
		return ErrNotRunning
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.StopTimeout+30*time.Second)
	defer cancel()
	ev, err := shim.Call(ctx, e.dir, shim.Request{Op: shim.OpStop})
	if err != nil {
		if errors.Is(err, shim.ErrNoShim) {
			return ErrNotRunning
		}
		return err
	}
	r.event(e, &def, *ev)
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
		}
	}
	return nil
}

// Restart stops the program if it is running and starts it again.
func (r *Runner) Restart(prog *models.Program) error {
	if err := r.Stop(prog.ID); err != nil && !errors.Is(err, ErrNotRunning) {
		return err
	}
	return r.Start(prog)
}

// Input writes data to the program's stdin.
func (r *Runner) Input(id uint, data []byte) error {
	e, ok := r.lookup(id)
	if !ok {
		return ErrNotRunning
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := shim.Call(ctx, e.dir, shim.Request{Op: shim.OpInput, Data: string(data)})
	if errors.Is(err, shim.ErrNoShim) {
		return ErrNotRunning
	}
	return err
}

// Tail returns buffered output lines. The buffer survives the program
// exiting, until the server restarts.
func (r *Runner) Tail(id uint, n int, after uint64) []models.Line {
	e, ok := r.lookup(id)
	if !ok {
		return nil
	}
	return e.output.Tail(n, after)
}

// Status returns the program's last known status. Shims push fresh
// metrics every StatusInterval, so this never does I/O.
func (r *Runner) Status(id uint) shim.Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	if !ok {
		return shim.Status{State: models.StateStopped}
	}
	st := e.status
	if st.PID != 0 && st.Metrics.StartedAt != 0 {
		// Keep uptime current between pushes.
		st.Metrics.UptimeMs = time.Now().UnixMilli() - st.Metrics.StartedAt
	}
	return st
}

// Fill copies the runtime state and metrics into the program.
func (r *Runner) Fill(prog *models.Program) {
	if prog == nil {
		return
	}
	st := r.Status(prog.ID)
	prog.Status, prog.PID, prog.Restarts, prog.ExitCode = st.State, st.PID, st.Restarts, st.ExitCode
	if st.State == "" {
		prog.Status = models.StateStopped
	}
	m := st.Metrics
	prog.Metrics = &m
}

// IDs lists the programs the runner knows about.
func (r *Runner) IDs() []uint {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]uint, 0, len(r.entries))
	for id := range r.entries {
		ids = append(ids, id)
	}
	return ids
}

// Running reports whether the program has a live shim.
func (r *Runner) Running(id uint) bool {
	e, ok := r.lookup(id)
	if !ok {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return e.live()
}

// StopAll stops every running program.
func (r *Runner) StopAll() {
	var wg sync.WaitGroup
	for _, id := range r.IDs() {
		if !r.Running(id) {
			continue
		}
		wg.Add(1)
		go func(id uint) {
			defer wg.Done()
			_ = r.Stop(id)
		}(id)
	}
	wg.Wait()
}

// Detach stops following the shims and leaves the programs running. A
// later Recover reattaches.
func (r *Runner) Detach() {
	r.mu.Lock()
	var waits []chan struct{}
	for _, e := range r.entries {
		if e.cancel != nil {
			e.cancel()
			waits = append(waits, e.done)
		}
	}
	r.mu.Unlock()
	for _, w := range waits {
		<-w
	}
}

// Forget drops a program that is not running, with its state directory.
func (r *Runner) Forget(id uint) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.entries[id]; ok && !e.live() {
		delete(r.entries, id)
		_ = os.RemoveAll(e.dir)
	}
}
