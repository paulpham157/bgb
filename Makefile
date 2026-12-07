.PHONY: build test install clean

PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
BIN := bgb

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/$(BIN) ./cmd/bgb

test:
	go test ./...

install: build
	mkdir -p "$(BINDIR)"
	install -m 755 bin/$(BIN) "$(BINDIR)/$(BIN)"
	rm -f "$(BINDIR)/grokbuildpack"

clean:
	rm -rf bin
