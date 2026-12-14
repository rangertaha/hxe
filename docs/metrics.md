# 11. Monitoring

```mermaid
flowchart LR
  p["program"] -->|/proc| shim["shim<br/>samples CPU, memory"]
  shim -->|status push| server["hxe server"]
  server -->|"/metrics"| prom["Prometheus"]
  server -->|"hxe.&lt;node&gt;.program.&lt;id&gt;.metrics"| tui["hxe tui, NATS clients"]
```

## Prometheus

The server serves Prometheus metrics on `server.metrics` (`127.0.0.1:9143` in the default config;
`"off"` disables it).

```bash
curl http://127.0.0.1:9143/metrics
```

```yaml
scrape_configs:
  - job_name: hxe
    static_configs:
      - targets: ["127.0.0.1:9143"]
```

Every program metric has a `program` label with the program's name.

| Metric | Type | |
|--------|------|-|
| `hxe_program_up` | gauge | 1 if its process is running |
| `hxe_program_state{state}` | gauge | 1 for the current state |
| `hxe_program_starts_total` | counter | Times the process was spawned by its current shim |
| `hxe_program_restarts_total` | counter | Automatic restarts after a failure |
| `hxe_program_exit_code` | gauge | Exit code of the last run |
| `hxe_program_cpu_seconds_total` | counter | User and system CPU time |
| `hxe_program_resident_memory_bytes` | gauge | Resident memory |
| `hxe_program_uptime_seconds` | gauge | Seconds since the process started |
| `hxe_program_start_time_seconds` | gauge | Unix time the process started |
| `hxe_program_output_bytes_total{stream}` | counter | Bytes written to stdout and stderr |
| `hxe_program_input_bytes_total` | counter | Bytes sent to stdin |
| `hxe_program_spawn_duration_seconds` | gauge | Time from the start request to a running process, including preExec |
| `hxe_program_enabled` | gauge | 1 if enabled |
| `hxe_program_autostart` | gauge | 1 if it starts with the server |
| `hxe_request_duration_seconds{endpoint,code}` | histogram | Time to handle each request |

The Go runtime and process metrics of the server itself (`go_*`, `process_*`) are included too.

CPU and memory include the program's child processes. They are read from `/proc` and are only
available on Linux.

```
hxe_program_up{program="ticker"} 1
hxe_program_cpu_seconds_total{program="ticker"} 0.01
hxe_program_resident_memory_bytes{program="ticker"} 3.854336e+06
hxe_program_output_bytes_total{program="ticker",stream="stderr"} 111
hxe_program_output_bytes_total{program="ticker",stream="stdout"} 583
hxe_program_state{program="ticker",state="running"} 1
hxe_program_uptime_seconds{program="ticker"} 74.075
```

## Queries and alerts

Programs that aren't running, and how long since each started:

```
hxe_program_up == 0
time() - hxe_program_start_time_seconds
```

CPU use as a fraction of one core, and memory:

```
rate(hxe_program_cpu_seconds_total[5m])
hxe_program_resident_memory_bytes
```

Alert rules for a program that has failed, and one that keeps restarting:

```yaml
groups:
  - name: hxe
    rules:
      - alert: HxeProgramFailed
        expr: hxe_program_state{state="failed"} == 1
        for: 1m
        annotations:
          summary: "{{ $labels.program }} failed on {{ $labels.instance }}"
      - alert: HxeProgramRestarting
        expr: increase(hxe_program_restarts_total[15m]) > 3
        annotations:
          summary: "{{ $labels.program }} restarted {{ $value }} times in 15m"
```

## Streams

Running programs publish their metrics every `metrics_interval`. They are what `hxe tui` shows,
and any NATS client can subscribe to them. See [The NATS API](api.md#streams).
