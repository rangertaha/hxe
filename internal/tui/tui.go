// Package tui implements "hxe tui", an htop-like view of the programs on
// one hxe server or a cluster of them, with live metrics, log streams and
// controls.
//
// It is push-driven: rows update from the metrics stream, states from the
// event stream and the log pane from the output stream. A slow full
// refresh only catches programs and servers added or removed elsewhere.
package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/nats-io/nats.go"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

const (
	maxLogLines     = 5000
	histLen         = 240 // samples of CPU and memory kept per program
	refreshInterval = 5 * time.Second
	flashFor        = 4 * time.Second
	slideStep       = 16 * time.Millisecond
)

// Run opens the TUI until the user quits, in the named theme.
func Run(ctx context.Context, c *pclient.Client, server, theme string) error {
	i, ok := themeIndex(theme)
	if !ok {
		return fmt.Errorf("unknown theme %q, want one of: %s", theme, strings.Join(ThemeNames(), ", "))
	}
	b := &bus{}
	m := newModel(c, b, server)
	m.setTheme(i)
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithFPS(60))
	b.p = p

	// Metrics and events from every node; each message becomes a tea message.
	all := c.On("*")
	subs := []*nats.Subscription{}
	if s, err := all.Watch("*", func(p *models.Program) { b.send(progMsg{p}) }); err == nil {
		subs = append(subs, s)
	}
	if s, err := all.Events("*", func(ev models.Event) { b.send(eventMsg(ev)) }); err == nil {
		subs = append(subs, s)
	}
	defer func() {
		for _, s := range subs {
			_ = s.Unsubscribe()
		}
		m.unfollow()
	}()

	_, err := p.Run()
	return err
}

// bus lets NATS callbacks, which start before the program runs, reach it.
type bus struct{ p *tea.Program }

func (b *bus) send(msg tea.Msg) {
	if b.p != nil {
		b.p.Send(msg)
	}
}

// Messages
type (
	listMsg struct {
		nodes []pclient.Node
		progs []*models.Program
		err   error
	}
	progMsg  struct{ p *models.Program }
	eventMsg models.Event
	linesMsg struct {
		key   pkey
		lines []models.Line
		reset bool
	}
	actionMsg struct {
		text string
		err  error
	}
	refreshMsg struct{}
	slideMsg   struct{}
)

// pkey identifies a program in a cluster: IDs are per server.
type pkey struct {
	node string
	id   uint
}

func keyOf(p *models.Program) pkey { return pkey{p.Node, p.ID} }

type mode int

const (
	modeNormal mode = iota
	modeInput
	modeFilter
	modeConfirmDelete
	modeHelp
)

// pane is a column of the screen that can have the focus.
type pane int

const (
	paneServers pane = iota
	paneMain
	paneLogs
)

var sorts = []string{"id", "name", "cpu", "mem", "state"}

// history is a program's recent metrics, one sample per metrics update.
type history struct {
	cpu []float64
	mem []float64
}

func (h *history) add(cpu float64, mem uint64) {
	h.cpu = appendCapped(h.cpu, cpu)
	h.mem = appendCapped(h.mem, float64(mem))
}

func appendCapped(s []float64, v float64) []float64 {
	s = append(s, v)
	if len(s) > histLen {
		s = s[len(s)-histLen:]
	}
	return s
}

type model struct {
	c      *pclient.Client
	bus    *bus
	server string

	progs  map[pkey]*models.Program
	hist   map[pkey]*history
	nodes  []pclient.Node
	rows   []*models.Program // in scope, filtered and sorted
	cursor int
	sortBy int
	filter string

	// The servers pane: 0 is the overview of every server, i is nodes[i-1].
	scopeCursor int

	focus  pane
	detail bool // the main pane shows the selected program's stats
	mode   mode
	input  textinput.Model

	// The logs pane slides in from the right: logsW moves toward logsGoal.
	showLogs bool
	logsW    int
	logsGoal int
	sliding  bool
	logs     viewport.Model
	logLines []models.Line
	logText  []string // logLines rendered in the current theme
	logKey   pkey
	logSub   *nats.Subscription
	follow   bool

	theme   int
	events  []string
	flash   string
	flashAt time.Time
	width   int
	height  int
}

func newModel(c *pclient.Client, b *bus, server string) *model {
	m := &model{
		c: c, bus: b, server: server,
		progs:  map[pkey]*models.Program{},
		hist:   map[pkey]*history{},
		input:  textinput.New(),
		logs:   viewport.New(),
		follow: true,
		focus:  paneMain,
	}
	m.setTheme(0)
	return m
}

// setTheme switches to theme i and re-renders what was drawn in the old one.
func (m *model) setTheme(i int) {
	m.theme = i
	t := m.th()
	st := m.input.Styles()
	st.Focused.Prompt = lipgloss.NewStyle().Bold(true).Foreground(t.Accent).Background(t.Bg)
	st.Focused.Text = lipgloss.NewStyle().Foreground(t.Fg).Background(t.Bg)
	st.Focused.Placeholder = lipgloss.NewStyle().Foreground(t.Muted).Background(t.Bg)
	st.Cursor.Color = t.Accent
	m.input.SetStyles(st)
	for i, l := range m.logLines {
		m.logText[i] = m.formatLine(l)
	}
	m.logs.SetContentLines(m.logText)
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.fetch, tick())
}

func tick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return refreshMsg{} })
}

// fetch finds the servers, then lists the programs on all of them.
func (m *model) fetch() tea.Msg {
	nodes, err := m.c.Nodes()
	if err != nil {
		return listMsg{err: err}
	}
	progs, err := m.c.ListOn(nodes)
	return listMsg{nodes: nodes, progs: progs, err: err}
}

// cluster says whether there is more than one server to show.
func (m *model) cluster() bool { return len(m.nodes) > 1 }

// scope is the node the main pane shows, or "" for every node.
func (m *model) scope() string {
	if m.scopeCursor <= 0 || m.scopeCursor > len(m.nodes) {
		return ""
	}
	return m.nodes[m.scopeCursor-1].Name
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.showLogs {
			m.logsGoal = m.logsWidth()
			m.logsW = m.logsGoal
		}
		m.layout()
		return m, nil

	case listMsg:
		if msg.err != nil {
			m.setFlash("error: " + msg.err.Error())
		}
		if msg.nodes == nil && msg.progs == nil {
			return m, nil
		}
		scope := m.scope()
		m.nodes = msg.nodes
		m.scopeCursor = 0
		for i, n := range m.nodes {
			if n.Name == scope {
				m.scopeCursor = i + 1
			}
		}
		if !m.cluster() && m.focus == paneServers {
			m.focus = paneMain
		}
		seen := map[pkey]bool{}
		for _, p := range msg.progs {
			k := keyOf(p)
			m.progs[k] = p
			seen[k] = true
		}
		for k := range m.progs {
			if !seen[k] {
				delete(m.progs, k)
				delete(m.hist, k)
			}
		}
		m.rebuild()
		return m, m.followSelected()

	case progMsg:
		k := keyOf(msg.p)
		if _, known := m.progs[k]; known {
			m.progs[k] = msg.p
			m.record(msg.p)
			m.rebuild()
		}
		return m, nil

	case eventMsg:
		m.addEvent(models.Event(msg))
		if p, ok := m.progs[pkey{msg.Node, msg.ID}]; ok {
			p.Status, p.PID, p.ExitCode, p.Restarts = msg.State, msg.PID, msg.ExitCode, msg.Restarts
			m.rebuild()
		}
		return m, nil

	case linesMsg:
		m.addLines(msg)
		return m, nil

	case actionMsg:
		if msg.err != nil {
			m.setFlash("error: " + msg.err.Error())
		} else if msg.text != "" {
			m.setFlash(msg.text)
		}
		return m, m.fetch

	case refreshMsg:
		return m, tea.Batch(m.fetch, tick())

	case slideMsg:
		return m, m.slide()

	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m *model) addLines(msg linesMsg) {
	if msg.key != m.logKey {
		return
	}
	if msg.reset {
		// History from the server. Keep live lines that arrived after it
		// was read; drop the ones it already has.
		var last uint64
		if n := len(msg.lines); n > 0 {
			last = msg.lines[n-1].Seq
		}
		liveLines, liveText := m.logLines, m.logText
		m.logLines, m.logText = nil, nil
		for _, l := range msg.lines {
			m.addLogLine(l)
		}
		for i, l := range liveLines {
			if l.Seq > last {
				m.logLines = append(m.logLines, l)
				m.logText = append(m.logText, liveText[i])
			}
		}
	} else {
		for _, l := range msg.lines {
			if n := len(m.logLines); n == 0 || l.Seq > m.logLines[n-1].Seq {
				m.addLogLine(l)
			}
		}
	}
	if over := len(m.logLines) - maxLogLines; over > 0 {
		m.logLines = append(m.logLines[:0], m.logLines[over:]...)
		m.logText = append(m.logText[:0], m.logText[over:]...)
	}
	atBottom := m.logs.AtBottom()
	m.logs.SetContentLines(m.logText)
	if m.follow && (atBottom || msg.reset) {
		m.logs.GotoBottom()
	}
}

// act runs a client action on the selected program in the background.
func (m *model) act(done string, call func(c *pclient.Client, ref *models.Program) (*models.Response, error)) tea.Cmd {
	p := m.selected()
	if p == nil {
		return nil
	}
	c, ref, name := m.c.On(p.Node), &models.Program{ID: p.ID}, p.Name
	m.setFlash(name + "…")
	return func() tea.Msg {
		resp, err := call(c, ref)
		if err == nil {
			err = resp.Err()
		}
		if err != nil {
			return actionMsg{err: fmt.Errorf("%s: %w", name, err)}
		}
		return actionMsg{text: name + " " + done}
	}
}

func (m *model) move(d int) {
	m.cursor = max(0, min(len(m.rows)-1, m.cursor+d))
}

func (m *model) selected() *models.Program {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	return m.rows[m.cursor]
}

// inScope returns the programs the main pane shows, before the filter.
func (m *model) inScope() []*models.Program {
	scope := m.scope()
	var out []*models.Program
	for _, p := range m.progs {
		if scope == "" || p.Node == scope {
			out = append(out, p)
		}
	}
	return out
}

// rebuild filters and sorts rows, keeping the selection on the same program.
func (m *model) rebuild() {
	var keep *pkey
	if p := m.selected(); p != nil {
		k := keyOf(p)
		keep = &k
	}

	m.rows = m.rows[:0]
	f := strings.ToLower(m.filter)
	for _, p := range m.inScope() {
		if f == "" || strings.Contains(strings.ToLower(p.Name), f) || strings.Contains(p.Status, f) ||
			strings.Contains(strings.ToLower(p.Node), f) {
			m.rows = append(m.rows, p)
		}
	}
	key := sorts[m.sortBy]
	sort.SliceStable(m.rows, func(i, j int) bool {
		a, b := m.rows[i], m.rows[j]
		switch key {
		case "name":
			if a.Name != b.Name {
				return a.Name < b.Name
			}
		case "cpu":
			if cpu(a) != cpu(b) {
				return cpu(a) > cpu(b)
			}
		case "mem":
			if mem(a) != mem(b) {
				return mem(a) > mem(b)
			}
		case "state":
			if a.Status != b.Status {
				return a.Status < b.Status
			}
		}
		if a.Node != b.Node {
			return a.Node < b.Node
		}
		return a.ID < b.ID
	})

	m.cursor = min(m.cursor, len(m.rows)-1)
	if keep != nil {
		for i, p := range m.rows {
			if keyOf(p) == *keep {
				m.cursor = i
			}
		}
	}
	m.cursor = max(m.cursor, 0)
}

func cpu(p *models.Program) float64 {
	if p.Metrics == nil || p.PID == 0 {
		return -1
	}
	return p.Metrics.CPUPercent
}

func mem(p *models.Program) uint64 {
	if p.Metrics == nil || p.PID == 0 {
		return 0
	}
	return p.Metrics.RSSBytes
}

// record adds p's latest metrics to its history. It's called for metrics
// updates only, which come once per metrics_interval.
func (m *model) record(p *models.Program) {
	k := keyOf(p)
	h := m.hist[k]
	if h == nil {
		h = &history{}
		m.hist[k] = h
	}
	h.add(max(cpu(p), 0), mem(p))
}

// followSelected points the logs pane at the selected program: recent
// history first, then the live output stream.
func (m *model) followSelected() tea.Cmd {
	p := m.selected()
	if !m.showLogs || p == nil {
		return nil
	}
	k := keyOf(p)
	if k == m.logKey && m.logSub != nil {
		return nil
	}
	m.unfollow()
	m.logKey = k
	m.logLines, m.logText = m.logLines[:0], m.logText[:0]
	m.logs.SetContent("")
	if m.c == nil {
		return nil
	}

	c := m.c.On(p.Node)
	sub, err := c.Follow(models.IDString(p.ID), func(l models.Line) {
		m.bus.send(linesMsg{key: k, lines: []models.Line{l}})
	})
	if err == nil {
		m.logSub = sub
	}
	return func() tea.Msg {
		resp, err := c.Tail(&models.Program{ID: k.id}, 500, 0)
		if err != nil || resp.Err() != nil {
			return nil
		}
		return linesMsg{key: k, lines: resp.Lines, reset: true}
	}
}

func (m *model) addLogLine(l models.Line) {
	m.logLines = append(m.logLines, l)
	m.logText = append(m.logText, m.formatLine(l))
}

func (m *model) unfollow() {
	if m.logSub != nil {
		_ = m.logSub.Unsubscribe()
		m.logSub = nil
	}
	m.logKey = pkey{}
}

func (m *model) addEvent(ev models.Event) {
	name := ev.Program
	if m.cluster() && ev.Node != "" {
		name = ev.Node + ":" + name
	}
	line := fmt.Sprintf("%s %s %s", time.UnixMilli(ev.Time).Format("15:04:05"), name, ev.State)
	if ev.State == models.StateFailed || ev.State == models.StateExited {
		line += fmt.Sprintf(" (%d)", ev.ExitCode)
	}
	m.events = append(m.events, line)
	if len(m.events) > 3 {
		m.events = m.events[len(m.events)-3:]
	}
}

func (m *model) setFlash(s string) {
	m.flash, m.flashAt = s, time.Now()
}

// logsWidth is the width of the open logs pane.
func (m *model) logsWidth() int {
	return min(max(m.width*9/20, 36), max(m.width-30, 0))
}

// openLogs starts sliding the logs pane in.
func (m *model) openLogs() tea.Cmd {
	m.showLogs = true
	m.logsGoal = m.logsWidth()
	m.layout()
	return tea.Batch(m.followSelected(), m.startSlide())
}

// closeLogs slides the logs pane out; it stops following once it's gone.
func (m *model) closeLogs() tea.Cmd {
	m.logsGoal = 0
	if m.focus == paneLogs {
		m.focus = paneMain
	}
	return m.startSlide()
}

func (m *model) startSlide() tea.Cmd {
	if m.sliding {
		return nil
	}
	m.sliding = true
	return tea.Tick(slideStep, func(time.Time) tea.Msg { return slideMsg{} })
}

// slide moves the logs pane a step toward its goal width, easing out.
func (m *model) slide() tea.Cmd {
	d := m.logsGoal - m.logsW
	if d == 0 {
		m.sliding = false
		if m.logsW == 0 && m.showLogs {
			m.showLogs = false
			m.unfollow()
		}
		return nil
	}
	step := d / 3
	if step == 0 {
		step = d
	}
	m.logsW += step
	m.layout()
	return tea.Tick(slideStep, func(time.Time) tea.Msg { return slideMsg{} })
}

// layout sizes the logs viewport to the logs pane.
func (m *model) layout() {
	m.logs.SetWidth(max(m.logsW-4, 1))
	m.logs.SetHeight(max(m.height-4, 1))
	m.input.SetWidth(max(m.width-20, 10))
}
