BINARY := porthavn
INSTALL_DIR ?= $(HOME)/.local/bin
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
REPO ?= FelipeSrutkoske/PortHavn

LDFLAGS := -s -w \
	-X github.com/FelipeSrutkoske/PortHavn/internal/cli.Version=$(VERSION) \
	-X github.com/FelipeSrutkoske/PortHavn/internal/cli.Commit=$(COMMIT) \
	-X github.com/FelipeSrutkoske/PortHavn/internal/cli.Date=$(DATE) \
	-X github.com/FelipeSrutkoske/PortHavn/internal/cli.Repo=$(REPO)

.PHONY: build install uninstall test vet clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/porthavn

uninstall:
	rm -f "$(INSTALL_DIR)/$(BINARY)"

test:
	go test -race ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)

install: ## Instalar a CLI no diretório do usuário
	@mkdir -p "$(INSTALL_DIR)"
	@set -eu; \
		echo "Compilando porthavn..."; \
		stage=$$(mktemp -d "$(INSTALL_DIR)/.porthavn-install.XXXXXX"); \
		trap 'rm -rf "$$stage"' EXIT; \
		go build -trimpath -ldflags "$(LDFLAGS)" -o "$$stage/porthavn" ./cmd/porthavn; \
		"$$stage/porthavn" --version; \
		mv -f "$$stage/porthavn" "$(INSTALL_DIR)/porthavn"; \
		echo "Instalado em $(INSTALL_DIR)/porthavn"
