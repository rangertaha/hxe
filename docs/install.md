# Installation

```mermaid
flowchart LR
  rel["GitHub release"] --> tar["tar.gz binary"]
  rel --> pkg[".deb / .rpm<br/>systemd service"]
  hub["Docker Hub"] --> img["container image"]
  src["go install / make build"] --> bin["binary"]
```

hxe is a single static binary for Linux and macOS (amd64 and arm64). It doesn't need cgo or a
C compiler.

## Release binaries

Download an archive, or a `.deb` or `.rpm` package, from the
[releases page](https://github.com/rangertaha/hxe/releases). Each release has a `checksums.txt`.

```bash
sudo dpkg -i hxe_*_linux_amd64.deb
# or
sudo rpm -i hxe_*_linux_amd64.rpm

sudo systemctl enable --now hxe
```

The packages install the `hxe` systemd service; see [Running it as a service](server.md#running-it-as-a-service).

## Docker

The image runs the server, with its data in the `/var/lib/hxe` volume.

```bash
docker run -d --name hxe -p 127.0.0.1:3143:3143 -p 127.0.0.1:9143:9143 \
  -v hxe:/var/lib/hxe rangertaha/hxe
docker exec hxe hxe program list
```

It listens on all interfaces inside the container and has no login set, so publish the ports on
`127.0.0.1` as above, or mount your own `/etc/hxe/agent.hcl` with a password or token. Programs
run with the image's `/bin/sh` (Alpine). To run programs that need more, build on it:

```dockerfile
FROM rangertaha/hxe
USER root
RUN apk add --no-cache python3
USER hxe
```

Programs end when the container stops, so the image's config sets `stop_on_exit = true`.

## Checking a download

Every release has a `checksums.txt`, an SBOM for each archive, and signed build provenance for
each file, made by the release workflow.

```bash
sha256sum --ignore-missing -c checksums.txt
gh attestation verify hxe_0.2.0_linux_amd64.tar.gz -R rangertaha/hxe
```

## With Go

Needs [Go](https://go.dev/doc/install) 1.26 or later.

```bash
go install github.com/rangertaha/hxe/cmd/hxe@latest
```

## From source

```bash
git clone https://github.com/rangertaha/hxe.git
cd hxe
make build      # writes build/hxe
make install    # or install it to your GOBIN
```

Check it

```bash
hxe --version
```
