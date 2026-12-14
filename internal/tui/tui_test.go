package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

func testModel() *model {
	m := newModel(nil, &bus{}, "nats://127.0.0.1:3143")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(listMsg{nodes: []pclient.Node{{Name: "box", Version: "0.2.0"}}, progs: []*models.Program{
		{ID: 1, Node: "box", Name: "web", Exec: "nginx", Status: models.StateRunning, PID: 100,
			Metrics: &models.Metrics{CPUPercent: 12.5, RSSBytes: 50 << 20, UptimeMs: 3_600_000}},
		{ID: 2, Node: "box", Name: "worker", Exec: "worker.py", Status: models.StateFailed, ExitCode: 2},
		{ID: 3, Node: "box", Name: "db", Exec: "postgres", Status: models.StateRunning, PID: 101,
			Metrics: &models.Metrics{CPUPercent: 40, RSSBytes: 10 << 20}},
	}})
	return m
}

// clusterModel has two servers, both with a program named web.
func clusterModel() *model {
	m := newModel(nil, &bus{}, "nats://127.0.0.1:3143")
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 24})
	m.Update(listMsg{nodes: []pclient.Node{{Name: "n1"}, {Name: "n2"}}, progs: []*models.Program{
		{ID: 1, Node: "n1", Name: "web", Status: models.StateRunning, PID: 10, Metrics: &models.Metrics{CPUPercent: 5}},
		{ID: 2, Node: "n1", Name: "cron", Status: models.StateStopped},
		{ID: 1, Node: "n2", Name: "web", Status: models.StateFailed},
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

func press(m *model, keys ...string) tea.Cmd {
	var cmds []tea.Cmd
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		default:
			msg = tea.KeyPressMsg{Text: k, Code: []rune(k)[0]}
		}
		_, cmd := m.Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// settle runs the logs pane's slide to the end.
func settle(m *model) {
	for i := 0; m.sliding && i < 100; i++ {
		m.Update(slideMsg{})
	}
}

// checkFits fails if any line is wider than the screen or there are more
// lines than it has.
func checkFits(t *testing.T, m *model, what string) {
	t.Helper()
	lines := strings.Split(m.render(), "\n")
	if len(lines) > m.height {
		t.Errorf("%s: %d lines on a %d line screen", what, len(lines), m.height)
	}
	for _, line := range lines {
		if w := lipgloss.Width(line); w > m.width {
			t.Errorf("%s: line is %d wide on a %d wide screen: %q", what, w, m.width, ansi.Strip(line))
			return
		}
	}
}

func TestRenderAndSort(t *testing.T) {
	m := testModel()
	out := m.render()
	for _, want := range []string{"3 programs", "2 running", "1 failed", "box", "web", "50.0M", "1h00m", "worker"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "servers") {
		t.Error("servers pane shown for one server")
	}

	if names(m) != "web,worker,db" {
		t.Errorf("default (id) order = %s", names(m))
	}
	press(m, "o") // name
	if names(m) != "db,web,worker" {
		t.Errorf("name order = %s", names(m))
	}
	press(m, "o") // cpu
	if names(m) != "db,web,worker" {
		t.Errorf("cpu order = %s", names(m))
	}
	press(m, "o") // mem
	if names(m) != "web,db,worker" {
		t.Errorf("mem order = %s", names(m))
	}
}

func TestStreamsUpdateRows(t *testing.T) {
	m := testModel()
	m.Update(progMsg{&models.Program{ID: 3, Node: "box", Name: "db", Status: models.StateRunning, PID: 101,
		Metrics: &models.Metrics{CPUPercent: 99}}})
	if got := m.progs[pkey{"box", 3}].Metrics.CPUPercent; got != 99 {
		t.Errorf("metrics not applied: %v", got)
	}
	// Programs the list didn't have are ignored.
	m.Update(progMsg{&models.Program{ID: 3, Node: "other", Name: "x"}})
	if len(m.progs) != 3 {
		t.Errorf("unknown program added: %d", len(m.progs))
	}
	m.Update(eventMsg(models.Event{ID: 1, Node: "box", Program: "web", State: models.StateStopped}))
	if p := m.progs[pkey{"box", 1}]; p.Status != models.StateStopped || p.PID != 0 {
		t.Errorf("event not applied: %+v", p)
	}
	if out := m.render(); !strings.Contains(out, "web stopped") {
		t.Errorf("event not shown:\n%s", out)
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
	press(m, "esc")
	if m.filter != "" || len(m.rows) != 3 {
		t.Errorf("esc kept filter %q", m.filter)
	}
}

func TestLogLinesCapped(t *testing.T) {
	m := testModel()
	m.logKey = pkey{"box", 1}
	lines := make([]models.Line, maxLogLines+10)
	for i := range lines {
		lines[i].Seq = uint64(i + 1)
	}
	m.Update(linesMsg{key: pkey{"box", 1}, lines: lines})
	if len(m.logLines) != maxLogLines {
		t.Errorf("kept %d lines, want %d", len(m.logLines), maxLogLines)
	}
	m.Update(linesMsg{key: pkey{"box", 2}, lines: lines[:1]})
	m.Update(linesMsg{key: pkey{"other", 1}, lines: lines[:1]})
	if len(m.logLines) != maxLogLines {
		t.Error("lines for another program were applied")
	}
}

// Live lines that arrive before the history keep their place after it, and
// lines in both are shown once.
func TestHistoryMergesWithLiveLines(t *testing.T) {
	m := testModel()
	k := pkey{"box", 1}
	m.logKey = k
	line := func(seq uint64) models.Line { return models.Line{Seq: seq, Text: fmt.Sprintf("l%d", seq)} }
	m.Update(linesMsg{key: k, lines: []models.Line{line(3)}})
	m.Update(linesMsg{key: k, lines: []models.Line{line(4)}})
	m.Update(linesMsg{key: k, lines: []models.Line{line(1), line(2), line(3)}, reset: true})
	m.Update(linesMsg{key: k, lines: []models.Line{line(4)}}) // repeat
	m.Update(linesMsg{key: k, lines: []models.Line{line(5)}})
	var seqs []uint64
	for _, l := range m.logLines {
		seqs = append(seqs, l.Seq)
	}
	if got := fmt.Sprint(seqs); got != "[1 2 3 4 5]" {
		t.Errorf("log seqs = %s", got)
	}
}

// l opens the logs pane, sliding in, and moves the focus to it; h and l
// move between panes; esc closes the pane, sliding out.
func TestLogsPane(t *testing.T) {
	m := testModel()
	if cmd := press(m, "l"); cmd == nil || !m.showLogs || m.focus != paneLogs {
		t.Fatalf("l: showLogs %v focus %v", m.showLogs, m.focus)
	}
	m.Update(slideMsg{})
	if m.logsW == 0 || m.logsW >= m.logsGoal {
		t.Errorf("pane did not slide: %d of %d", m.logsW, m.logsGoal)
	}
	settle(m)
	if m.logsW != m.logsGoal || m.logsW == 0 {
		t.Errorf("pane width %d, goal %d", m.logsW, m.logsGoal)
	}
	m.Update(linesMsg{key: m.logKey, lines: []models.Line{{Seq: 1, Text: "hello from web"}}})
	out := m.render()
	if !strings.Contains(out, "web · logs") || !strings.Contains(out, "hello from web") {
		t.Errorf("logs pane:\n%s", out)
	}
	checkFits(t, m, "logs open")

	press(m, "h")
	if m.focus != paneMain {
		t.Errorf("h from logs: focus %v", m.focus)
	}
	press(m, "h") // no servers pane on one server
	if m.focus != paneMain {
		t.Errorf("h with one server: focus %v", m.focus)
	}
	press(m, "j") // moves the table, and the logs follow
	if m.selected().Name != "worker" || m.logKey != (pkey{"box", 2}) {
		t.Errorf("after j: %s, logs of %v", m.selected().Name, m.logKey)
	}
	press(m, "l")
	if m.focus != paneLogs {
		t.Errorf("l to the open pane: focus %v", m.focus)
	}
	press(m, "k", "f", "G")
	if !m.follow {
		t.Error("G should follow")
	}

	press(m, "esc")
	settle(m)
	if m.showLogs || m.logsW != 0 || m.focus != paneMain {
		t.Errorf("esc: showLogs %v width %d focus %v", m.showLogs, m.logsW, m.focus)
	}
}

// space shows one program's live stats; esc goes back.
func TestProgramView(t *testing.T) {
	m := testModel()
	for i := 0; i < 30; i++ {
		m.Update(progMsg{&models.Program{ID: 1, Node: "box", Name: "web", Exec: "nginx", Status: models.StateRunning,
			PID: 100, Metrics: &models.Metrics{CPUPercent: float64(i % 7), RSSBytes: uint64(i) << 20, Starts: 1}}})
	}
	press(m, "space")
	if !m.detail {
		t.Fatal("space did not open the program view")
	}
	out := m.render()
	for _, want := range []string{"web", "● running", "pid", "100", "CPU", "peak 6.0%", "MEM", "29.0M", "command", "nginx"} {
		if !strings.Contains(out, want) {
			t.Errorf("program view missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "worker") {
		t.Error("program view shows other programs")
	}
	checkFits(t, m, "program view")
	press(m, "j") // next program, still in the program view
	if !m.detail || m.selected().Name != "worker" || !strings.Contains(m.render(), "exit") {
		t.Errorf("j in program view: %s\n%s", m.selected().Name, m.render())
	}
	press(m, "esc")
	if m.detail {
		t.Error("esc did not go back")
	}
}

// The servers pane shows the overview and each server; moving through
// it changes what the main pane shows.
func TestServersPane(t *testing.T) {
	m := clusterModel()
	out := m.render()
	for _, want := range []string{"servers", "overview", "n1", "n2", "SERVER", "overview · 2 servers"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q:\n%s", want, out)
		}
	}
	if len(m.rows) != 3 {
		t.Errorf("overview rows: %s", names(m))
	}
	checkFits(t, m, "cluster")

	press(m, "h")
	if m.focus != paneServers {
		t.Fatalf("h: focus %v", m.focus)
	}
	press(m, "j")
	if m.scope() != "n1" || names(m) != "web,cron" {
		t.Errorf("n1: scope %q rows %s", m.scope(), names(m))
	}
	if out := m.render(); strings.Contains(out, "SERVER") || !strings.Contains(out, "n1 · programs") {
		t.Errorf("n1 view:\n%s", out)
	}
	press(m, "j")
	if m.scope() != "n2" || names(m) != "web" || m.selected().Node != "n2" {
		t.Errorf("n2: scope %q rows %s", m.scope(), names(m))
	}
	press(m, "j") // stays on the last server
	if m.scope() != "n2" {
		t.Errorf("past the end: %q", m.scope())
	}

	// The scope survives a refresh, and goes back to the overview if its
	// server leaves.
	m.Update(listMsg{nodes: m.nodes, progs: []*models.Program{{ID: 1, Node: "n2", Name: "web"}, {ID: 1, Node: "n1", Name: "web"}}})
	if m.scope() != "n2" {
		t.Errorf("scope after refresh: %q", m.scope())
	}
	m.Update(listMsg{nodes: []pclient.Node{{Name: "n1"}}, progs: []*models.Program{{ID: 1, Node: "n1", Name: "web"}}})
	if m.scope() != "" || m.focus != paneMain || strings.Contains(m.render(), "servers") {
		t.Errorf("after n2 left: scope %q focus %v", m.scope(), m.focus)
	}

	m = clusterModel()
	press(m, "h", "k", "l")
	if m.focus != paneMain || m.scope() != "" {
		t.Errorf("l from servers: focus %v", m.focus)
	}
	press(m, "tab")
	if m.focus != paneServers {
		t.Errorf("tab: focus %v", m.focus)
	}
	press(m, "esc")
	if m.focus != paneMain {
		t.Errorf("esc from servers: focus %v", m.focus)
	}
	m.Update(eventMsg(models.Event{ID: 1, Node: "n2", Program: "web", State: models.StateStopped}))
	if !strings.Contains(m.render(), "n2:web stopped") {
		t.Error("event in a cluster should name the server")
	}
}

func TestThemes(t *testing.T) {
	seen := map[string]bool{}
	for _, th := range Themes {
		if seen[th.Name] {
			t.Errorf("theme %s listed twice", th.Name)
		}
		seen[th.Name] = true
		for _, c := range []any{th.Bg, th.Panel, th.Select, th.Border, th.Fg, th.Muted, th.Accent,
			th.Running, th.Warn, th.Error, th.Info, th.Spark} {
			if c == nil {
				t.Errorf("theme %s has an unset color", th.Name)
			}
		}
	}
	if i, ok := themeIndex("Gruvbox"); !ok || Themes[i].Name != "gruvbox" {
		t.Error("theme names should match without case")
	}
	if _, ok := themeIndex("nope"); ok {
		t.Error("unknown theme found")
	}
	if err := Run(context.Background(), nil, "", "nope"); err == nil || !strings.Contains(err.Error(), "tokyonight") {
		t.Errorf("Run with an unknown theme: %v", err)
	}

	// t cycles the themes and re-renders the log lines in the new one.
	m := testModel()
	m.logKey = pkey{"box", 1}
	m.Update(linesMsg{key: m.logKey, lines: []models.Line{{Seq: 1, Text: "hello"}}})
	before := m.logText[0]
	press(m, "t")
	if m.th().Name != Themes[1].Name {
		t.Errorf("theme after t = %s", m.th().Name)
	}
	if m.logText[0] == before || !strings.Contains(m.logText[0], "hello") {
		t.Errorf("log line not re-rendered: %q", m.logText[0])
	}
	for range Themes {
		press(m, "t")
		checkFits(t, m, m.th().Name)
	}
}

func TestSparkline(t *testing.T) {
	m := testModel()
	p := &models.Program{ID: 1, Node: "box", Name: "web", Status: models.StateRunning, PID: 100, Metrics: &models.Metrics{}}
	for i := 0; i < histLen+15; i++ {
		p.Metrics.CPUPercent = float64(i % 15)
		m.Update(progMsg{p: p})
	}
	if got := len(m.hist[pkey{"box", 1}].cpu); got != histLen {
		t.Errorf("kept %d samples, want %d", got, histLen)
	}
	// The last ten samples are 5 to 14, scaled to the peak of 14.
	if s := m.spark(pkey{"box", 1}); s != "▃▄▄▅▅▆▆▇▇█" {
		t.Errorf("spark = %q", s)
	}
	// Removed programs lose their history.
	m.Update(listMsg{nodes: m.nodes, progs: []*models.Program{{ID: 2, Node: "box", Name: "worker"}}})
	if _, ok := m.hist[pkey{"box", 1}]; ok {
		t.Error("history kept for a removed program")
	}
}

func TestChart(t *testing.T) {
	th := Themes[0]
	// Three samples in four columns: a blank, then 0, half and full.
	got := chart([]float64{0, 4, 8}, 4, 2, 8, th.Spark, th.Bg)
	if top, bottom := ansi.Strip(got[0]), ansi.Strip(got[1]); top != "   █" || bottom != "  ██" {
		t.Errorf("chart rows %q %q", top, bottom)
	}
}

// Every screen size, layout and mode draws lines no wider than the screen.
func TestRenderSizes(t *testing.T) {
	for _, w := range []int{30, 60, 80, 120, 200} {
		for _, mk := range []func() *model{testModel, clusterModel} {
			m := mk()
			m.Update(tea.WindowSizeMsg{Width: w, Height: 20})
			checkFits(t, m, fmt.Sprintf("%d table", w))
			press(m, "l")
			settle(m)
			checkFits(t, m, fmt.Sprintf("%d logs", w))
			press(m, "h", "space")
			checkFits(t, m, fmt.Sprintf("%d program", w))
			press(m, "?")
			checkFits(t, m, fmt.Sprintf("%d help", w))
		}
	}
	m := testModel()
	m.Update(listMsg{nodes: m.nodes, progs: []*models.Program{}})
	if !strings.Contains(m.render(), "no programs yet") {
		t.Error("empty table has no hint")
	}
}

// Every line of a box is exactly as wide as the box, with or without a
// note and a foot.
func TestBoxWidth(t *testing.T) {
	m := testModel()
	for _, w := range []int{8, 20, 41} {
		for _, note := range []string{"", "1/21"} {
			for _, foot := range []string{"", "09:00:00 web stopped"} {
				for i, line := range m.box(w, 5, "programs", note, foot, true, []string{"a", "b"}) {
					if got := lipgloss.Width(line); got != w {
						t.Errorf("w %d note %q foot %q line %d: width %d: %q", w, note, foot, i, got, ansi.Strip(line))
					}
				}
			}
		}
	}
}
