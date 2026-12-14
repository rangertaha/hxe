#!/bin/sh
set -e
if ! getent passwd hxe >/dev/null; then
	useradd --system --user-group --home-dir /var/lib/hxe --shell /usr/sbin/nologin hxe
fi
