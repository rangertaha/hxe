package shim

import (
	"fmt"
	"sync"
	"testing"

	"github.com/rangertaha/hxe/internal/services/program/models"
)

// Lines from stdout and stderr must reach subscribers in seq order, or a
// subscriber that skips seqs it has seen drops the earlier one.
func TestEmitInSeqOrder(t *testing.T) {
	const n = 2000
	s := &shim{subs: map[chan Event]struct{}{}, output: newOutput(2 * n)}
	ch := make(chan Event, 2*n)
	s.subs[ch] = struct{}{}

	var wg sync.WaitGroup
	for _, stream := range []string{models.Stdout, models.Stderr} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range n {
				s.emit(stream, fmt.Sprint(i))
			}
		}()
	}
	wg.Wait()
	close(ch)

	var last uint64
	count := 0
	for ev := range ch {
		if ev.Line.Seq <= last {
			t.Fatalf("seq %d published after %d", ev.Line.Seq, last)
		}
		last = ev.Line.Seq
		count++
	}
	if count != 2*n {
		t.Fatalf("got %d lines, want %d", count, 2*n)
	}
}
