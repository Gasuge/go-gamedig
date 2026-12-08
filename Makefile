BINARY := gamedig
BIN_DIR := bin

.PHONY: all build test vet lint fmt install clean

all: vet test build

build:
	@mkdir -p $(BIN_DIR)
	go build -trimpath -o $(BIN_DIR)/$(BINARY) ./cmd/gamedig

test:
	go test -race -v -cover ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .

install:
	go install ./cmd/gamedig

clean:
	rm -rf $(BIN_DIR) coverage.out
