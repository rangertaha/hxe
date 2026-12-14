# 9. Running as a service

```mermaid
flowchart LR
  subgraph host["Linux host"]
    systemd["systemd: hxe.service"] --> server["hxe server<br/>user hxe"]
    server --> etc["/etc/hxe/agent.hcl"]
    server --> var["/var/lib/hxe<br/>agent.db, programs/"]
  end
  subgraph docker["container"]
    tini["tini"] --> server2["hxe server"] --> vol["volume /var/lib/hxe"]
  end
```

For anything beyond trying it out, run the server so it starts with the machine and restarts if
it fails. The packages set this up with systemd, and there is a container image.

## systemd, from the packages

The `.deb` and `.rpm` packages from the [releases page](https://github.com/rangertaha/hxe/releases)
install:

```
/usr/bin/hxe
/etc/hxe/agent.hcl              config, kept on upgrade if you changed it
/usr/lib/systemd/system/hxe.service
/var/lib/hxe/                   database and program data, owned by hxe, mode 0700
/usr/share/doc/hxe/examples/demo.hcl  the example programs
```

and an `hxe` system user. Enable and start it:

```bash
sudo systemctl enable --now hxe
systemctl status hxe
journalctl -u hxe -f
hxe program list
```

The service runs `hxe server --config /etc/hxe/agent.hcl` as the `hxe` user and restarts it if
it fails. Programs run as `hxe` too, unless a program sets `user` (which needs the server to run
as root).

The unit has `KillMode=process`: stopping or restarting the service stops only the server, and
programs keep running. Upgrading the package restarts the server, which reattaches to them.
Removing the package stops the programs as well.

To change a setting, edit `/etc/hxe/agent.hcl` and restart:

```bash
sudo systemctl restart hxe
```

## systemd, by hand

Installed another way, a unit like the packaged one works:

```ini
[Unit]
Description=hxe program supervisor
After=network.target

[Service]
User=hxe
Group=hxe
ExecStart=/usr/local/bin/hxe server --config /etc/hxe/agent.hcl
Restart=on-failure
StateDirectory=hxe
StateDirectoryMode=0700
KillMode=process

[Install]
WantedBy=multi-user.target
```

with `data = "/var/lib/hxe"` in `agent.hcl`.

## Docker

The image on Docker Hub runs the server as the `hxe` user under
[tini](https://github.com/krallin/tini), with its data in the `/var/lib/hxe` volume and ports
3143 (NATS) and 9143 (metrics).

```bash
docker run -d --name hxe -p 127.0.0.1:3143:3143 -p 127.0.0.1:9143:9143 \
  -v hxe:/var/lib/hxe rangertaha/hxe
docker exec hxe hxe program list
```

With Compose:

```yaml
services:
  hxe:
    image: rangertaha/hxe
    restart: unless-stopped
    ports:
      - "127.0.0.1:3143:3143"
      - "127.0.0.1:9143:9143"
    volumes:
      - hxe:/var/lib/hxe
      - ./agent.hcl:/etc/hxe/agent.hcl:ro
volumes:
  hxe:
```

Inside the container the server listens on all interfaces with no login, so publish the ports
on `127.0.0.1`, or mount an `agent.hcl` with a password or token (see [Security](security.md)).
Its config sets `stop_on_exit = true`, since a container's processes end with it anyway.

Programs run with the image's Alpine userland. To run programs that need more, build on it:

```dockerfile
FROM rangertaha/hxe
USER root
RUN apk add --no-cache python3
USER hxe
```

## Log files

Each program's output is appended to `programs/logs/<name>.log` in the data directory, and hxe
doesn't rotate these files. The shim opens the file in append mode, so `logrotate` with
`copytruncate` works without restarting anything:

```
/var/lib/hxe/programs/logs/*.log {
  weekly
  rotate 4
  compress
  missingok
  copytruncate
}
```

## Backups

`agent.db` holds the program definitions. Copy it while the server is stopped, or keep your
program HCL files in version control and load them again with `hxe program create`.
