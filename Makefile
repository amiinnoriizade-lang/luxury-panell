.PHONY: fmt test build run

fmt:
	gofmt -w ./cmd ./internal

test:
	go test ./...

build:
	go build -o bin/luxury-panel ./cmd/server

run:
	go run ./cmd/server
