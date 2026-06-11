.PHONY: build test clean install

BINARY_NAME=backup
BUILD_DIR=bin

build:
	go build -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/backup

test:
	go test ./...

clean:
	rm -rf $(BUILD_DIR)

install:
	go install ./cmd/backup
