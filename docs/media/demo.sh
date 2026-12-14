#!/usr/bin/env bash
# Starts and stops throwaway hxe servers for the recordings.
#
#   demo.sh start [NAME] [PORT]   start a server named NAME (default demo)
#   demo.sh cluster               start three joined servers, n1 to n3
#   demo.sh stop                  stop every server and program it started
#
# DEMO_KEEP=1 keeps the state of an earlier run, and DEMO_STOP_ON_EXIT=false
# leaves programs running when their server stops.
#
# Everything lives in $HXE_DEMO (default ${TMPDIR:-/tmp}/hxe-demo). Clients
# find the first server through $HXE_DEMO/xdg/hxe/client.hcl; point
# XDG_CONFIG_HOME there.
set -euo pipefail

dir=${HXE_DEMO:-${TMPDIR:-/tmp}/hxe-demo}
hxe=${HXE:-hxe}

start() {
	local name=${1:-demo} port=${2:-13350} cluster=${3:-}
	local d=$dir/$name
	# Start from nothing: no programs, logs or state from an earlier run.
	[ -d "$d" ] && [ -z "${DEMO_KEEP:-}" ] && find "$d" -mindepth 1 -delete
	mkdir -p "$d" "$dir/xdg/hxe"
	cat >"$d/agent.hcl" <<-HCL
		banner = false
		server "hxe" {
		  node    = "$name"
		  host    = "127.0.0.1"
		  port    = $port
		  metrics = "127.0.0.1:$((port + 6000))"
		  $cluster
		}
		service "programs" {
		  metrics_interval = "1s"
		  stop_on_exit     = ${DEMO_STOP_ON_EXIT:-true}
		}
	HCL
	[ -f "$dir/xdg/hxe/client.hcl" ] || printf 'client "default" {\n  host = "127.0.0.1"\n  port = %s\n}\n' "$port" >"$dir/xdg/hxe/client.hcl"
	(cd "$d" && exec setsid "$hxe" server --config agent.hcl >server.log 2>&1 </dev/null) &
	echo $! >"$d/server.pid"
	for _ in $(seq 50); do
		"$hxe" program list --url "nats://127.0.0.1:$port" >/dev/null 2>&1 && return
		sleep 0.1
	done
	echo "server $name did not start; see $d/server.log" >&2
	exit 1
}

case ${1:-} in
start)
	shift
	start "$@"
	;;
cluster)
	routes='"nats://127.0.0.1:16251", "nats://127.0.0.1:16252", "nats://127.0.0.1:16253"'
	for i in 1 2 3; do
		start "n$i" "1335$i" "cluster {
		    port   = 1625$i
		    routes = [$routes]
		  }"
	done
	sleep 1
	;;
stop)
	for f in "$dir"/*/server.pid; do
		[ -f "$f" ] || continue
		pid=$(cat "$f")
		kill "$pid" 2>/dev/null || true
		for _ in $(seq 50); do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
		rm -f "$f"
	done
	# The next start writes it again, for its first server.
	rm -f "$dir/xdg/hxe/client.hcl"
	;;
*)
	sed -n '2,10p' "$0"
	exit 2
	;;
esac
