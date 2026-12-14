package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

func (m *model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch m.mode {
	case modeInput, modeFilter:
		return m.inputKey(msg, k)

	case modeConfirmDelete:
		m.mode = modeNormal
		if k == "y" {
			return m, m.act("deleted", func(c *pclient.Client, ref *models.Program) (*models.Response, error) {
				return c.Delete(ref)
			})
		}
		m.setFlash("delete cancelled")
		return m, nil

	case modeHelp:
		m.mode = modeNormal
		return m, nil
	}

	// Keys that work the same in every pane.
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.mode = modeHelp
		return m, nil
	case "esc":
		return m, m.back()
	case "h", "left":
		m.focusLeft()
		return m, nil
	case "l", "right":
		return m, m.focusRight()
	case "tab":
		return m, m.focusNext()
	case "t":
		m.setTheme((m.theme + 1) % len(Themes))
		m.setFlash("theme " + m.th().Name)
		return m, nil
	case "R":
		m.setFlash("refreshed")
		return m, m.fetch
	case "/":
		m.mode = modeFilter
		m.input.SetValue(m.filter)
		m.input.Prompt = " filter › "
		m.input.Placeholder = "name, state or server"
		return m, m.input.Focus()
	case "o":
		m.sortBy = (m.sortBy + 1) % len(sorts)
		m.rebuild()
		m.setFlash("sort by " + sorts[m.sortBy])
		return m, m.followSelected()
	}

	switch m.focus {
	case paneServers:
		return m, m.serversKey(k)
	case paneLogs:
		switch k {
		case "s", "x", "r", "d", "i":
			// The logs are the selected program's, so its actions work here.
			return m, m.mainKey(k)
		}
		m.logsKey(k)
		return m, nil
	}
	return m, m.mainKey(k)
}

func (m *model) inputKey(msg tea.KeyPressMsg, k string) (tea.Model, tea.Cmd) {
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
		return m, m.act("sent", func(c *pclient.Client, ref *models.Program) (*models.Response, error) {
			return c.Input(ref, value+"\n")
		})
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == modeFilter {
		m.filter = m.input.Value()
		m.rebuild()
	}
	return m, cmd
}

// mainKey handles keys for the program table and the program view.
func (m *model) mainKey(k string) tea.Cmd {
	switch k {
	case "up", "k":
		m.move(-1)
		return m.followSelected()
	case "down", "j":
		m.move(1)
		return m.followSelected()
	case "home", "g":
		m.cursor = 0
		return m.followSelected()
	case "end", "G":
		m.cursor = len(m.rows) - 1
		return m.followSelected()
	case "space", "enter":
		if m.selected() != nil {
			m.detail = !m.detail
		}
		return nil
	case "s":
		return m.act("started", func(c *pclient.Client, ref *models.Program) (*models.Response, error) {
			return c.Start(ref)
		})
	case "x":
		return m.act("stopped", func(c *pclient.Client, ref *models.Program) (*models.Response, error) {
			return c.Stop(ref)
		})
	case "r":
		return m.act("restarted", func(c *pclient.Client, ref *models.Program) (*models.Response, error) {
			return c.Restart(ref)
		})
	case "d":
		if p := m.selected(); p != nil {
			m.mode = modeConfirmDelete
			m.setFlash(fmt.Sprintf("delete %s? y/n", p.Name))
		}
		return nil
	case "i":
		if p := m.selected(); p != nil {
			m.mode = modeInput
			m.input.Reset()
			m.input.Prompt = " stdin › "
			m.input.Placeholder = "a line for " + p.Name
			return m.input.Focus()
		}
	case "f":
		m.toggleFollow()
	case "pgup", "ctrl+u":
		m.logs.HalfPageUp()
		m.follow = false
	case "pgdown", "ctrl+d":
		m.logs.HalfPageDown()
		m.follow = m.logs.AtBottom()
	}
	return nil
}

// serversKey handles keys for the servers pane: moving the cursor changes
// what the main pane shows.
func (m *model) serversKey(k string) tea.Cmd {
	was := m.scopeCursor
	switch k {
	case "up", "k":
		m.scopeCursor = max(m.scopeCursor-1, 0)
	case "down", "j":
		m.scopeCursor = min(m.scopeCursor+1, len(m.nodes))
	case "home", "g":
		m.scopeCursor = 0
	case "end", "G":
		m.scopeCursor = len(m.nodes)
	case "space", "enter":
		m.focus = paneMain
		return nil
	}
	if m.scopeCursor == was {
		return nil
	}
	m.cursor = 0
	m.detail = false
	m.rebuild()
	return m.followSelected()
}

// logsKey handles keys for the logs pane.
func (m *model) logsKey(k string) {
	switch k {
	case "up", "k":
		m.logs.ScrollUp(1)
		m.follow = false
	case "down", "j":
		m.logs.ScrollDown(1)
		m.follow = m.logs.AtBottom()
	case "pgup", "ctrl+u":
		m.logs.HalfPageUp()
		m.follow = false
	case "pgdown", "ctrl+d", "space":
		m.logs.HalfPageDown()
		m.follow = m.logs.AtBottom()
	case "home", "g":
		m.logs.GotoTop()
		m.follow = false
	case "end", "G":
		m.logs.GotoBottom()
		m.follow = true
	case "f":
		m.toggleFollow()
	}
}

func (m *model) toggleFollow() {
	m.follow = !m.follow
	if m.follow {
		m.logs.GotoBottom()
		m.setFlash("following")
	} else {
		m.setFlash("paused")
	}
}

// back closes the innermost thing open: the logs pane, then the program
// view, then the filter.
func (m *model) back() tea.Cmd {
	switch {
	case m.showLogs && m.logsGoal > 0:
		return m.closeLogs()
	case m.detail:
		m.detail = false
	case m.filter != "":
		m.filter = ""
		m.rebuild()
		return m.followSelected()
	case m.focus == paneServers:
		m.focus = paneMain
	}
	return nil
}

func (m *model) focusLeft() {
	switch m.focus {
	case paneLogs:
		m.focus = paneMain
	case paneMain:
		if m.cluster() {
			m.focus = paneServers
		}
	}
}

// focusRight moves the focus right, opening the logs pane when there is
// nothing to the right of the main pane.
func (m *model) focusRight() tea.Cmd {
	switch m.focus {
	case paneServers:
		m.focus = paneMain
	case paneMain:
		if m.selected() == nil {
			return nil
		}
		m.focus = paneLogs
		if !m.showLogs || m.logsGoal == 0 {
			return m.openLogs()
		}
	}
	return nil
}

// focusNext cycles the focus through the open panes.
func (m *model) focusNext() tea.Cmd {
	switch m.focus {
	case paneServers:
		m.focus = paneMain
	case paneMain:
		if m.showLogs && m.logsGoal > 0 {
			m.focus = paneLogs
		} else if m.cluster() {
			m.focus = paneServers
		}
	case paneLogs:
		if m.cluster() {
			m.focus = paneServers
		} else {
			m.focus = paneMain
		}
	}
	return nil
}
