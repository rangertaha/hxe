package shim

import (
	"bytes"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rangertaha/hxe/internal/services/program/models"
)

const (
	// DefaultBufferLines is how many recent output lines are kept per program.
	DefaultBufferLines = 1000
	// maxLine is the longest line kept whole; longer ones are split.
	maxLine = 16 * 1024
)

// Ring keeps the most recent output lines of a program.
type Ring struct {
	mu    sync.Mutex
	lines []models.Line
	next  int
	full  bool
	seq   uint64
}

// NewRing returns a ring holding up to size lines.
func NewRing(size int) *Ring {
	if size <= 0 {
		size = DefaultBufferLines
	}
	return &Ring{lines: make([]models.Line, size)}
}

// StartAfter makes the next line's sequence number seq+1. It must be
// called before any line is added.
func (r *Ring) StartAfter(seq uint64) {
	r.mu.Lock()
	r.seq = seq
	r.mu.Unlock()
}

// Add appends a new line stamped with the current time.
func (r *Ring) Add(stream, text string) models.Line {
	return r.Push(models.Line{Time: time.Now().UnixMilli(), Stream: stream, Text: text})
}

// Push appends l, giving it the ring's next sequence number.
func (r *Ring) Push(l models.Line) models.Line {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	l.Seq = r.seq
	r.put(l)
	return l
}

// Keep appends l with the sequence number it already has, which must be
// higher than any in the ring.
func (r *Ring) Keep(l models.Line) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq = l.Seq
	r.put(l)
}

func (r *Ring) put(l models.Line) {
	r.lines[r.next] = l
	r.next = (r.next + 1) % len(r.lines)
	if r.next == 0 {
		r.full = true
	}
}

// Tail returns up to n of the newest lines with Seq > after, oldest first.
// n <= 0 means all buffered lines.
func (r *Ring) Tail(n int, after uint64) []models.Line {
	r.mu.Lock()
	defer r.mu.Unlock()

	ordered := r.lines[:r.next]
	if r.full {
		ordered = append(append([]models.Line{}, r.lines[r.next:]...), r.lines[:r.next]...)
	}
	start := 0
	for start < len(ordered) && ordered[start].Seq <= after {
		start++
	}
	out := ordered[start:]
	if n > 0 && len(out) > n {
		out = out[len(out)-n:]
	}
	return append([]models.Line(nil), out...)
}

// lineWriter splits a stream into lines and hands each one to emit. It
// also copies the raw bytes to file and counts them.
type lineWriter struct {
	mu     sync.Mutex
	stream string
	file   io.Writer
	buf    []byte
	count  *atomic.Uint64
	emit   func(stream, text string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.count.Add(uint64(len(p)))
	if w.file != nil {
		_, _ = w.file.Write(p)
	}

	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			if len(w.buf) >= maxLine {
				w.emit(w.stream, string(w.buf[:maxLine]))
				w.buf = w.buf[maxLine:]
				continue
			}
			break
		}
		w.emit(w.stream, string(bytes.TrimSuffix(w.buf[:i], []byte("\r"))))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// flush emits a trailing partial line.
func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		w.emit(w.stream, string(w.buf))
		w.buf = nil
	}
}
