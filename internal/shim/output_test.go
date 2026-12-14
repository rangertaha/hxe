package shim

import (
	"strings"
	"sync/atomic"
	"testing"
)

func TestRingTail(t *testing.T) {
	r := NewRing(3)
	for _, s := range []string{"a", "b", "c", "d"} {
		r.Add("stdout", s)
	}
	texts := func(n int, after uint64) string {
		var out []string
		for _, l := range r.Tail(n, after) {
			out = append(out, l.Text)
		}
		return strings.Join(out, ",")
	}
	if got := texts(0, 0); got != "b,c,d" {
		t.Errorf("all = %q, want b,c,d (oldest dropped)", got)
	}
	if got := texts(2, 0); got != "c,d" {
		t.Errorf("last 2 = %q", got)
	}
	if got := texts(0, 3); got != "d" {
		t.Errorf("after 3 = %q", got)
	}
	if got := texts(0, 4); got != "" {
		t.Errorf("after newest = %q", got)
	}
}

func TestLineWriter(t *testing.T) {
	var lines []string
	var n atomic.Uint64
	w := &lineWriter{stream: "stdout", count: &n, emit: func(_, text string) { lines = append(lines, text) }}

	w.Write([]byte("one\ntw"))
	w.Write([]byte("o\r\nthree"))
	if strings.Join(lines, "|") != "one|two" {
		t.Fatalf("lines = %q", lines)
	}
	w.flush()
	if strings.Join(lines, "|") != "one|two|three" {
		t.Fatalf("after flush = %q", lines)
	}
	if n.Load() != 14 {
		t.Errorf("bytes = %d, want 14", n.Load())
	}

	lines = nil
	w.Write([]byte(strings.Repeat("x", maxLine+10)))
	if len(lines) != 1 || len(lines[0]) != maxLine {
		t.Errorf("long line not split at maxLine: %d lines", len(lines))
	}
}

func TestIsSimple(t *testing.T) {
	simple := []string{"nginx -g 'daemon off'", "python3 app.py --port 80", "/usr/bin/redis-server"}
	compound := []string{"echo a; exit 3", "a && b", "a | b", "i=0", "while true; do x; done", "(cd x)", "exec foo", "a > log"}
	for _, c := range simple {
		if !isSimple(c) {
			t.Errorf("isSimple(%q) = false", c)
		}
	}
	for _, c := range compound {
		if isSimple(c) {
			t.Errorf("isSimple(%q) = true", c)
		}
	}
}
