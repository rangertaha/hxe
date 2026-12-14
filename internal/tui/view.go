package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

var (
	styleHeader   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("24"))
	styleColumns  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("6"))
	styleSelected = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("14"))
	styleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	styleKey      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14"))
	stateStyles   = map[string]lipgloss.Style{
		models.StateRunning:  lipgloss.NewStyle().Foreground(lipgloss.Color("10")),
		models.StateStarting: lipgloss.NewStyle().Foreground(lipgloss.Color("11")),
		models.StateFailed:   lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true),
		models.StateExited:   lipgloss.NewStyle().Foreground(lipgloss.Color("12")),
		models.StateStopped:  lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
	}
)

// column widths: ID NAME STATE PID CPU MEM UPTIME RESTARTS OUTPUT COMMAND
var widths = []int{4, 20, 9, 8, 7, 9, 9, 4, 9}

func (m *model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "hxe top"
	return v
}

func (m *model) render() string {
	if m.width == 0 {
		return "loading…"
	}
	if m.mode == modeHelp {
		return help
	}

	var b strings.Builder
	b.WriteString(m.header())
	b.WriteByte('\n')

	tableHeight := m.height - 3 // header, columns, footer
	if m.showLogs {
		tableHeight -= m.logs.Height() + 1
	}
	tableHeight = max(tableHeight, 1)

	b.WriteString(fit(styleColumns, m.width, row("ID", "NAME", "STATE", "PID", "CPU%", "MEM", "UPTIME", "RST", "OUTPUT", "COMMAND")))
	b.WriteByte('\n')

	// Scroll the table so the cursor stays visible.
	start := 0
	if m.cursor >= tableHeight {
		start = m.cursor - tableHeight + 1
	}
	for i := 0; i < tableHeight; i++ {
		idx := start + i
		if idx >= len(m.rows) {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(m.renderRow(m.rows[idx], idx == m.cursor))
		b.WriteByte('\n')
	}

	if m.showLogs {
		title := " logs "
		if p := m.selected(); p != nil {
			title = fmt.Sprintf(" %s logs ", p.Name)
		}
		if !m.follow {
			title += "(paused, f to follow) "
		}
		b.WriteString(styleDim.Render(title + strings.Repeat("─", max(m.width-len(title), 0))))
		b.WriteByte('\n')
		b.WriteString(m.logs.View())
		b.WriteByte('\n')
	}

	b.WriteString(m.footer())
	return b.String()
}

func (m *model) header() string {
	running, failed := 0, 0
	var cpuTotal float64
	var memTotal uint64
	for _, p := range m.byID {
		switch p.Status {
		case models.StateRunning:
			running++
		case models.StateFailed:
			failed++
		}
		if c := cpu(p); c > 0 {
			cpuTotal += c
		}
		memTotal += mem(p)
	}
	s := fmt.Sprintf(" hxe top  %s   programs %d  running %d  failed %d   cpu %.1f%%  mem %s   sort:%s",
		m.server, len(m.byID), running, failed, cpuTotal, bytesHuman(memTotal), sorts[m.sortBy])
	if m.filter != "" {
		s += "  filter:" + m.filter
	}
	return fit(styleHeader, m.width, s)
}

func (m *model) renderRow(p *models.Program, selected bool) string {
	cpuS, memS, up, out := "-", "-", "-", "-"
	if mt := p.Metrics; mt != nil {
		if p.PID != 0 {
			cpuS = fmt.Sprintf("%.1f", mt.CPUPercent)
			memS = bytesHuman(mt.RSSBytes)
			up = shortDuration(time.Duration(mt.UptimeMs) * time.Millisecond)
		}
		out = bytesHuman(mt.StdoutBytes + mt.StderrBytes)
	}
	pid := "-"
	if p.PID != 0 {
		pid = fmt.Sprint(p.PID)
	}
	state := p.Status
	if state == "" {
		state = models.StateStopped
	}

	cells := []string{fmt.Sprint(p.ID), p.Name, state, pid, cpuS, memS, up, fmt.Sprint(p.Restarts), out, p.Exec}
	if selected {
		return fit(styleSelected, m.width, row(cells...))
	}
	// Color the state cell only.
	line := row(cells...)
	if st, ok := stateStyles[state]; ok {
		prefix := pad(cells[0], widths[0]) + " " + pad(cells[1], widths[1]) + " "
		if strings.HasPrefix(line, prefix) {
			line = prefix + st.Render(pad(state, widths[2])) + line[len(prefix)+widths[2]:]
		}
	}
	return truncate(line, m.width)
}

func (m *model) footer() string {
	switch m.mode {
	case modeInput, modeFilter:
		return m.input.View()
	}
	if m.flash != "" && time.Since(m.flashAt) < flashFor {
		return m.flash
	}
	if len(m.events) > 0 {
		return styleDim.Render(strings.Join(m.events, "  │  "))
	}
	keys := []string{"s", "start", "x", "stop", "r", "restart", "d", "delete", "i", "stdin", "l", "logs", "/", "filter", "o", "sort", "?", "help", "q", "quit"}
	var b strings.Builder
	for i := 0; i < len(keys); i += 2 {
		b.WriteString(styleKey.Render(keys[i]) + " " + keys[i+1] + "  ")
	}
	return b.String()
}

const help = `hxe top

  ↑/k ↓/j  select program        g/G      first / last
  s        start                 x        stop
  r        restart               d        delete (asks)
  i        send a line to stdin  l/enter  show/hide logs
  f        follow logs           pgup/dn  scroll logs
  /        filter by name/state  o        cycle sort (id, name, cpu, mem, state)
  R        refresh now           q        quit

Rows update from the server's metrics stream (metrics_interval), states
from its event stream and logs from the program's output stream.

press any key`

func row(cells ...string) string {
	parts := make([]string, len(cells))
	for i, c := range cells {
		if i < len(widths) {
			parts[i] = pad(c, widths[i])
		} else {
			parts[i] = c
		}
	}
	return strings.Join(parts, " ")
}

func pad(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s + strings.Repeat(" ", w-len(r))
}

func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w {
		r = r[:len(r)-1]
	}
	return string(r)
}

// fit renders s with style across the full width.
func fit(style lipgloss.Style, width int, s string) string {
	s = truncate(s, width)
	return style.Render(s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0)))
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
