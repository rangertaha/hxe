# Contributing

Bug reports and pull requests are welcome.

## Development

You need Go 1.27 or later, plus [golangci-lint](https://golangci-lint.run/) and
[govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) for the lint and
vulnerability checks. See the [development docs](https://rangertaha.github.io/hxe/development.html)
for the layout of the code.

CI only runs for releases, so run the checks before opening a pull request:

```sh
make check
```

## Pull requests

Keep a pull request to one change, add a test for any bug it fixes, and add a
line under `## [Unreleased]` in `CHANGELOG.md` for anything a user would notice.
