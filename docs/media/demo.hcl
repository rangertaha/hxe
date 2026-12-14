# Programs for the docs' screenshots and videos (docs/media/README.md).

program "api" {
  description = "A small HTTP server"
  exec        = "python3 -u -m http.server 18080 --bind 127.0.0.1"
  autostart   = true
  enabled     = true
}

program "loadgen" {
  description = "Sends requests to api"
  exec        = "while true; do for p in / /health /users /orders; do curl -s -o /dev/null 127.0.0.1:18080$p; sleep 0.4; done; done"
  autostart   = true
  enabled     = true
}

program "worker" {
  description = "Processes jobs, some slow, some failing"
  exec        = <<-PY
    python3 -u -c '
    import random, time, sys
    n = 0
    while True:
        n += 1
        size = random.choice([2e5, 5e5, 1e6, 3e6])
        t = time.time()
        sum(i * i for i in range(int(size)))
        if random.random() < 0.12:
            print(f"job {n}: upstream timeout, will retry", file=sys.stderr)
        else:
            print(f"job {n}: done in {time.time() - t:.2f}s")
        time.sleep(random.uniform(0.3, 1.2))
    '
  PY
  autostart = true
  enabled   = true
}

program "ticker" {
  description = "Prints a counter, and a warning to stderr every 5th tick"
  exec        = "i=0; while true; do i=$((i+1)); echo tick $i; [ $((i % 5)) -eq 0 ] && echo warn $i >&2; sleep 1; done"
  autostart   = true
  enabled     = true
}

program "echo" {
  description = "Answers lines sent to its stdin"
  exec        = "while read -r line; do echo \"you said: $line\"; done"
  autostart   = true
  enabled     = true
}

program "flaky" {
  description = "Fails after 3 seconds; restarted up to 3 times"
  exec        = "echo starting; sleep 3; echo failing >&2; exit 1"
  enabled     = true
  retries     = 3
}

program "backup" {
  description = "Runs when started by hand"
  exec        = "echo backing up; sleep 2; echo done"
  enabled     = true
}
