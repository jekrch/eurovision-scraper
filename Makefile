BINARY  := eurovision-scraper
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build test cover lint fmt data fixtures golden docker clean

all: lint test build

build: ## Build the binary into ./bin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/$(BINARY)

test: ## Run the test suite (offline; uses fixtures)
	go test -race ./...

cover: ## Run tests with a coverage report
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint: ## gofmt check and go vet
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run 'make fmt'" && exit 1)
	go vet ./...

fmt:
	gofmt -w .

data: build ## Scrape every contest into ./data (CSV), failing on data errors
	./bin/$(BINARY) scrape -out data -strict

fixtures: ## Rebuild parser fixtures from the article cache (run `make data` first)
	go run ./internal/tools/mkfixtures -cache-dir "$${CACHE_DIR:-$$HOME/.cache/eurovision-scraper}" -out internal/parser/testdata

golden: ## Accept changes to the parser golden summary
	go test ./internal/parser -run TestGolden -update

docker: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t $(BINARY):$(VERSION) .

clean:
	rm -rf bin coverage.out
