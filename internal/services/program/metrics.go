package program

import (
	"encoding/json"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

var allStates = []string{
	models.StateStarting, models.StateRunning, models.StateStopped,
	models.StateExited, models.StateFailed,
}

func desc(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("hxe_program_"+name, help, append([]string{"program"}, labels...), nil)
}

var (
	descUp         = desc("up", "1 if the program's process is running.")
	descState      = desc("state", "The program's current state (1 for the current one).", "state")
	descStarts     = desc("starts_total", "Times the process was spawned by the current shim.")
	descRestarts   = desc("restarts_total", "Automatic restarts after a failure.")
	descExitCode   = desc("exit_code", "Exit code of the last run.")
	descCPU        = desc("cpu_seconds_total", "User and system CPU time of the running process.")
	descRSS        = desc("resident_memory_bytes", "Resident memory of the running process.")
	descUptime     = desc("uptime_seconds", "Seconds since the running process started.")
	descStartTime  = desc("start_time_seconds", "Unix time the running process started.")
	descOutput     = desc("output_bytes_total", "Bytes written by the program.", "stream")
	descInput      = desc("input_bytes_total", "Bytes sent to the program's stdin.")
	descSpawnTime  = desc("spawn_duration_seconds", "Time from start request to running process, including preExec.")
	descEnabled    = desc("enabled", "1 if the program is enabled.")
	descAutostart  = desc("autostart", "1 if the program starts with the server.")
	requestLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "hxe_request_duration_seconds",
		Help:    "Time to handle program.* requests.",
		Buckets: []float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
	}, []string{"endpoint", "code"})
)

// collector samples every program's process on each Prometheus scrape.
type collector struct{ s *Service }

func (c collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{descUp, descState, descStarts, descRestarts, descExitCode,
		descCPU, descRSS, descUptime, descStartTime, descOutput, descInput, descSpawnTime,
		descEnabled, descAutostart} {
		ch <- d
	}
}

func (c collector) Collect(ch chan<- prometheus.Metric) {
	progs, status := c.s.store.List(nil)
	if !status.OK() {
		return
	}
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	counter := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v, labels...)
	}
	b := func(v bool) float64 {
		if v {
			return 1
		}
		return 0
	}

	for _, p := range progs {
		c.s.runner.Fill(p)
		m, name := p.Metrics, p.Name

		gauge(descUp, b(p.PID != 0), name)
		for _, st := range allStates {
			gauge(descState, b(p.Status == st), name, st)
		}
		gauge(descEnabled, b(p.Enabled), name)
		gauge(descAutostart, b(p.Autostart), name)
		gauge(descExitCode, float64(p.ExitCode), name)
		counter(descRestarts, float64(p.Restarts), name)
		if m == nil {
			continue
		}
		counter(descStarts, float64(m.Starts), name)
		counter(descOutput, float64(m.StdoutBytes), name, models.Stdout)
		counter(descOutput, float64(m.StderrBytes), name, models.Stderr)
		counter(descInput, float64(m.StdinBytes), name)
		gauge(descSpawnTime, m.StartMs/1000, name)
		if p.PID != 0 {
			counter(descCPU, float64(m.CPUTimeMs)/1000, name)
			gauge(descRSS, float64(m.RSSBytes), name)
			gauge(descUptime, float64(m.UptimeMs)/1000, name)
			gauge(descStartTime, float64(m.StartedAt)/1000, name)
		}
	}
}

// streamMetrics publishes each running program's metrics on its metrics
// subject every interval until stop is closed.
func (s *Service) streamMetrics(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		progs, status := s.store.List(nil)
		if !status.OK() {
			continue
		}
		for _, p := range progs {
			if !s.runner.Running(p.ID) {
				continue
			}
			s.runner.Fill(p)
			if data, err := json.Marshal(p); err == nil {
				_ = s.deps.Conn.Publish(models.MetricsSubject(s.deps.Node, models.IDString(p.ID)), data)
			}
		}
	}
}
