#!/bin/sh
set -e
# deb passes "remove" and rpm passes 0 when the package is removed rather
# than upgraded. Programs keep running when the server stops
# (KillMode=process), so on removal stop everything in the service: shims
# stop their programs on SIGTERM.
case "$1" in
remove | 0)
	if command -v systemctl >/dev/null 2>&1; then
		systemctl kill --kill-whom=all --signal=SIGTERM hxe.service 2>/dev/null || true
		systemctl disable --now hxe.service || true
	fi
	;;
esac
