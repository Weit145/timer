PREFIX ?= $(HOME)/.local
XDG_DATA_HOME ?= $(HOME)/.local/share

.PHONY: build test test-gui check run install uninstall

build:
	go build -ldflags="-s -w" -o dist/shutdown-timer ./cmd

test:
	go test ./...

test-gui:
	sh scripts/test-gui.sh

check:
	go vet ./...
	git diff --check

run:
	go run ./cmd

install: build
	install -Dm755 dist/shutdown-timer "$(PREFIX)/bin/shutdown-timer"
	install -Dm644 dist/shutdown-timer.desktop "$(XDG_DATA_HOME)/applications/io.github.Weit145.ShutdownTimer.desktop"

uninstall:
	rm -f "$(PREFIX)/bin/shutdown-timer"
	rm -f "$(XDG_DATA_HOME)/applications/io.github.Weit145.ShutdownTimer.desktop"
