package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rangertaha/hxe/internal/shim"
)

// The test binary doubles as the shim, like the hxe binary does.
func TestMain(m *testing.M) {
	if dir := os.Getenv(shim.EnvShim); dir != "" {
		if err := shim.Main(dir); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func newRunner(t *testing.T, dir string) *Runner {
	t.Helper()
	r := New(filepath.Join(dir, "run"), filepath.Join(dir, "logs"))
	r.StatusInterval = 50 * time.Millisecond
	t.Cleanup(r.StopAll)
	return r
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func prog(id uint, exec string) *models.Program {
	return &models.Program{ID: id, Name: fmt.Sprintf("p%d", id), Exec: exec, Enabled: true}
}

func texts(lines []models.Line) string {
	var out []string
	for _, l := range lines {
		out = append(out, l.Stream+":"+l.Text)
	}
	return strings.Join(out, "\n")
}

func TestStartOutputInputStop(t *testing.T) {
	dir := t.TempDir()
	r := newRunner(t, dir)

	var mu sync.Mutex
	var streamed []models.Line
	r.OnOutput = func(_ *models.Program, lines []models.Line) {
		mu.Lock()
		streamed = append(streamed, lines...)
		mu.Unlock()
	}

	p := prog(1, `echo ready; echo oops >&2; while read l; do echo "got $l"; done`)
	if err := r.Start(p); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(p); !errors.Is(err, ErrRunning) {
		t.Fatalf("second start: %v, want ErrRunning", err)
	}
	// stdout and stderr are separate pipes, so their lines can arrive in
	// either order.
	waitFor(t, "ready and oops", func() bool {
		out := texts(r.Tail(1, 0, 0))
		return strings.Contains(out, "stdout:ready") && strings.Contains(out, "stderr:oops")
	})

	if err := r.Input(1, []byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "echo", func() bool { return strings.Contains(texts(r.Tail(1, 0, 0)), "got hello") })

	mu.Lock()
	if !strings.Contains(texts(streamed), "got hello") {
		t.Errorf("OnOutput missed lines: %s", texts(streamed))
	}
	mu.Unlock()

	st := r.Status(1)
	if st.State != models.StateRunning || st.PID == 0 {
		t.Fatalf("status = %+v", st)
	}
	waitFor(t, "metrics push", func() bool {
		m := r.Status(1).Metrics
		return m.RSSBytes > 0 && m.StdinBytes == 6
	})
	if m := r.Status(1).Metrics; m.StdinBytes != 6 || m.StdoutBytes == 0 || m.StderrBytes == 0 {
		t.Errorf("metrics = %+v", m)
	}

	if err := r.Stop(1); err != nil {
		t.Fatal(err)
	}
	if st := r.Status(1); st.State != models.StateStopped || st.PID != 0 {
		t.Fatalf("after stop: %+v", st)
	}
	if syscall.Kill(st.PID, 0) == nil && st.PID != 0 {
		t.Error("process still alive")
	}
	if err := r.Stop(1); !errors.Is(err, ErrNotRunning) {
		t.Errorf("second stop: %v", err)
	}

	log, _ := os.ReadFile(filepath.Join(dir, "logs", "p1.log"))
	if !strings.Contains(string(log), "got hello") {
		t.Errorf("log file = %q", log)
	}
}

func TestExitCodesAndRetries(t *testing.T) {
	r := newRunner(t, t.TempDir())

	ok := prog(1, "exit 0")
	if err := r.Start(ok); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "exit", func() bool { return r.Status(1).Final })
	if st := r.Status(1); st.State != models.StateExited || st.ExitCode != 0 {
		t.Errorf("exit 0: %+v", st)
	}

	crash := prog(2, "echo boom; exit 3")
	crash.Retries = 2
	_ = r.Start(crash)
	waitFor(t, "give up", func() bool { return r.Status(2).Final })
	st := r.Status(2)
	if st.State != models.StateFailed || st.ExitCode != 3 || st.Restarts != 2 {
		t.Errorf("crasher: %+v", st)
	}
	if n := strings.Count(texts(r.Tail(2, 0, 0)), "boom"); n != 3 {
		t.Errorf("ran %d times, want 3 (1 + 2 retries)", n)
	}
}

func TestStartFailures(t *testing.T) {
	r := newRunner(t, t.TempDir())

	disabled := prog(1, "true")
	disabled.Enabled = false
	if err := r.Start(disabled); !errors.Is(err, ErrDisabled) {
		t.Errorf("disabled: %v", err)
	}

	pre := prog(2, "sleep 10")
	pre.PreExec = "exit 1"
	if err := r.Start(pre); err == nil || !strings.Contains(err.Error(), "preExec") {
		t.Errorf("failing preExec: %v", err)
	}
	if st := r.Status(2); st.State != models.StateFailed {
		t.Errorf("preExec status: %+v", st)
	}
}

func TestStopEscalatesToKill(t *testing.T) {
	r := newRunner(t, t.TempDir())
	r.StopTimeout = 300 * time.Millisecond

	p := prog(1, `trap "" TERM; echo up; while true; do sleep 0.05; done`)
	if err := r.Start(p); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "up", func() bool { return len(r.Tail(1, 0, 0)) > 0 })
	began := time.Now()
	if err := r.Stop(1); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took < 300*time.Millisecond || took > 3*time.Second {
		t.Errorf("stop took %v, want about the 300ms timeout", took)
	}
	if st := r.Status(1); st.State != models.StateStopped {
		t.Errorf("status: %+v", st)
	}
}

// A server that goes away must leave programs running, and a new one must
// pick them up again with their output and stdin.
func TestReattach(t *testing.T) {
	dir := t.TempDir()
	first := New(filepath.Join(dir, "run"), filepath.Join(dir, "logs"))
	first.StatusInterval = 50 * time.Millisecond

	p := prog(7, `echo before; while read l; do echo "got $l"; done`)
	if err := first.Start(p); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "before", func() bool { return len(first.Tail(7, 0, 0)) > 0 })
	pid := first.Status(7).PID

	done := prog(8, "exit 4")
	_ = first.Start(done)
	waitFor(t, "exit", func() bool { return first.Status(8).Final })

	first.Detach() // the server exits without stopping programs

	if syscall.Kill(pid, 0) != nil {
		t.Fatal("program died with the server")
	}

	second := newRunner(t, dir)
	second.Recover([]*models.Program{p, done})

	if st := second.Status(7); st.State != models.StateRunning || st.PID != pid {
		t.Fatalf("reattached status = %+v, want running pid %d", st, pid)
	}
	waitFor(t, "replayed output", func() bool { return strings.Contains(texts(second.Tail(7, 0, 0)), "before") })

	if err := second.Input(7, []byte("again\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "echo after reattach", func() bool { return strings.Contains(texts(second.Tail(7, 0, 0)), "got again") })

	if st := second.Status(8); st.State != models.StateFailed || st.ExitCode != 4 {
		t.Errorf("finished program's state not recovered: %+v", st)
	}

	if err := second.Stop(7); err != nil {
		t.Fatal(err)
	}
	if syscall.Kill(pid, 0) == nil {
		t.Error("program still alive after stop")
	}
}

func TestShimKilledIsReported(t *testing.T) {
	r := newRunner(t, t.TempDir())
	if err := r.Start(prog(1, "sleep 30")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", func() bool { return r.Status(1).State == models.StateRunning })

	st := r.Status(1)
	_ = syscall.Kill(st.ShimPID, syscall.SIGKILL)
	defer syscall.Kill(-st.PID, syscall.SIGKILL)

	waitFor(t, "failure noticed", func() bool { return r.Status(1).Final })
	if st := r.Status(1); st.State != models.StateFailed || st.Error == "" {
		t.Errorf("status = %+v", st)
	}
}

func TestMetricsIncludeChildren(t *testing.T) {
	r := newRunner(t, t.TempDir())
	// The shell stays as parent (compound command) and allocates nothing;
	// the child holds ~20 MB.
	p := prog(1, `python3 -c "x = bytearray(20*1024*1024); import time; time.sleep(30)" & wait`)
	if err := r.Start(p); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "rss over 20MB", func() bool { return r.Status(1).Metrics.RSSBytes > 20<<20 })
}

// Input sent right after Start, before the program printed anything, must
// still come back as output.
func TestInputRightAfterStart(t *testing.T) {
	r := newRunner(t, t.TempDir())
	for i := uint(1); i <= 20; i++ {
		if err := r.Start(prog(i, `while read l; do echo "got $l"; done`)); err != nil {
			t.Fatal(err)
		}
		if err := r.Input(i, []byte("ping\n")); err != nil {
			t.Fatal(err)
		}
	}
	for i := uint(1); i <= 20; i++ {
		id := i
		waitFor(t, fmt.Sprintf("output of %d (status %+v)", id, r.Status(id)), func() bool {
			return texts(r.Tail(id, 0, 0)) == "stdout:got ping"
		})
	}
}

// Concurrent starts of one program launch a single shim.
func TestConcurrentStart(t *testing.T) {
	r := newRunner(t, t.TempDir())
	p := prog(1, "sleep 30")
	var wg sync.WaitGroup
	var started, running atomic.Int32
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch err := r.Start(p); {
			case err == nil:
				started.Add(1)
			case errors.Is(err, ErrRunning):
				running.Add(1)
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if started.Load() != 1 || running.Load() != 9 {
		t.Fatalf("started %d, already running %d; want 1 and 9", started.Load(), running.Load())
	}
	if err := r.Stop(1); err != nil {
		t.Fatal(err)
	}
}

// A state dir too long for a socket address still works.
func TestLongStateDir(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir := filepath.Join(t.TempDir(), strings.Repeat("d", 60), strings.Repeat("e", 60))
	r := newRunner(t, dir)
	if err := r.Start(prog(1, "sleep 30")); err != nil {
		t.Fatal(err)
	}
	if err := r.Stop(1); err != nil {
		t.Fatal(err)
	}
}

// args are appended to a simple command and are $1, $2... in a script.
func TestArgs(t *testing.T) {
	r := newRunner(t, t.TempDir())
	simple := prog(1, "echo")
	simple.Args = []string{"a", "b c"}
	script := prog(2, `echo "$1-$2"; exit 0`)
	script.Args = []string{"a", "b c"}
	for _, p := range []*models.Program{simple, script} {
		if err := r.Start(p); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "simple output "+texts(r.Tail(1, 0, 0)), func() bool { return texts(r.Tail(1, 0, 0)) == "stdout:a b c" })
	waitFor(t, "script output", func() bool { return texts(r.Tail(2, 0, 0)) == "stdout:a-b c" })
}

// The shim catches SIGHUP, SIGINT and SIGPIPE; the program must still get
// the default handling for them.
func TestSignalsNotIgnored(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc")
	}
	r := newRunner(t, t.TempDir())
	if err := r.Start(prog(1, "grep SigIgn /proc/self/status")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "output", func() bool { return len(r.Tail(1, 0, 0)) > 0 })
	got := texts(r.Tail(1, 0, 0))
	if got != "stdout:SigIgn:\t0000000000000000" {
		t.Errorf("program has ignored signals: %q", got)
	}
}

// A background child that keeps stdout open doesn't hide the exit.
func TestExitWithBackgroundChild(t *testing.T) {
	r := newRunner(t, t.TempDir())
	if err := r.Start(prog(1, "echo hi; sleep 5 & exit 1")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	waitFor(t, "exit", func() bool { return r.Status(1).Final })
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("exit noticed after %s", took)
	}
	if st := r.Status(1); st.State != models.StateFailed || st.ExitCode != 1 {
		t.Errorf("status = %+v", st)
	}
}

// Stopping kills what's left of the process group after the stop timeout,
// even when the main process exited on SIGTERM.
func TestStopKillsLeftovers(t *testing.T) {
	r := newRunner(t, t.TempDir())
	r.StopTimeout = 300 * time.Millisecond
	p := prog(1, `sh -c 'trap "" TERM; echo child $$; exec sleep 60' & wait`)
	if err := r.Start(p); err != nil {
		t.Fatal(err)
	}
	var pid int
	waitFor(t, "child pid", func() bool {
		_, err := fmt.Sscanf(texts(r.Tail(1, 0, 0)), "stdout:child %d", &pid)
		return err == nil
	})
	if err := r.Stop(1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stopped", func() bool { return r.Status(1).Final })
	waitFor(t, "child killed", func() bool { return syscall.Kill(pid, 0) != nil })
}

// path is searched before the rest of PATH.
func TestPath(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "hello-hxe"), []byte("#!/bin/sh\necho found\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRunner(t, t.TempDir())
	p := prog(1, "hello-hxe")
	p.Path = bin
	withEnv := prog(2, `echo "$PATH"`)
	withEnv.Path = bin
	withEnv.Env = map[string]string{"PATH": "/usr/bin:/bin"}
	for _, p := range []*models.Program{p, withEnv} {
		if err := r.Start(p); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "found", func() bool { return texts(r.Tail(1, 0, 0)) == "stdout:found" })
	waitFor(t, "PATH", func() bool { return texts(r.Tail(2, 0, 0)) == "stdout:"+bin+":/usr/bin:/bin" })
}
