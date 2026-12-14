package runner

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rangertaha/hxe/internal/shim"
)

// A program that exits before the runner subscribes keeps its output.
func TestQuickExitKeepsOutput(t *testing.T) {
	r := newRunner(t, t.TempDir())
	for i := uint(1); i <= 10; i++ {
		if err := r.Start(prog(i, "echo hi")); err != nil {
			t.Fatal(err)
		}
	}
	for i := uint(1); i <= 10; i++ {
		id := i
		waitFor(t, "output", func() bool { return texts(r.Tail(id, 0, 0)) == "stdout:hi" })
	}
}

// Output from a program that finishes while the server is down shows up
// after the server comes back.
func TestFinishedWhileDetached(t *testing.T) {
	dir := t.TempDir()
	first := New(filepath.Join(dir, "run"), filepath.Join(dir, "logs"))
	p := prog(1, "read l; echo done $l")
	if err := first.Start(p); err != nil {
		t.Fatal(err)
	}
	first.Detach()

	// Finish it with no server attached.
	if err := first.Input(1, []byte("ok\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := readState(first, 1); st != nil && st.Final {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	second := newRunner(t, dir)
	second.Recover([]*models.Program{p})
	if got := texts(second.Tail(1, 0, 0)); got != "stdout:done ok" {
		t.Fatalf("output after restart = %q", got)
	}
	if st := second.Status(1); st.State != models.StateExited || !st.Final {
		t.Errorf("status = %+v", st)
	}
}

func readState(r *Runner, id uint) (*shim.Status, error) { return shim.ReadState(r.dir(id)) }

// Line numbers keep growing across runners, so a client's cursor from
// before a server restart still sees new lines.
func TestSeqGrowsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	first := New(filepath.Join(dir, "run"), filepath.Join(dir, "logs"))
	p := prog(1, `while read l; do echo "$l"; done`)
	if err := first.Start(p); err != nil {
		t.Fatal(err)
	}
	if err := first.Input(1, []byte("a\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a", func() bool { return len(first.Tail(1, 0, 0)) == 1 })
	cursor := first.Tail(1, 0, 0)[0].Seq
	first.Detach()

	second := newRunner(t, dir)
	second.Recover([]*models.Program{p})
	if err := second.Input(1, []byte("b\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "b after the old cursor", func() bool { return texts(second.Tail(1, 0, cursor)) == "stdout:b" })
}

// A shim that is alive but slow to answer is not taken for dead, so the
// program isn't started a second time.
func TestRecoverUnresponsiveShim(t *testing.T) {
	dir := t.TempDir()
	first := New(filepath.Join(dir, "run"), filepath.Join(dir, "logs"))
	p := prog(1, "sleep 60")
	if err := first.Start(p); err != nil {
		t.Fatal(err)
	}
	pid := first.Status(1).PID
	first.Detach()

	st, err := readState(first, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(st.ShimPID, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	defer syscall.Kill(st.ShimPID, syscall.SIGCONT)

	second := newRunner(t, dir)
	second.Recover([]*models.Program{p})
	if err := second.Start(p); !errors.Is(err, ErrRunning) {
		t.Fatalf("Start on an unresponsive shim = %v, want ErrRunning", err)
	}

	_ = syscall.Kill(st.ShimPID, syscall.SIGCONT)
	waitFor(t, "reattached", func() bool {
		s := second.Status(1)
		return s.State == models.StateRunning && s.PID == pid
	})
	if err := second.Stop(1); err != nil {
		t.Fatal(err)
	}
}
