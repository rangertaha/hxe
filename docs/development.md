# Development

```mermaid
flowchart LR
  pr["pull request"] --> ci["CI: lint, tests on Go 1.26 and 1.27,<br/>govulncheck, cross builds, image"]
  tag["tag v*.*.*"] --> rel["release: goreleaser<br/>binaries, deb, rpm"]
  tag --> img["Docker Hub image"]
  tag --> docs["this site"]
```

Needs [Go](https://go.dev/doc/install) 1.26 or later. The linters and docs use
[golangci-lint](https://golangci-lint.run/), [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)
and [Sphinx](https://www.sphinx-doc.org/) (`pip install -r docs/requirements.txt`).

```bash
make build    # build/hxe
make test     # go test ./...
make race     # with the race detector
make cover    # coverage, fails under 80%
make lint     # gofmt, go vet, golangci-lint
make vuln     # govulncheck
make check    # everything CI runs
make docs     # this site, to build/docs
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
examples/                     program files and sample programs
```

## Tests

The agent, MCP and TUI tests start a real server on a random port and real shims, so they cover
the whole path from a request to a running process. Test binaries act as the shim when
`HXE_SHIM` is set (see `TestMain` in those packages).

## Releases

Pushing a `vX.Y.Z` tag runs GoReleaser: Linux and macOS archives, `.deb` and `.rpm` packages,
checksums, an SBOM for each archive and signed build provenance for every file, with the
matching `CHANGELOG.md` section as the release notes. The same tag pushes the Docker image to
Docker Hub and publishes the docs site to GitHub Pages.
