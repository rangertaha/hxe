// Package tui implements "hxe top", an htop-like view of the programs on
// an hxe server with live metrics, log streams and controls.
//
// It is push-driven: rows update from the metrics stream, states from the
// event stream and the log pane from the output stream. A slow full
// refresh only catches programs created or changed elsewhere.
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
	"github.com/nats-io/nats.go"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

const (
	maxLogLines     = 5000
	refreshInterval = 5 * time.Second
	flashFor        = 4 * time.Second
)

// Run opens the TUI until the user quits.
func Run(ctx context.Context, c *pclient.Client, server string) error {
	b := &bus{}
	m := newModel(c, b, server)
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithFPS(30))
	b.p = p

	// Streams for every program; each message becomes a tea message.
	subs := []*nats.Subscription{}
	if s, err := c.Watch("*", func(p *models.Program) { b.send(progMsg{p}) }); err == nil {
		subs = append(subs, s)
	}
	if s, err := c.Events("*", func(ev models.Event) { b.send(eventMsg(ev)) }); err == nil {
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
	listMsg  struct{ progs []*models.Program }
	progMsg  struct{ p *models.Program }
	eventMsg models.Event
	linesMsg struct {
		id    uint
		lines []models.Line
		reset bool
	}
	actionMsg struct {
		text string
		err  error
	}
	refreshMsg struct{}
)

type mode int

const (
	modeNormal mode = iota
	modeInput
	modeFilter
	modeConfirmDelete
	modeHelp
)

var sorts = []string{"id", "name", "cpu", "mem", "state"}

type model struct {
	c      *pclient.Client
	bus    *bus
	server string

	byID   map[uint]*models.Program
	rows   []*models.Program // filtered and sorted
	cursor int
	sortBy int
	filter string

	mode  mode
	input textinput.Model

	showLogs bool
	logs     viewport.Model
	logLines []string
	logSeqs  []uint64 // Seq of each line in logLines
	logID    uint
	logSub   *nats.Subscription
	follow   bool

	events  []string
	flash   string
	flashAt time.Time
	width   int
	height  int
}

func newModel(c *pclient.Client, b *bus, server string) *model {
	in := textinput.New()
	return &model{
		c: c, bus: b, server: server,
		byID:     map[uint]*models.Program{},
		input:    in,
		logs:     viewport.New(),
		follow:   true,
		showLogs: true,
	}
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.fetch, tick())
}

func tick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return refreshMsg{} })
}

func (m *model) fetch() tea.Msg {
	resp, err := m.c.List()
	if err == nil {
		err = resp.Err()
	}
	if err != nil {
		return actionMsg{err: err}
	}
	return listMsg{resp.Programs}
}

// Update

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case listMsg:
		seen := map[uint]bool{}
		for _, p := range msg.progs {
			m.byID[p.ID] = p
			seen[p.ID] = true
		}
		for id := range m.byID {
			if !seen[id] {
				delete(m.byID, id)
			}
		}
		m.rebuild()
		return m, m.followSelected()

	case progMsg:
		if _, known := m.byID[msg.p.ID]; known {
			m.byID[msg.p.ID] = msg.p
			m.rebuild()
		}
		return m, nil

	case eventMsg:
		m.addEvent(models.Event(msg))
		if p, ok := m.byID[msg.ID]; ok {
			p.Status, p.PID, p.ExitCode, p.Restarts = msg.State, msg.PID, msg.ExitCode, msg.Restarts
			m.rebuild()
		}
		return m, nil

	case linesMsg:
		if msg.id != m.logID {
			return m, nil
		}
		if msg.reset {
			// History from the server. Keep live lines that arrived after it
			// was read; drop the ones it already has.
			var last uint64
			if n := len(msg.lines); n > 0 {
				last = msg.lines[n-1].Seq
			}
			liveLines, liveSeqs := m.logLines, m.logSeqs
			m.logLines, m.logSeqs = nil, nil
			for _, l := range msg.lines {
				m.addLogLine(l.Seq, formatLine(l))
			}
			for i, seq := range liveSeqs {
				if seq > last {
					m.addLogLine(seq, liveLines[i])
				}
			}
		} else {
			for _, l := range msg.lines {
				if n := len(m.logSeqs); n == 0 || l.Seq > m.logSeqs[n-1] {
					m.addLogLine(l.Seq, formatLine(l))
				}
			}
		}
		if over := len(m.logLines) - maxLogLines; over > 0 {
			m.logLines = append(m.logLines[:0], m.logLines[over:]...)
			m.logSeqs = append(m.logSeqs[:0], m.logSeqs[over:]...)
		}
		atBottom := m.logs.AtBottom()
		m.logs.SetContentLines(m.logLines)
		if m.follow && (atBottom || msg.reset) {
			m.logs.GotoBottom()
		}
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

	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m *model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch m.mode {
	case modeInput, modeFilter:
		switch k {
		case "esc":
			if m.mode == modeFilter {
				m.filter = ""
				m.rebuild()
			}
			m.mode = modeNormal
			m.input.Blur()
			return m, nil
		case "enter":
			value := m.input.Value()
			was := m.mode
			m.mode = modeNormal
			m.input.Blur()
			if was == modeFilter {
				m.filter = value
				m.rebuild()
				return m, m.followSelected()
			}
			return m, m.act("sent", func(ref *models.Program) (*models.Response, error) {
				return m.c.Input(ref, value+"\n")
			})
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.mode == modeFilter {
			m.filter = m.input.Value()
			m.rebuild()
		}
		return m, cmd

	case modeConfirmDelete:
		m.mode = modeNormal
		if k == "y" {
			return m, m.act("deleted", m.c.Delete)
		}
		m.setFlash("delete cancelled")
		return m, nil

	case modeHelp:
		m.mode = modeNormal
		return m, nil
	}

	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		m.move(-1)
		return m, m.followSelected()
	case "down", "j":
		m.move(1)
		return m, m.followSelected()
	case "home", "g":
		m.cursor = 0
		return m, m.followSelected()
	case "end", "G":
		m.cursor = len(m.rows) - 1
		return m, m.followSelected()
	case "s":
		return m, m.act("started", m.c.Start)
	case "x":
		return m, m.act("stopped", m.c.Stop)
	case "r":
		return m, m.act("restarted", m.c.Restart)
	case "d":
		if p := m.selected(); p != nil {
			m.mode = modeConfirmDelete
			m.setFlash(fmt.Sprintf("delete %s? y/n", p.Name))
		}
		return m, nil
	case "i":
		if m.selected() != nil {
			m.mode = modeInput
			m.input.Reset()
			m.input.Prompt = "stdin> "
			m.input.Placeholder = "text for " + m.selected().Name
			return m, m.input.Focus()
		}
	case "/":
		m.mode = modeFilter
		m.input.SetValue(m.filter)
		m.input.Prompt = "filter> "
		m.input.Placeholder = "name or state"
		return m, m.input.Focus()
	case "o":
		m.sortBy = (m.sortBy + 1) % len(sorts)
		m.rebuild()
		m.setFlash("sort by " + sorts[m.sortBy])
		return m, nil
	case "l", "enter":
		m.showLogs = !m.showLogs
		m.layout()
		return m, m.followSelected()
	case "f":
		m.follow = !m.follow
		if m.follow {
			m.logs.GotoBottom()
		}
		m.setFlash(fmt.Sprintf("follow %v", m.follow))
		return m, nil
	case "R":
		m.setFlash("refreshed")
		return m, m.fetch
	case "pgup", "ctrl+u":
		m.logs.HalfPageUp()
		m.follow = false
		return m, nil
	case "pgdown", "ctrl+d":
		m.logs.HalfPageDown()
		m.follow = m.logs.AtBottom()
		return m, nil
	case "?", "h":
		m.mode = modeHelp
		return m, nil
	}
	return m, nil
}

// act runs a client action on the selected program in the background.
func (m *model) act(done string, call func(*models.Program) (*models.Response, error)) tea.Cmd {
	p := m.selected()
	if p == nil {
		return nil
	}
	ref, name := &models.Program{ID: p.ID}, p.Name
	m.setFlash(name + "…")
	return func() tea.Msg {
		resp, err := call(ref)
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

// rebuild filters and sorts rows, keeping the selection on the same program.
func (m *model) rebuild() {
	var keep uint
	if p := m.selected(); p != nil {
		keep = p.ID
	}

	m.rows = m.rows[:0]
	f := strings.ToLower(m.filter)
	for _, p := range m.byID {
		if f == "" || strings.Contains(strings.ToLower(p.Name), f) || strings.Contains(p.Status, f) {
			m.rows = append(m.rows, p)
		}
	}
	key := sorts[m.sortBy]
	sort.SliceStable(m.rows, func(i, j int) bool {
		a, b := m.rows[i], m.rows[j]
		switch key {
		case "name":
			return a.Name < b.Name
		case "cpu":
			return cpu(a) > cpu(b)
		case "mem":
			return mem(a) > mem(b)
		case "state":
			if a.Status != b.Status {
				return a.Status < b.Status
			}
		}
		return a.ID < b.ID
	})

	m.cursor = min(m.cursor, len(m.rows)-1)
	for i, p := range m.rows {
		if p.ID == keep {
			m.cursor = i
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

// followSelected points the log pane at the selected program: recent
// history first, then the live output stream.
func (m *model) followSelected() tea.Cmd {
	p := m.selected()
	if !m.showLogs || p == nil {
		return nil
	}
	if p.ID == m.logID && m.logSub != nil {
		return nil
	}
	m.unfollow()
	id := p.ID
	m.logID = id
	m.logLines, m.logSeqs = m.logLines[:0], m.logSeqs[:0]
	m.logs.SetContent("")

	sub, err := m.c.Follow(models.IDString(id), func(l models.Line) {
		m.bus.send(linesMsg{id: id, lines: []models.Line{l}})
	})
	if err == nil {
		m.logSub = sub
	}
	return func() tea.Msg {
		resp, err := m.c.Tail(&models.Program{ID: id}, 500, 0)
		if err != nil || resp.Err() != nil {
			return nil
		}
		return linesMsg{id: id, lines: resp.Lines, reset: true}
	}
}

func (m *model) addLogLine(seq uint64, text string) {
	m.logLines = append(m.logLines, text)
	m.logSeqs = append(m.logSeqs, seq)
}

func (m *model) unfollow() {
	if m.logSub != nil {
		_ = m.logSub.Unsubscribe()
		m.logSub = nil
	}
	m.logID = 0
}

func (m *model) addEvent(ev models.Event) {
	line := fmt.Sprintf("%s %s %s", time.UnixMilli(ev.Time).Format("15:04:05"), ev.Program, ev.State)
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

// layout sizes the log pane to the bottom half of the screen.
func (m *model) layout() {
	h := 0
	if m.showLogs {
		h = max(m.height/2-2, 3)
	}
	m.logs.SetWidth(max(m.width, 20))
	m.logs.SetHeight(h)
	m.input.SetWidth(max(m.width-12, 10))
}

func formatLine(l models.Line) string {
	t := time.UnixMilli(l.Time).Format("15:04:05")
	if l.Stream == models.Stderr {
		return styleDim.Render(t) + " " + styleErr.Render(l.Text)
	}
	return styleDim.Render(t) + " " + l.Text
}
