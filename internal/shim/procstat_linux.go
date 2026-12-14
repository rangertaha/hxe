//go:build linux

package shim

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// clockTick is USER_HZ, which is 100 on every Linux architecture Go supports.
const clockTick = 100

// groupStat sums CPU time and resident memory over pid and all of its
// descendants. It walks /proc/<pid>/task/<tid>/children, which costs
// O(descendants) rather than a scan of every process on the host.
func groupStat(pid int) (cpu time.Duration, rss uint64, err error) {
	queue := []int{pid}
	seen := map[int]bool{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true

		c, r, _, statErr := procStat(p)
		if statErr != nil {
			if p == pid {
				return 0, 0, statErr
			}
			continue // exited meanwhile
		}
		cpu += c
		rss += r
		queue = append(queue, children(p)...)
	}
	return cpu, rss, nil
}

// children lists the direct children of pid across all its threads.
func children(pid int) []int {
	tasks, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
	if err != nil {
		return nil
	}
	var out []int
	for _, t := range tasks {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/task/%s/children", pid, t.Name()))
		if err != nil {
			continue
		}
		for _, f := range strings.Fields(string(data)) {
			if c, err := strconv.Atoi(f); err == nil {
				out = append(out, c)
			}
		}
	}
	return out
}

// procStat reads a process's total CPU time (user+system) and resident
// memory from /proc.
func procStat(pid int) (cpu time.Duration, rss uint64, pgrp int, err error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, 0, 0, err
	}
	// The command name (field 2) may contain spaces; fields after it are
	// split from the last ')'.
	s := string(stat)
	end := strings.LastIndexByte(s, ')')
	if end < 0 {
		return 0, 0, 0, fmt.Errorf("unexpected /proc/%d/stat format", pid)
	}
	fields := strings.Fields(s[end+1:])
	// fields[0] is field 3 (state); pgrp is field 5, utime and stime are
	// fields 14 and 15, rss (in pages) is field 24.
	if len(fields) < 22 {
		return 0, 0, 0, fmt.Errorf("short /proc/%d/stat", pid)
	}
	pgrp, _ = strconv.Atoi(fields[2])
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)
	pages, _ := strconv.ParseUint(fields[21], 10, 64)

	cpu = time.Duration(utime+stime) * time.Second / clockTick
	rss = pages * uint64(os.Getpagesize())
	return cpu, rss, pgrp, nil
}
