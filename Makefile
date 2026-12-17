.PHONY: fmt web-deps web-build test vet build run clean

fmt:
	find cmd internal -type f -name '*.go' -print0 | xargs -0 -r gofmt -w

web-deps:
	cd web && npm ci

web-build: web-deps
	cd web && npm run build

test: web-build
	go test -race ./...

vet:
	go vet ./...

build: web-build
	go build -o bin/luxury-panel ./cmd/server

run: web-build
	go run ./cmd/server

clean:
	rm -rf bin internal/webui/dist/assets
