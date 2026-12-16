BINARY_NAME := wst-dokploy-mcp
CMD_PATH    := ./cmd/wst-dokploy-mcp
DIST_DIR    := dist
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS     := -s -w -X main.version=$(VERSION)

.PHONY: all build install test lint clean release

all: build

## build: Compile the binary for the current OS/architecture
build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY_NAME) $(CMD_PATH)

## install: Install the binary into $GOPATH/bin
install:
	go install -ldflags "$(LDFLAGS)" $(CMD_PATH)

## test: Run all unit tests with race detector
test:
	go test -v -race -cover ./...

## lint: Run go vet and formatting checks
lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (echo "Code is not formatted. Run 'gofmt -w .'" && exit 1)

## clean: Remove compiled binaries and dist artifacts
clean:
	rm -rf $(BINARY_NAME) $(BINARY_NAME).exe $(DIST_DIR) coverage.txt

## release: Cross-compile binaries for Linux, macOS, and Windows
release: clean
	@mkdir -p $(DIST_DIR)
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-linux-amd64 $(CMD_PATH)
	GOOS=linux   GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-linux-arm64 $(CMD_PATH)
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-darwin-amd64 $(CMD_PATH)
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-darwin-arm64 $(CMD_PATH)
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-windows-amd64.exe $(CMD_PATH)
