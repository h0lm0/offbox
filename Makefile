BINDIR := bin
GO ?= go
PREFIX ?= /usr/local
CONTAINER_ENGINE ?= $(shell command -v podman 2>/dev/null || command -v docker 2>/dev/null)
BUILDER_IMAGE ?= offbox-builder:local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/ncnlvp/offbox/internal/version.Version=$(VERSION) \
	-X github.com/ncnlvp/offbox/internal/version.Commit=$(COMMIT) \
	-X github.com/ncnlvp/offbox/internal/version.Date=$(DATE)

.PHONY: build test fmt vet clean completions docker-image golden-image install artex-mcps

build:
	CGO_ENABLED=0 $(GO) build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o $(BINDIR)/offbox ./cmd/offbox
	CGO_ENABLED=0 $(GO) build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o $(BINDIR)/offbox-net-helper ./cmd/offbox-net-helper

test:
	GOFLAGS=-buildvcs=false $(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	GOFLAGS=-buildvcs=false $(GO) vet ./...

completions: build
	mkdir -p completions
	./$(BINDIR)/offbox completion fish > completions/offbox.fish
	./$(BINDIR)/offbox completion bash > completions/offbox.bash
	./$(BINDIR)/offbox completion zsh > completions/_offbox

ARTEX_SRC ?= ../../swinowz/ARTEX
artex-mcps:
	./scripts/build-artex-mcps.sh "$(ARTEX_SRC)"

docker-image:
	$(CONTAINER_ENGINE) build -f docker/Dockerfile -t $(BUILDER_IMAGE) .

golden-image: docker-image
	OFFBOX_CONTAINER_ENGINE=$(CONTAINER_ENGINE) OFFBOX_BUILDER_IMAGE=$(BUILDER_IMAGE) ./offbox build --docker --force

install: build completions
	install -d $(DESTDIR)$(PREFIX)/bin $(DESTDIR)$(PREFIX)/share/offbox/bin
	install -m755 $(BINDIR)/offbox $(DESTDIR)$(PREFIX)/bin/offbox
	install -m755 $(BINDIR)/offbox-net-helper $(DESTDIR)$(PREFIX)/share/offbox/bin/offbox-net-helper
	cp -a cmd internal docker provision scripts systemd completions docs go.mod go.sum LICENSE CHANGELOG.md README.md AGENTS.md $(DESTDIR)$(PREFIX)/share/offbox/
	install -Dm644 completions/offbox.fish $(DESTDIR)$(PREFIX)/share/fish/vendor_completions.d/offbox.fish
	install -Dm644 completions/offbox.bash $(DESTDIR)$(PREFIX)/share/bash-completion/completions/offbox
	install -Dm644 completions/_offbox $(DESTDIR)$(PREFIX)/share/zsh/site-functions/_offbox

clean:
	rm -f $(BINDIR)/offbox $(BINDIR)/offbox-net-helper
