package tui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

const (
	serversW   = 26 // width of the servers pane
	sparkLen   = 10
	sparkRunes = "▁▂▃▄▅▆▇█"
)

func (m *model) th() Theme { return Themes[m.theme] }

func (m *model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "hxe"
	v.BackgroundColor = m.th().Bg
	return v
}

func (m *model) render() string {
	if m.width == 0 {
		return "loading…"
	}
	h := max(m.height-2, 3)
	var body []string
	if m.mode == modeHelp {
		body = m.helpView(h)
	} else {
		body = m.panes(h)
	}
	lines := append([]string{m.header()}, body...)
	lines = append(lines, m.footer())
	return strings.Join(lines, "\n")
}

// panes lays out the servers, main and logs panes side by side.
func (m *model) panes(h int) []string {
	var cols [][]string
	w := m.width
	if m.cluster() && w >= 60 {
		cols = append(cols, m.serversPane(serversW, h))
		w -= serversW
	}
	logsW := 0
	if m.showLogs && m.logsW > 0 {
		logsW = min(m.logsW, max(w-20, 0))
	}
	if m.detail && m.selected() != nil {
		cols = append(cols, m.programPane(w-logsW, h))
	} else {
		cols = append(cols, m.tablePane(w-logsW, h))
	}
	if logsW >= 6 {
		cols = append(cols, m.logsPane(logsW, h))
	}
	out := make([]string, h)
	for i := range out {
		var b strings.Builder
		for _, c := range cols {
			b.WriteString(c[i])
		}
		out[i] = b.String()
	}
	return out
}

func (m *model) header() string {
	t := m.th()
	progs := m.inScope()
	running, failed, stopped := 0, 0, 0
	var cpuTotal float64
	var memTotal uint64
	for _, p := range progs {
		switch p.Status {
		case models.StateRunning:
			running++
		case models.StateFailed:
			failed++
		case models.StateStopped, "":
			stopped++
		}
		cpuTotal += max(cpu(p), 0)
		memTotal += mem(p)
	}

	left := paintBold(" hxe ", t.Bg, t.Accent)
	scope := m.scope()
	switch {
	case scope != "":
		left += paintBold(" "+scope+" ", t.Fg, t.Select)
	case m.cluster():
		left += paintBold(fmt.Sprintf(" overview · %d servers ", len(m.nodes)), t.Fg, t.Select)
	case len(m.nodes) == 1:
		left += paintBold(" "+m.nodes[0].Name+" ", t.Fg, t.Select)
	}
	left += paint(" "+m.server+" ", t.Muted, t.Panel)

	stat := func(label string, n int) string {
		dot := "●"
		if label == models.StateStopped {
			dot = "○"
		}
		return paint(dot+" ", t.stateColor(label), t.Panel) + paint(fmt.Sprintf("%d %s  ", n, label), t.Fg, t.Panel)
	}
	right := paint(fmt.Sprintf("%d programs  ", len(progs)), t.Fg, t.Panel) +
		stat(models.StateRunning, running) + stat(models.StateFailed, failed) + stat(models.StateStopped, stopped) +
		paint(fmt.Sprintf("cpu %.1f%%  mem %s ", cpuTotal, bytesHuman(memTotal)), t.Muted, t.Panel)
	return spread(left, right, m.width, t.Panel)
}

// spread puts left and right at the two ends of a line of width w, filled
// with bg. If they don't fit, right is cut first.
func spread(left, right string, w int, bg color.Color) string {
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		right = ansi.Truncate(right, max(w-lipgloss.Width(left)-1, 0), "")
		gap = w - lipgloss.Width(left) - lipgloss.Width(right)
	}
	fill := lipgloss.NewStyle().Background(bg)
	return ansi.Truncate(left+fill.Render(strings.Repeat(" ", max(gap, 0)))+right, w, "")
}

// box draws a rounded panel w wide and h high around body, with title at
// the top left, note at the top right and foot at the bottom right. The
// focused panel's border is in the accent color.
func (m *model) box(w, h int, title, note, foot string, focused bool, body []string) []string {
	t := m.th()
	iw := max(w-4, 1)
	bc, tc := t.Border, t.Muted
	if focused {
		bc, tc = t.Accent, t.Accent
	}
	b := func(s string) string { return paint(s, bc, t.Bg) }

	// ╭─ title ──── note ─╮
	title = ansi.Truncate(title, max(w-6, 0), "…")
	top := b("╭─") + paintBold(" "+title+" ", tc, t.Bg)
	used := 2 + lipgloss.Width(title) + 2
	if fill := w - used - lipgloss.Width(note) - 4; note != "" && fill >= 1 {
		top += b(strings.Repeat("─", fill)) + paint(" "+note+" ", t.Muted, t.Bg) + b("─╮")
	} else {
		top += b(strings.Repeat("─", max(w-used-1, 0)) + "╮")
	}
	if title == "" {
		top = b("╭" + strings.Repeat("─", max(w-2, 0)) + "╮")
	}

	out := []string{ansi.Truncate(top, w, "")}
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(body) {
			line = ansi.Truncate(body[i], iw, "")
		}
		pad := paint(strings.Repeat(" ", max(iw-lipgloss.Width(line), 0)), t.Fg, t.Bg)
		out = append(out, b("│ ")+line+pad+b(" │"))
	}

	bottom := b("╰" + strings.Repeat("─", max(w-2, 0)) + "╯")
	if foot != "" {
		foot = ansi.Truncate(foot, max(w-8, 0), "…")
		bottom = b("╰"+strings.Repeat("─", max(w-lipgloss.Width(foot)-5, 0))) + paint(" "+foot+" ", t.Muted, t.Bg) + b("─╯")
	}
	return append(out, ansi.Truncate(bottom, w, ""))
}

// The servers pane lists the overview and each server in the cluster.
func (m *model) serversPane(w, h int) []string {
	t := m.th()
	iw := w - 4
	focused := m.focus == paneServers
	type entry struct {
		name, label string
		progs       []*models.Program
	}
	entries := []entry{{label: "overview"}}
	for _, n := range m.nodes {
		entries = append(entries, entry{name: n.Name, label: n.Name})
	}
	for _, p := range m.progs {
		entries[0].progs = append(entries[0].progs, p)
		for i := 1; i < len(entries); i++ {
			if entries[i].name == p.Node {
				entries[i].progs = append(entries[i].progs, p)
			}
		}
	}

	var body []string
	for i, e := range entries {
		running, failed := 0, 0
		for _, p := range e.progs {
			switch p.Status {
			case models.StateRunning:
				running++
			case models.StateFailed:
				failed++
			}
		}
		bg := t.Bg
		if i == m.scopeCursor {
			bg = t.Select
		}
		icon, ic := "●", t.Running
		switch {
		case i == 0:
			icon, ic = "◆", t.Accent
		case failed > 0:
			ic = t.Error
		case running == 0:
			icon, ic = "○", t.Muted
		}
		count := fmt.Sprintf("%d/%d", running, len(e.progs))
		mark := paint(" ", t.Fg, bg)
		if i == m.scopeCursor && focused {
			mark = paint("▌", t.Accent, bg)
		}
		name := cell(e.label, max(iw-len(count)-4, 1), false)
		line := mark + paint(icon+" ", ic, bg) + paintBold(name, t.Fg, bg) + paint(" "+count, t.Muted, bg)
		body = append(body, line)
		if i == 0 {
			body = append(body, paint(strings.Repeat("─", iw), t.Border, t.Bg))
		}
	}

	// Totals for the highlighted entry.
	if cur := m.scopeCursor; cur < len(entries) {
		var cpuT float64
		var memT uint64
		for _, p := range entries[cur].progs {
			cpuT += max(cpu(p), 0)
			memT += mem(p)
		}
		body = append(body, "", paint(" cpu ", t.Muted, t.Bg)+paint(fmt.Sprintf("%.1f%%", cpuT), t.Fg, t.Bg),
			paint(" mem ", t.Muted, t.Bg)+paint(bytesHuman(memT), t.Fg, t.Bg))
		if cur > 0 {
			body = append(body, paint(" ver ", t.Muted, t.Bg)+paint(m.nodes[cur-1].Version, t.Fg, t.Bg))
		}
	}
	return m.box(w, h, "servers", "", "", focused, body)
}

// column is one column of the program table.
type column struct {
	name  string
	width int
	right bool
	prio  int // the column with the highest prio goes first when space runs out
}

var (
	colID      = column{"ID", 4, false, 4}
	colNode    = column{"SERVER", 10, false, 5}
	colName    = column{"NAME", 16, false, 0}
	colState   = column{"STATE", 10, false, 1}
	colPID     = column{"PID", 7, true, 7}
	colCPU     = column{"CPU%", 6, true, 2}
	colSpark   = column{"CPU", sparkLen, false, 8}
	colMem     = column{"MEM", 7, true, 3}
	colUptime  = column{"UPTIME", 7, true, 6}
	colRst     = column{"RST", 3, true, 9}
	colOutput  = column{"OUT", 7, true, 10}
	colCommand = column{"COMMAND", 0, false, 11} // takes what's left
)

const commandMin = 12

// columns picks the columns that fit in w.
func (m *model) columns(w int) []column {
	cols := []column{colID}
	if m.cluster() && m.scope() == "" {
		cols = append(cols, colNode)
	}
	cols = append(cols, colName, colState, colPID, colCPU, colSpark, colMem, colUptime, colRst, colOutput, colCommand)
	need := func(cs []column) int {
		n := 1 // selection marker
		for _, c := range cs {
			if c == colCommand {
				n += commandMin + 1
			} else {
				n += c.width + 1
			}
		}
		return n
	}
	for need(cols) > w && len(cols) > 1 {
		drop := 0
		for i, c := range cols {
			if c.prio > cols[drop].prio {
				drop = i
			}
		}
		cols = append(cols[:drop], cols[drop+1:]...)
	}
	return cols
}

// cellWidth is c's width; the command column gets what's left of w.
func cellWidth(c column, cols []column, w int) int {
	if c.width > 0 {
		return c.width
	}
	used := 1
	for _, o := range cols {
		used += o.width + 1
	}
	return max(w-used+1, 1)
}

func (m *model) tablePane(w, h int) []string {
	t := m.th()
	iw := w - 4
	cols := m.columns(iw)
	focused := m.focus == paneMain

	var head strings.Builder
	head.WriteString(paint(" ", t.Accent, t.Panel))
	for i, c := range cols {
		name := c.name
		if strings.EqualFold(sorts[m.sortBy], strings.TrimSuffix(c.name, "%")) {
			name += "▾"
		}
		head.WriteString(paintBold(cell(name, cellWidth(c, cols, iw), c.right), t.Accent, t.Panel))
		if i < len(cols)-1 {
			head.WriteString(paint(" ", t.Accent, t.Panel))
		}
	}
	hs := head.String()
	body := []string{hs + paint(strings.Repeat(" ", max(iw-lipgloss.Width(hs), 0)), t.Fg, t.Panel)}

	rows := max(h-3, 1)
	start := 0
	if m.cursor >= rows {
		start = m.cursor - rows + 1
	}
	for i := 0; i < rows && start+i < len(m.rows); i++ {
		idx := start + i
		body = append(body, m.renderRow(m.rows[idx], idx == m.cursor, focused, cols, iw))
	}
	if len(m.rows) == 0 {
		msg := "no programs yet: hxe program create <file.hcl>"
		if m.filter != "" {
			msg = "no programs match " + m.filter
		}
		body = append(body, "", paint("  "+msg, t.Muted, t.Bg))
	}

	title := "programs"
	if s := m.scope(); s != "" {
		title = s + " · programs"
	}
	note := fmt.Sprintf("%d/%d", min(m.cursor+1, len(m.rows)), len(m.rows))
	if m.filter != "" {
		note = "filter " + m.filter + " · " + note
	}
	foot := ""
	if len(m.events) > 0 {
		foot = m.events[len(m.events)-1]
	}
	return m.box(w, h, title, note, foot, focused, body)
}

func (m *model) renderRow(p *models.Program, selected, focused bool, cols []column, w int) string {
	t := m.th()
	bg, fg := t.Bg, t.Fg
	if selected {
		bg = t.Select
	}

	state := p.Status
	if state == "" {
		state = models.StateStopped
	}
	cpuS, memS, up, out, pid := "-", "-", "-", "-", "-"
	if mt := p.Metrics; mt != nil {
		if p.PID != 0 {
			cpuS = fmt.Sprintf("%.1f", mt.CPUPercent)
			memS = bytesHuman(mt.RSSBytes)
			up = shortDuration(time.Duration(mt.UptimeMs) * time.Millisecond)
		}
		out = bytesHuman(mt.StdoutBytes + mt.StderrBytes)
	}
	if p.PID != 0 {
		pid = fmt.Sprint(p.PID)
	}

	var b strings.Builder
	if selected && focused {
		b.WriteString(paint("▌", t.Accent, bg))
	} else {
		b.WriteString(paint(" ", fg, bg))
	}
	for i, c := range cols {
		cw := cellWidth(c, cols, w)
		txt, cfg, bold := "", fg, false
		switch c {
		case colID:
			txt, cfg = fmt.Sprint(p.ID), t.Muted
		case colNode:
			txt, cfg = p.Node, t.Info
		case colName:
			txt, bold = p.Name, selected
		case colState:
			dot := "●"
			if state == models.StateStopped || state == models.StateExited {
				dot = "○"
			}
			txt, cfg = dot+" "+state, t.stateColor(state)
		case colPID:
			txt, cfg = pid, t.Muted
		case colCPU:
			txt = cpuS
		case colSpark:
			txt, cfg = m.spark(keyOf(p)), t.Spark
		case colMem:
			txt = memS
		case colUptime:
			txt, cfg = up, t.Muted
		case colRst:
			txt, cfg = fmt.Sprint(p.Restarts), t.Muted
			if p.Restarts > 0 {
				cfg = t.Warn
			}
		case colOutput:
			txt, cfg = out, t.Muted
		case colCommand:
			txt, cfg = oneLine(p.Exec), t.Muted
		}
		if bold {
			b.WriteString(paintBold(cell(txt, cw, c.right), cfg, bg))
		} else {
			b.WriteString(paint(cell(txt, cw, c.right), cfg, bg))
		}
		if i < len(cols)-1 {
			b.WriteString(paint(" ", fg, bg))
		}
	}
	line := b.String()
	return line + paint(strings.Repeat(" ", max(w-lipgloss.Width(line), 0)), fg, bg)
}

// oneLine joins a multi-line command into one line.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// spark draws the program's last sparkLen CPU samples, scaled to their peak.
func (m *model) spark(k pkey) string {
	h := m.hist[k]
	if h == nil || len(h.cpu) == 0 {
		return ""
	}
	vals := h.cpu[max(len(h.cpu)-sparkLen, 0):]
	peak := 1.0
	for _, v := range vals {
		peak = max(peak, v)
	}
	runes := []rune(sparkRunes)
	var b strings.Builder
	for _, v := range vals {
		i := int(v / peak * float64(len(runes)-1))
		b.WriteRune(runes[min(max(i, 0), len(runes)-1)])
	}
	return b.String()
}

// chart draws vals as an area chart w wide and h high, newest at the
// right, scaled to peak.
func chart(vals []float64, w, h int, peak float64, fg, bg color.Color) []string {
	vals = vals[max(len(vals)-w, 0):]
	runes := []rune(" ▁▂▃▄▅▆▇█")
	out := make([]string, h)
	for row := 0; row < h; row++ {
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", w-len(vals)))
		level := h - 1 - row // 0 is the bottom row
		for _, v := range vals {
			eighths := 0
			if peak > 0 {
				eighths = int(v / peak * float64(h*8))
			}
			b.WriteRune(runes[min(max(eighths-level*8, 0), 8)])
		}
		out[row] = paint(b.String(), fg, bg)
	}
	return out
}

// programPane shows the selected program's live stats.
func (m *model) programPane(w, h int) []string {
	t := m.th()
	p := m.selected()
	iw := w - 4
	hist := m.hist[keyOf(p)]
	if hist == nil {
		hist = &history{}
	}
	mt := p.Metrics
	if mt == nil {
		mt = &models.Metrics{}
	}

	state := p.Status
	if state == "" {
		state = models.StateStopped
	}
	label := func(s string) string { return paint(s, t.Muted, t.Bg) }
	value := func(s string) string { return paint(s, t.Fg, t.Bg) }
	sep := paint("   ", t.Fg, t.Bg)

	cpuNow, memNow, up, pid := "-", "-", "-", "-"
	if p.PID != 0 {
		cpuNow = fmt.Sprintf("%.1f%%", mt.CPUPercent)
		memNow = bytesHuman(mt.RSSBytes)
		up = shortDuration(time.Duration(mt.UptimeMs) * time.Millisecond)
		pid = fmt.Sprint(p.PID)
	}

	status := paintBold("● "+state, t.stateColor(state), t.Bg) + sep +
		label("pid ") + value(pid) + sep + label("up ") + value(up) + sep +
		label("restarts ") + value(fmt.Sprint(p.Restarts)) + sep + label("starts ") + value(fmt.Sprint(mt.Starts))
	if state == models.StateFailed || state == models.StateExited {
		status += sep + label("exit ") + paint(fmt.Sprint(p.ExitCode), t.Error, t.Bg)
	}
	body := []string{status, ""}

	// The two charts share the space the details leave.
	details := m.programDetails(p, iw)
	chartH := min(max((h-2-len(body)-len(details)-4)/2, 1), 8)

	peakCPU := 0.0
	for _, v := range hist.cpu {
		peakCPU = max(peakCPU, v)
	}
	body = append(body, spread(paintBold("CPU ", t.Spark, t.Bg)+value(cpuNow),
		label(fmt.Sprintf("peak %.1f%%", peakCPU)), iw, t.Bg))
	body = append(body, chart(hist.cpu, iw, chartH, max(peakCPU*1.25, 1), t.Spark, t.Bg)...)
	body = append(body, "")

	peakMem := 0.0
	for _, v := range hist.mem {
		peakMem = max(peakMem, v)
	}
	body = append(body, spread(paintBold("MEM ", t.Info, t.Bg)+value(memNow),
		label("peak "+bytesHuman(uint64(peakMem))), iw, t.Bg))
	body = append(body, chart(hist.mem, iw, chartH, max(peakMem*1.25, 1), t.Info, t.Bg)...)
	body = append(body, "")
	body = append(body, details...)

	title := p.Name
	if m.cluster() {
		title = p.Node + ":" + p.Name
	}
	return m.box(w, h, title, fmt.Sprintf("#%d · esc back", p.ID), "", m.focus == paneMain, body)
}

func (m *model) programDetails(p *models.Program, w int) []string {
	t := m.th()
	mt := p.Metrics
	if mt == nil {
		mt = &models.Metrics{}
	}
	row := func(k, v string) string {
		return paint(cell(k, 10, false), t.Muted, t.Bg) + paint(ansi.Truncate(v, max(w-10, 1), "…"), t.Fg, t.Bg)
	}
	out := []string{row("command", oneLine(p.Exec))}
	if p.Desc != "" {
		out = append(out, row("about", p.Desc))
	}
	if p.Dir != "" {
		out = append(out, row("dir", p.Dir))
	}
	return append(out,
		row("output", fmt.Sprintf("stdout %s   stderr %s   stdin %s",
			bytesHuman(mt.StdoutBytes), bytesHuman(mt.StderrBytes), bytesHuman(mt.StdinBytes))),
		row("cpu time", (time.Duration(mt.CPUTimeMs)*time.Millisecond).String()),
		row("options", fmt.Sprintf("autostart %v   enabled %v   retries %d", p.Autostart, p.Enabled, p.Retries)))
}

func (m *model) logsPane(w, h int) []string {
	title := "logs"
	if p := m.selected(); p != nil {
		title = p.Name + " · logs"
	}
	note := "following"
	if !m.follow {
		note = "paused"
	}
	return m.box(w, h, title, note, "", m.focus == paneLogs, strings.Split(m.logs.View(), "\n"))
}

func (m *model) footer() string {
	t := m.th()
	switch m.mode {
	case modeInput, modeFilter:
		return spread(m.input.View(), "", m.width, t.Bg)
	}
	if m.flash != "" && time.Since(m.flashAt) < flashFor {
		fg := t.Accent
		if strings.HasPrefix(m.flash, "error") {
			fg = t.Error
		}
		return spread(paint(" "+m.flash, fg, t.Bg), "", m.width, t.Bg)
	}
	var keys []string
	switch {
	case m.focus == paneServers:
		keys = []string{"j/k", "server", "l", "programs", "esc", "back"}
	case m.focus == paneLogs:
		keys = []string{"j/k", "scroll", "G", "bottom", "f", "follow", "h", "programs", "esc", "close"}
	case m.detail:
		keys = []string{"j/k", "program", "s", "start", "x", "stop", "r", "restart", "i", "stdin", "l", "logs", "esc", "back"}
	default:
		keys = []string{"j/k", "move", "space", "stats", "l", "logs", "s", "start", "x", "stop", "r", "restart",
			"i", "stdin", "d", "delete", "/", "filter", "o", "sort"}
		if m.cluster() {
			keys = append(keys, "h", "servers")
		}
	}
	keys = append(keys, "t", "theme", "?", "help", "q", "quit")
	var b strings.Builder
	for i := 0; i < len(keys); i += 2 {
		b.WriteString(paintBold(" "+keys[i]+" ", t.Accent, t.Panel))
		b.WriteString(paint(" "+keys[i+1]+" ", t.Muted, t.Bg))
	}
	return spread(b.String(), paint(t.Name+" ", t.Muted, t.Bg), m.width, t.Bg)
}

var helpKeys = [][2]string{
	{"j k  ↓ ↑", "move between rows"},
	{"h l  ← →", "move between panes; l opens the logs"},
	{"tab", "next pane"},
	{"space enter", "live stats for one program"},
	{"esc", "go back, close the logs pane"},
	{"g G", "first, last"},
	{"s x r", "start, stop, restart"},
	{"d", "delete (asks first)"},
	{"i", "send a line to stdin"},
	{"f", "follow or pause the logs"},
	{"pgup pgdn", "scroll the logs"},
	{"/", "filter by name, state or server"},
	{"o", "sort by id, name, cpu, mem, state"},
	{"t", "next theme"},
	{"R", "refresh now"},
	{"q", "quit"},
}

// helpView is the key list and themes in a panel centered on h lines.
func (m *model) helpView(h int) []string {
	t := m.th()
	var body []string
	for _, k := range helpKeys {
		body = append(body, paintBold(cell(k[0], 14, false), t.Accent, t.Bg)+paint(k[1], t.Fg, t.Bg))
	}
	body = append(body, "", paintBold("themes", t.Muted, t.Bg))
	for i, th := range Themes {
		mark, fg := "  ", t.Muted
		if i == m.theme {
			mark, fg = "▸ ", t.Accent
		}
		body = append(body, paint(mark+th.Name, fg, t.Bg))
	}
	body = append(body, "", paint("any key closes this", t.Muted, t.Bg))

	pw := min(m.width, 60)
	ph := min(len(body)+2, h)
	panel := m.box(pw, ph, "hxe tui", "keys", "", true, body)
	pad := paint(strings.Repeat(" ", max((m.width-pw)/2, 0)), t.Fg, t.Bg)
	blank := spread("", "", m.width, t.Bg)
	var out []string
	for i := 0; i < max((h-ph)/2, 0); i++ {
		out = append(out, blank)
	}
	for _, l := range panel {
		out = append(out, spread(pad+l, "", m.width, t.Bg))
	}
	for len(out) < h {
		out = append(out, blank)
	}
	return out[:h]
}

// formatLine renders one log line: the time, then the text, in the
// error color for stderr.
func (m *model) formatLine(l models.Line) string {
	t := m.th()
	ts := paint(time.UnixMilli(l.Time).Format("15:04:05")+" ", t.Muted, t.Bg)
	if l.Stream == models.Stderr {
		return ts + paint(l.Text, t.Error, t.Bg)
	}
	return ts + paint(l.Text, t.Fg, t.Bg)
}

// cell pads or cuts s to w columns.
func cell(s string, w int, right bool) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) > w {
		if w == 1 {
			return string(r[:1])
		}
		return string(r[:w-1]) + "…"
	}
	padding := strings.Repeat(" ", w-len(r))
	if right {
		return padding + s
	}
	return s + padding
}

func shortDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd%02dh", int(d.Hours())/24, int(d.Hours())%24)
}

func bytesHuman(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := uint64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%c", float64(n)/float64(div), "KMGTPE"[exp])
}
