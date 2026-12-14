package program

import (
	"testing"
	"time"
)

func TestStatusInterval(t *testing.T) {
	for in, want := range map[time.Duration]time.Duration{
		0:                      5 * time.Second,
		-time.Second:           5 * time.Second,
		time.Millisecond:       100 * time.Millisecond,
		time.Second:            time.Second,
		time.Minute:            5 * time.Second,
		250 * time.Millisecond: 250 * time.Millisecond,
	} {
		if got := statusInterval(in); got != want {
			t.Errorf("statusInterval(%s) = %s, want %s", in, got, want)
		}
	}
}
