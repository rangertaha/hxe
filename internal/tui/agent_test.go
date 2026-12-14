package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/nats-io/nats.go"

	"github.com/rangertaha/hxe/internal/agent"
	"github.com/rangertaha/hxe/internal/config"
	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
	"github.com/rangertaha/hxe/internal/shim"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv(shim.EnvShim); dir != "" {
		if err := shim.Main(dir); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// liveClient starts an agent and returns a client connected to it.
func liveClient(t *testing.T) *pclient.Client {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "agent.hcl")
	if err := os.WriteFile(file, []byte(`
banner = false
server "hxe" {
  port    = -1
  metrics = "off"
}
service "programs" {
  stop_on_exit = true
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.NewAgentConfig(config.AgentFileOpts(file))
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	nc, err := nats.Connect(a.URL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		nc.Close()
		cancel()
		<-done
	})
	return pclient.New(nc, 5*time.Second)
}

// harness plays the bubbletea runtime: commands run in the background and
// their messages are fed to the model by pump, on the test goroutine.
// Commands that never finish quickly (cursor blink, refresh ticks) just
// don't deliver.
type harness struct {
	m    *model
	msgs chan tea.Msg
}

func newHarness(m *model) *harness {
	return &harness{m: m, msgs: make(chan tea.Msg, 1024)}
}

func (h *harness) exec(cmd tea.Cmd) {
	if cmd != nil {
		go func() { h.msgs <- cmd() }()
	}
}

// pump handles every message that is ready, waiting briefly for more.
func (h *harness) pump() {
	for {
		select {
		case msg := <-h.msgs:
			switch msg := msg.(type) {
			case nil:
			case tea.BatchMsg:
				for _, c := range msg {
					h.exec(c)
				}
			default:
				_, next := h.m.Update(msg)
				h.exec(next)
			}
		case <-time.After(20 * time.Millisecond):
			return
		}
	}
}

func (h *harness) press(keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "pgup":
			msg = tea.KeyPressMsg{Code: tea.KeyPgUp}
		case "pgdown":
			msg = tea.KeyPressMsg{Code: tea.KeyPgDown}
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		default:
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		_, cmd := h.m.Update(msg)
		h.exec(cmd)
		h.pump()
	}
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		_, cmd := h.m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		h.exec(cmd)
	}
	h.pump()
}

func (h *harness) waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		h.pump()
		if cond() {
			return
		}
		h.exec(h.m.fetch)
	}
	t.Fatalf("timed out waiting for %s; flash %q\n%s", what, h.m.flash, h.m.render())
}

// Drives the TUI with key presses against a real server.
func TestKeysAgainstServer(t *testing.T) {
	c := liveClient(t)
	for _, p := range []*models.Program{
		{Name: "echo", Exec: `while read l; do echo "got $l"; done`, Enabled: true},
		{Name: "idle", Exec: "sleep 60", Enabled: true},
	} {
		if _, err := c.Create(p); err != nil {
			t.Fatal(err)
		}
	}

	m := newModel(c, &bus{}, "test")
	h := newHarness(m)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	if v := m.View(); v.WindowTitle != "hxe" || !v.AltScreen {
		t.Errorf("view: %+v", v)
	}
	h.exec(m.fetch)
	h.waitUntil(t, "program list", func() bool { return len(m.rows) == 2 })
	if len(m.rows) != 2 || m.selected().Name != "echo" {
		t.Fatalf("rows: %s", names(m))
	}

	// Start the selected program, send it a line and see it in the log pane.
	h.press("s")
	h.waitUntil(t, "echo running", func() bool { return byName(m, "echo").Status == models.StateRunning })
	h.press("i")
	if m.mode != modeInput {
		t.Fatalf("mode %v after i", m.mode)
	}
	h.typeText("hello")
	h.press("enter")
	h.waitUntil(t, "input sent", func() bool { return strings.Contains(m.flash, "echo sent") })
	// Open the logs pane. Live lines go through the bubbletea program,
	// which the test doesn't run, so the pane shows the history it loads.
	h.press("l")
	if !m.showLogs || m.focus != paneLogs {
		t.Fatalf("l: showLogs %v focus %v", m.showLogs, m.focus)
	}
	h.waitUntil(t, "output in log pane", func() bool {
		return strings.Contains(strings.Join(m.logText, "\n"), "got hello")
	})

	// Restart, then stop.
	h.press("r")
	h.waitUntil(t, "restarted", func() bool { return strings.Contains(m.flash, "restarted") })
	h.press("x")
	h.waitUntil(t, "echo stopped", func() bool { return byName(m, "echo").Status != models.StateRunning })

	// Stopping a stopped program shows the error.
	h.press("x")
	h.waitUntil(t, "error for second stop", func() bool { return strings.HasPrefix(m.flash, "error: echo") })

	// Back to the table, then navigation and view toggles.
	h.press("h")
	h.press("down")
	if m.selected().Name != "idle" {
		t.Errorf("after down: %s", m.selected().Name)
	}
	h.press("up", "G", "g", "j", "k", "o", "f", "f", "pgup", "pgdown", "space", "esc", "esc", "R", "?", "x")
	if m.mode != modeNormal {
		t.Errorf("help did not close: %v", m.mode)
	}

	// Filter, then clear it with esc.
	h.press("/")
	h.typeText("idl")
	if names(m) != "idle" {
		t.Errorf("filter: %s", names(m))
	}
	h.press("esc")
	if m.filter != "" || len(m.rows) != 2 {
		t.Errorf("esc kept filter %q", m.filter)
	}
	h.press("/")
	h.typeText("echo")
	h.press("enter")
	if m.filter != "echo" {
		t.Errorf("filter enter: %q", m.filter)
	}
	h.press("/", "esc")

	// Cancelled and confirmed delete.
	h.press("g", "d", "n")
	if len(m.progs) != 2 || m.flash != "delete cancelled" {
		t.Errorf("cancel delete: %d %q", len(m.progs), m.flash)
	}
	h.press("d", "y")
	h.waitUntil(t, "deleted", func() bool { return len(m.progs) == 1 })

	// Input mode can be left with esc.
	h.press("i", "esc")
	if m.mode != modeNormal {
		t.Errorf("esc from input: %v", m.mode)
	}

	m.unfollow()
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd == nil {
		t.Error("q did not quit")
	}
}

func byName(m *model, name string) *models.Program {
	for _, p := range m.progs {
		if p.Name == name {
			return p
		}
	}
	return &models.Program{}
}
