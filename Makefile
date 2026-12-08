BINARY  := modeswitch
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG     := github.com/ozkurtomer/modeswitch/internal/cli
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

.PHONY: build install test lint cross clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/modeswitch

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/modeswitch

test:
	go test -race -cover ./...

lint:
	gofmt -l . | (! grep .) && go vet ./...

cross:
	GOOS=darwin  GOARCH=arm64 go build -o /dev/null ./cmd/modeswitch
	GOOS=darwin  GOARCH=amd64 go build -o /dev/null ./cmd/modeswitch
	GOOS=linux   GOARCH=amd64 go build -o /dev/null ./cmd/modeswitch
	GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/modeswitch

clean:
	rm -rf bin dist
