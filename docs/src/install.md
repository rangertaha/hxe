# Installation

hxe is a single static binary for Linux and macOS (amd64 and arm64). It doesn't need cgo or a
C compiler.

## Release binaries

Download an archive, or a `.deb` or `.rpm` package, from the
[releases page](https://github.com/rangertaha/hxe/releases). Each release has a `checksums.txt`.

```bash
sudo dpkg -i hxe_*_linux_amd64.deb
# or
sudo rpm -i hxe_*_linux_amd64.rpm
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
