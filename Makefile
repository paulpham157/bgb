.PHONY: build test install clean

PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/grokbuildpack ./cmd/grokbuildpack

test:
	go test ./...

install: build
	mkdir -p "$(BINDIR)"
	install -m 755 bin/grokbuildpack "$(BINDIR)/grokbuildpack"

clean:
	rm -rf bin
