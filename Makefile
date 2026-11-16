BINARY  := docklens
PREFIX  ?= /usr/local
# e.g. "1.0.0-2-g7a4fb99-dirty": last tag, commits since, commit, uncommitted changes
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.Version=$(VERSION) -X main.Commit=$(COMMIT) -X main.BuildDate=$(DATE)

.PHONY: build install run test vet fmt check clean

build: ## Build ./docklens
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/docklens

install: build ## Install to $(PREFIX)/bin so `docklens` runs this build (uses sudo if needed)
	@mkdir -p "$(PREFIX)/bin" 2>/dev/null || sudo mkdir -p "$(PREFIX)/bin"
	@if [ -w "$(PREFIX)/bin" ] && { [ ! -e "$(PREFIX)/bin/$(BINARY)" ] || [ -w "$(PREFIX)/bin/$(BINARY)" ]; }; then \
		install -m 755 $(BINARY) $(PREFIX)/bin/$(BINARY); \
	else \
		sudo install -m 755 $(BINARY) $(PREFIX)/bin/$(BINARY); \
	fi
	@echo "Installed $$($(PREFIX)/bin/$(BINARY) --version) to $(PREFIX)/bin/$(BINARY)"

run: ## Run from source
	go run ./cmd/docklens

test: ## Run unit tests
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check: vet test ## What CI runs (plus a gofmt check)
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

clean:
	rm -rf $(BINARY) dist/
