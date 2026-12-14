package agent

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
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

const testConfig = `
banner = false
server "hxe" {
  host    = "127.0.0.1"
  port    = -1
  metrics = "127.0.0.1:0"
}
service "programs" {
  metrics_interval = "100ms"
}
`

func startAgent(t *testing.T, dir string) (*Agent, *pclient.Client) {
	t.Helper()
	a, c, _ := startAgentWith(t, dir, testConfig)
	return a, c
}

// startAgentWith runs an agent with the given agent.hcl. stop shuts it down
// early; it is also called at cleanup.
func startAgentWith(t *testing.T, dir, conf string) (a *Agent, c *pclient.Client, stop func()) {
	t.Helper()
	file := filepath.Join(dir, "agent.hcl")
	if err := os.WriteFile(file, []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.NewAgentConfig(config.AgentFileOpts(file))
	if err != nil {
		t.Fatal(err)
	}
	a, err = New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	<-a.Started()

	nc, err := nats.Connect(a.URL())
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	stop = func() {
		once.Do(func() {
			nc.Close()
			cancel()
			<-done
		})
	}
	t.Cleanup(stop)
	return a, pclient.New(nc, 5*time.Second), stop
}

// mustFor returns a check that fails t on a transport error or a
// non-success status.
func mustFor(t *testing.T) func(*models.Response, error) *models.Response {
	return func(resp *models.Response, err error) *models.Response {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := resp.Err(); err != nil {
			t.Fatal(err)
		}
		return resp
	}
}

// waitFor polls cond for up to 5s. An optional detail func describes the
// last state seen when it times out.
func waitFor(t *testing.T, what string, cond func() bool, detail ...func() string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(detail) > 0 {
		t.Fatalf("timed out waiting for %s (%s)", what, detail[0]())
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestEndToEnd(t *testing.T) {
	dir := t.TempDir()
	a, c := startAgent(t, dir)
	must := mustFor(t)

	var mu sync.Mutex
	var events []models.Event
	var streamed []string
	if _, err := c.Events("*", func(ev models.Event) { mu.Lock(); events = append(events, ev); mu.Unlock() }); err != nil {
		t.Fatal(err)
	}

	resp := must(c.Create(&models.Program{Name: "echo", Exec: `while read l; do echo "got $l"; done`, Enabled: true, Autostart: true}))
	id := resp.Programs[0].ID
	if _, err := c.Follow(models.IDString(id), func(l models.Line) { mu.Lock(); streamed = append(streamed, l.Text); mu.Unlock() }); err != nil {
		t.Fatal(err)
	}

	ref := &models.Program{Name: "echo"}
	resp = must(c.Start(ref))
	if p := resp.Programs[0]; p.Status != models.StateRunning || p.PID == 0 {
		t.Fatalf("start: %+v", p)
	}
	pid := resp.Programs[0].PID

	must(c.Input(ref, "ping\n"))
	var seen []models.Line
	waitFor(t, "output", func() bool {
		r, _ := c.Tail(ref, 10, 0)
		if r != nil {
			seen = r.Lines
		}
		return len(seen) == 1 && seen[0].Text == "got ping"
	}, func() string { return fmt.Sprintf("lines: %+v", seen) })
	waitFor(t, "streamed output", func() bool { mu.Lock(); defer mu.Unlock(); return len(streamed) == 1 })

	// Metrics stream and Prometheus
	got := make(chan *models.Program, 1)
	sub, _ := c.Watch(models.IDString(id), func(p *models.Program) {
		if p.Metrics != nil && p.Metrics.StdinBytes == 5 && p.Metrics.RSSBytes > 0 {
			select {
			case got <- p:
			default:
			}
		}
	})
	select {
	case <-got:
	case <-time.After(3 * time.Second):
		t.Error("no fresh metrics published")
	}
	sub.Unsubscribe()

	addr := a.MetricsAddr()
	if strings.HasSuffix(addr, ":0") {
		t.Fatalf("MetricsAddr %q has no real port", addr)
	}
	res, err := http.Get("http://" + addr + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	for _, want := range []string{
		`hxe_program_up{program="echo"} 1`,
		`hxe_program_state{program="echo",state="running"} 1`,
		`hxe_program_starts_total{program="echo"} 1`,
		`hxe_program_input_bytes_total{program="echo"} 5`,
		`hxe_program_output_bytes_total{program="echo",stream="stdout"}`,
		`hxe_program_resident_memory_bytes{program="echo"}`,
		`hxe_program_enabled{program="echo"} 1`,
		`hxe_request_duration_seconds_count{code="200",endpoint="start"}`,
		"go_goroutines",
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("/metrics missing %q", want)
		}
	}

	stats := must(c.Stats())
	for _, e := range stats.Endpoints {
		if e.Name == "input" && (e.Requests != 1 || e.AvgMs <= 0) {
			t.Errorf("input stats = %+v", e)
		}
	}

	// Errors come back as statuses
	if r, _ := c.Get(&models.Program{Name: "nope"}); r == nil || r.Status.Code != 404 {
		t.Errorf("missing program: %+v", r)
	}
	if r, _ := c.Start(ref); r == nil || r.Status.Code != 409 {
		t.Errorf("double start: %+v", r)
	}

	// Restart the agent: the program keeps running and is reattached.
	_ = a.Close()
	_, c2 := startAgent(t, dir)
	resp = must(c2.Get(ref))
	if p := resp.Programs[0]; p.Status != models.StateRunning || p.PID != pid {
		t.Fatalf("after agent restart: %+v, want running pid %d", p, pid)
	}
	must(c2.Input(ref, "again\n"))
	waitFor(t, "output after reattach", func() bool {
		r, _ := c2.Tail(ref, 0, 0)
		return r != nil && len(r.Lines) == 2 && r.Lines[1].Text == "got again"
	})

	must(c2.Delete(ref))
	waitFor(t, "stopped", func() bool { return !shim.Alive(pid) })

	mu.Lock()
	defer mu.Unlock()
	var states []string
	for _, ev := range events {
		states = append(states, ev.State)
	}
	if !strings.Contains(strings.Join(states, ","), models.StateRunning) {
		t.Errorf("events = %v", states)
	}
}

// A failed start returns its error and releases what it opened.
func TestNewFailureCleansUp(t *testing.T) {
	dir := t.TempDir()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()

	file := filepath.Join(dir, "agent.hcl")
	conf := fmt.Sprintf("banner = false\nserver \"hxe\" {\n  port    = -1\n  metrics = %q\n}\nservice \"programs\" {}\n", busy.Addr().String())
	if err := os.WriteFile(file, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.NewAgentConfig(config.AgentFileOpts(file))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second try fails the same way if the first leaked
		a, err := New(cfg)
		if err == nil || a != nil || !strings.Contains(err.Error(), "metrics listener") {
			t.Fatalf("New = %v, %v; want a metrics listener error", a, err)
		}
	}
}

// With credentials set, the server starts and only clients that log in
// can use it.
func TestAuth(t *testing.T) {
	for _, tc := range []struct {
		name, conf string
		opt        nats.Option
	}{
		{"user", `username = "admin"` + "\n" + `password = "secret"`, nats.UserInfo("admin", "secret")},
		{"token", `token = "s3cr3t"`, nats.Token("s3cr3t")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "agent.hcl")
			conf := "banner = false\nserver \"hxe\" {\n  port = -1\n  metrics = \"off\"\n" + tc.conf + "\n}\nservice \"programs\" {}\n"
			if err := os.WriteFile(file, []byte(conf), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.NewAgentConfig(config.AgentFileOpts(file))
			if err != nil {
				t.Fatal(err)
			}
			a, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()

			if nc, err := nats.Connect(a.URL()); err == nil {
				nc.Close()
				t.Fatal("connected without credentials")
			}
			nc, err := nats.Connect(a.URL(), tc.opt)
			if err != nil {
				t.Fatal(err)
			}
			defer nc.Close()
			if _, err := pclient.New(nc, 5*time.Second).List(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
