BINARY := gatewatch
INSTALL_DIR ?= $(HOME)/.local/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
REPO ?= FelipeSrutkoske/Havn

LDFLAGS := -s -w \
	-X gatewatch/internal/cli.Version=$(VERSION) \
	-X gatewatch/internal/cli.Commit=$(COMMIT) \
	-X gatewatch/internal/cli.Date=$(DATE) \
	-X gatewatch/internal/cli.Repo=$(REPO)

.PHONY: build install uninstall test vet clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/gatewatch

install: build
	mkdir -p $(INSTALL_DIR)
	install -m 0755 $(BINARY) $(INSTALL_DIR)/$(BINARY)
	@echo "Instalado em $(INSTALL_DIR)/$(BINARY)"

uninstall:
	rm -f $(INSTALL_DIR)/$(BINARY)

test:
	go test -race ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
