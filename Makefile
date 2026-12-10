BINARY ?= digo
MODULE := github.com/MPCodeWriter21/digo-tui
GO ?= go
ARGS ?=

VERSION ?= $(shell git describe --tags --always --dirty)
COMMIT ?= $(shell git rev-parse --short HEAD)
BUILD_DATE ?= $(shell git show -s --format=%cI HEAD)
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION) -X $(MODULE)/internal/version.Commit=$(COMMIT) -X $(MODULE)/internal/version.Date=$(BUILD_DATE)

.PHONY: all build test test-race fmt fmt-check vet lint run clean ci

all: build

build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/digo

test:
	$(GO) test -count=1 ./...

test-race:
	$(GO) test -race -count=1 ./...

fmt:
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }

vet:
	$(GO) vet ./...

lint:
	golangci-lint run

run:
	$(GO) run -ldflags "$(LDFLAGS)" ./cmd/digo $(ARGS)

clean:
	$(GO) clean
	rm -f $(BINARY) $(BINARY).exe

ci: fmt-check vet test build
