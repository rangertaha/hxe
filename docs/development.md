# 17. Development

```mermaid
flowchart LR
  tag["tag v*.*.*"] --> ci["CI: lint, tests,<br/>govulncheck, cross builds, image"]
  ci --> rel["release: goreleaser<br/>binaries, deb, rpm"]
  ci --> img["Docker Hub image"]
  ci --> docs["this site"]
```

CI only runs when it is started by hand, so run `make check` before pushing. Start it with `gh workflow run ci.yml --ref <branch>`.

Needs [Go](https://go.dev/doc/install) 1.27 or later. The linters and docs use
[golangci-lint](https://golangci-lint.run/), [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)
and [Sphinx](https://www.sphinx-doc.org/) (`pip install -r docs/requirements.txt`).

```bash
make build    # build/hxe
make test     # go test ./...
make race     # with the race detector
make cover    # coverage, fails under 80%
make e2e      # end to end tests with the real binary, and the coverage of all the tests
make lint     # gofmt, go vet, golangci-lint
make vuln     # govulncheck
make check    # lint, race tests, coverage and govulncheck
make docs     # this site, to build/docs
make media    # the screenshots and videos in these docs
```

## Layout

```
cmd/hxe/                      CLI commands
internal/agent/               the server: NATS, database, services, /metrics
internal/config/              agent.hcl, client.hcl and program files
internal/services/program/    the programs service: requests, events, metrics
  models/                     Program, requests and the database store
  runner/                     starts shims and follows them
  client/                     typed NATS client used by the CLI, TUI and MCP server
internal/shim/                the per-program supervisor
internal/tui/                 hxe tui
internal/mcpserver/           hxe mcp
e2e/                          end to end tests of the hxe binary
examples/                     program files and sample programs
```

## Tests

The agent, MCP and TUI tests start a real server on a random port and real shims, so they cover
the whole path from a request to a running process. Test binaries act as the shim when
`HXE_SHIM` is set (see `TestMain` in those packages).

The tests in `e2e/` build `hxe` and run its commands against real servers: every `hxe program`
command, `nodes`, `mcp` and `tui`, a cluster of two nodes, logins, and servers that are stopped or
killed while programs run. They only run with `make e2e`, not in CI.

## Screenshots and videos

The screenshots and videos in these docs are recorded from real sessions by
`docs/media/record.py`. Each file in `docs/media/tapes/` is a script: it starts throwaway servers
with `docs/media/demo.sh`, runs commands in a pseudo-terminal, types and presses keys, and saves
PNG screenshots, MP4 videos and GIFs. The terminal is emulated with
[pyte](https://github.com/selectel/pyte) and drawn with [Pillow](https://python-pillow.org/), so
it needs no display, only `ffmpeg` and a monospace font.

```bash
pip install -r docs/media/requirements.txt
make media                                         # every tape
python3 docs/media/record.py docs/media/tapes/tui.tape   # one
```

| Command | Does |
|---------|------|
| `set cols 124`, `set rows 34`, `set title "..."` | terminal size and window title |
| `env NAME=value` | environment for everything after it |
| `sh command` | runs a setup command outside the recording |
| `cleanup command` | runs at the end, even if the tape fails |
| `cd dir` | working directory for `spawn` |
| `spawn command` | starts the recorded terminal |
| `type "text"`, `enter`, `key name [count]` | types and presses keys (`ctrl+c`, `esc`, `up`, ...) |
| `sleep seconds`, `wait regex [timeout]` | waits a while, or until the screen shows something |
| `hide`, `show` | pauses and resumes the recording |
| `snapshot path.png` | saves the screen |
| `output path.mp4`, `gif path.gif start end` | the video, and a GIF clip of it |

## Releases

Push a `vX.Y.Z` tag, then run `gh workflow run release.yml --ref vX.Y.Z`. It runs CI and then GoReleaser: Linux and macOS archives, `.deb` and `.rpm` packages,
checksums, an SBOM for each archive and signed build provenance for every file, with the
matching `CHANGELOG.md` section as the release notes. The same run pushes the Docker image to
Docker Hub and publishes the docs site to GitHub Pages.
