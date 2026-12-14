package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

func testModel() *model {
	m := newModel(nil, &bus{}, "nats://127.0.0.1:3143")
	m.showLogs = false
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	m.Update(listMsg{progs: []*models.Program{
		{ID: 1, Name: "web", Exec: "nginx", Status: models.StateRunning, PID: 100,
			Metrics: &models.Metrics{CPUPercent: 12.5, RSSBytes: 50 << 20, UptimeMs: 3_600_000}},
		{ID: 2, Name: "worker", Exec: "worker.py", Status: models.StateFailed, ExitCode: 2},
		{ID: 3, Name: "db", Exec: "postgres", Status: models.StateRunning, PID: 101,
			Metrics: &models.Metrics{CPUPercent: 40, RSSBytes: 10 << 20}},
	}})
	return m
}

func names(m *model) string {
	var out []string
	for _, p := range m.rows {
		out = append(out, p.Name)
	}
	return strings.Join(out, ",")
}

func TestRenderAndSort(t *testing.T) {
	m := testModel()
	out := m.render()
	for _, want := range []string{"programs 3", "running 2", "failed 1", "web", "50.0M", "1h00m", "worker"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q:\n%s", want, out)
		}
	}

	if names(m) != "web,worker,db" {
		t.Errorf("default (id) order = %s", names(m))
	}
	press := func(k string) { m.Update(tea.KeyPressMsg{Text: k, Code: []rune(k)[0]}) }
	press("o") // name
	if names(m) != "db,web,worker" {
		t.Errorf("name order = %s", names(m))
	}
	press("o") // cpu
	if names(m) != "db,web,worker" {
		t.Errorf("cpu order = %s", names(m))
	}
	press("o") // mem
	if names(m) != "web,db,worker" {
		t.Errorf("mem order = %s", names(m))
	}
}

func TestSelectionFollowsProgram(t *testing.T) {
	m := testModel()
	m.cursor = 2 // db
	m.sortBy = 1 // name: db first
	m.rebuild()
	if p := m.selected(); p == nil || p.Name != "db" {
		t.Fatalf("selection moved to %v", p)
	}
}

func TestStreamsUpdateRows(t *testing.T) {
	m := testModel()
	m.Update(progMsg{p: &models.Program{ID: 2, Name: "worker", Status: models.StateRunning, PID: 200,
		Metrics: &models.Metrics{CPUPercent: 1}}})
	if p := m.byID[2]; p.Status != models.StateRunning || p.PID != 200 {
		t.Errorf("metrics message not applied: %+v", p)
	}

	m.Update(eventMsg(models.Event{ID: 1, Program: "web", State: models.StateStopped}))
	if p := m.byID[1]; p.Status != models.StateStopped || p.PID != 0 {
		t.Errorf("event not applied: %+v", p)
	}
	if !strings.Contains(m.footer(), "web stopped") {
		t.Errorf("event not shown: %q", m.footer())
	}

	// Metrics for an unknown program wait for the next list.
	m.Update(progMsg{p: &models.Program{ID: 99, Name: "new"}})
	if _, ok := m.byID[99]; ok {
		t.Error("unknown program added from metrics")
	}
}

func TestFilter(t *testing.T) {
	m := testModel()
	m.filter = "fail"
	m.rebuild()
	if names(m) != "worker" {
		t.Errorf("filter by state = %s", names(m))
	}
	m.filter = "W"
	m.rebuild()
	if names(m) != "web,worker" {
		t.Errorf("filter by name = %s", names(m))
	}
}

func TestLogLinesCapped(t *testing.T) {
	m := testModel()
	m.logID = 1
	lines := make([]models.Line, maxLogLines+10)
	for i := range lines {
		lines[i].Seq = uint64(i + 1)
	}
	m.Update(linesMsg{id: 1, lines: lines})
	if len(m.logLines) != maxLogLines {
		t.Errorf("kept %d lines, want %d", len(m.logLines), maxLogLines)
	}
	m.Update(linesMsg{id: 2, lines: lines[:1]})
	if len(m.logLines) != maxLogLines {
		t.Error("lines for another program were applied")
	}
}

// Live lines that arrive before the history keep their place after it, and
// lines in both are shown once.
func TestHistoryMergesWithLiveLines(t *testing.T) {
	m := testModel()
	m.logID = 1
	line := func(seq uint64) models.Line { return models.Line{Seq: seq, Text: fmt.Sprintf("l%d", seq)} }
	m.Update(linesMsg{id: 1, lines: []models.Line{line(3)}})
	m.Update(linesMsg{id: 1, lines: []models.Line{line(4)}})
	m.Update(linesMsg{id: 1, lines: []models.Line{line(1), line(2), line(3)}, reset: true})
	m.Update(linesMsg{id: 1, lines: []models.Line{line(4)}}) // repeat
	m.Update(linesMsg{id: 1, lines: []models.Line{line(5)}})
	got := fmt.Sprint(m.logSeqs)
	if got != "[1 2 3 4 5]" {
		t.Errorf("log seqs = %s", got)
	}
}
