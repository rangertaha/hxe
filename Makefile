BINARY   := hxe
BDIR     := build
# The version must be SemVer: the NATS service registration rejects others.
VERSION  ?= $(shell git describe --tags --match 'v[0-9]*' --dirty 2>/dev/null | sed 's/^v//' | grep . || echo 0.2.0-dev)
COMMIT   := $(shell git rev-parse --short HEAD 2>/dev/null)
DATE     := $(shell date -u +%Y-%m-%d)
PKG      := github.com/rangertaha/hxe/internal
LDFLAGS  := -s -w -X $(PKG).VERSION=$(VERSION) -X $(PKG).COMMIT=$(COMMIT) -X $(PKG).COMPILED=$(DATE)
COVERMIN := 80

.PHONY: help build install test race cover lint vuln check docs clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-10s\033[0m %s\n", $$1, $$2}'

build: ## Build build/hxe
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BDIR)/$(BINARY) ./cmd/hxe

install: ## Install hxe to GOBIN
	CGO_ENABLED=0 go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/hxe

test: ## Run the tests
	go test ./...

race: ## Run the tests with the race detector
	go test -race ./...

# Coverage is counted across packages: the agent and TUI tests exercise
# the runner, shim and handlers too, and the shim processes they start
# record theirs. The profile repeats each block once per test binary, so
# the total counts a block as covered if any binary ran it.
cover: ## Run the tests with coverage and fail under COVERMIN percent
	@mkdir -p $(BDIR)
	go test -coverpkg=./internal/... -coverprofile=$(BDIR)/cover.out ./...
	@awk -v min=$(COVERMIN) 'NR > 1 { n[$$1] = $$2; if ($$3 > 0) hit[$$1] = 1 } \
		END { for (b in n) { t += n[b]; if (b in hit) c += n[b] }; p = 100 * c / t; \
		printf "coverage: %.1f%%\n", p; if (p < min) { print "coverage is under " min "%"; exit 1 } }' $(BDIR)/cover.out

lint: ## Run gofmt, go vet and golangci-lint
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...
	golangci-lint run ./...

vuln: ## Check dependencies for known vulnerabilities
	govulncheck ./...

check: lint race cover vuln ## Run everything CI runs

PYTHON ?= python3
SPHINXBUILD ?= sphinx-build

docs: ## Build the docs site to build/docs (pip install -r docs/requirements.txt)
	rm -rf $(BDIR)/docs
	$(SPHINXBUILD) -W --keep-going -q -b html docs $(BDIR)/docs

media: build ## Record the docs' screenshots and videos (pip install -r docs/media/requirements.txt)
	PATH="$(CURDIR)/$(BDIR):$$PATH" $(PYTHON) docs/media/record.py docs/media/tapes/*.tape

clean: ## Remove build output
	rm -rf $(BDIR) dist
