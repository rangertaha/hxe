#!/bin/sh
set -e
if command -v systemctl >/dev/null 2>&1; then
	systemctl daemon-reload || true
	# On upgrade, restart a running server so it runs the new binary. Its
	# programs keep running and it reattaches to them.
	systemctl try-restart hxe.service || true
fi
