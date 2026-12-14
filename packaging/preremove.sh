#!/bin/sh
set -e
# deb passes "remove" and rpm passes 0 when the package is removed rather
# than upgraded.
case "$1" in
remove | 0)
	if command -v systemctl >/dev/null 2>&1; then
		systemctl disable --now hxe.service || true
	fi
	;;
esac
