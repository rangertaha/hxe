package shim

import (
	"github.com/rangertaha/hxe/internal/services/program/models"

	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrNoShim means no shim is listening in the state directory.
var ErrNoShim = errors.New("no shim running")

// Launch writes spec into dir and starts a detached shim for it, using
// exe (normally the hxe binary itself). It returns once the shim accepts
// connections.
func Launch(exe, dir string, spec Spec) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, StateFile))
	_ = os.Remove(filepath.Join(dir, OutputFile))
	if sock, err := SocketPath(dir); err == nil {
		_ = os.Remove(sock)
	}
	data, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, SpecFile), data, 0o600); err != nil {
		return err
	}

	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), EnvShim+"="+dir)
	cmd.Dir = "/"
	cmd.SysProcAttr = detached()
	// stdio stays nil (/dev/null): the shim must not depend on the server's
	// pipes or terminal.
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launching shim: %w", err)
	}
	// Reap the shim if it exits while this server is still running. If the
	// server goes first, init adopts it.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := Dial(dir); err == nil {
			conn.Close()
			return nil
		}
		select {
		case err := <-exited:
			// A program that fails or finishes at once takes its shim with
			// it; the recorded state tells what happened.
			if st, _ := ReadState(dir); st != nil && st.Final {
				return nil
			}
			return fmt.Errorf("shim exited during startup: %w (see %s)", err, filepath.Join(dir, LogFile))
		case <-time.After(10 * time.Millisecond):
		}
	}
	return fmt.Errorf("shim did not start (see %s)", filepath.Join(dir, LogFile))
}

// Dial connects to the shim in dir.
func Dial(dir string) (net.Conn, error) {
	sock, err := SocketPath(dir)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoShim, err)
	}
	return conn, nil
}

// Call sends one request and returns the first event of the reply.
func Call(ctx context.Context, dir string, req Request) (*Event, error) {
	conn, err := Dial(dir)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, err
	}
	var ev Event
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&ev); err != nil {
		return nil, fmt.Errorf("shim %s: %w", req.Op, err)
	}
	if ev.Type == EventError {
		return nil, errors.New(ev.Error)
	}
	return &ev, nil
}

// Subscribe streams events from the shim in dir, replaying buffered lines
// after seq first, until ctx is done or the shim closes the stream.
func Subscribe(ctx context.Context, dir string, after uint64, fn func(Event)) error {
	conn, err := Dial(dir)
	if err != nil {
		return err
	}
	defer conn.Close()
	go func() { <-ctx.Done(); conn.Close() }()

	if err := json.NewEncoder(conn).Encode(Request{Op: OpSubscribe, After: after}); err != nil {
		return err
	}
	dec := json.NewDecoder(bufio.NewReader(conn))
	for {
		var ev Event
		if err := dec.Decode(&ev); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		fn(ev)
	}
}

// ReadState returns the last state the shim in dir recorded.
func ReadState(dir string) (*Status, error) {
	data, err := os.ReadFile(filepath.Join(dir, StateFile))
	if err != nil {
		return nil, err
	}
	var st Status
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// ReadOutput returns the output lines after seq that a finished shim saved.
func ReadOutput(dir string, after uint64) ([]models.Line, error) {
	data, err := os.ReadFile(filepath.Join(dir, OutputFile))
	if err != nil {
		return nil, err
	}
	var lines []models.Line
	if err := json.Unmarshal(data, &lines); err != nil {
		return nil, err
	}
	kept := lines[:0]
	for _, l := range lines {
		if l.Seq > after {
			kept = append(kept, l)
		}
	}
	return kept, nil
}

// Alive reports whether the process with pid still exists.
func Alive(pid int) bool { return alive(pid) }
