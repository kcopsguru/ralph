VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
GOARCH  := $(shell go env GOARCH)
BUILD   := CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)'

.PHONY: build test lint fmt clean

build:
	$(BUILD) -o bin/ralph ./cmd/ralph
	GOOS=linux GOARCH=$(GOARCH) $(BUILD) -o bin/ralph-linux-$(GOARCH) ./cmd/ralph

test:
	go vet ./...
	go test ./...

lint:
	golangci-lint run

fmt:
	goimports -w -local github.com/kcopsguru/ralph cmd internal

clean:
	rm -rf bin
