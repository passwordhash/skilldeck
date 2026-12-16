.PHONY: web-build build build-darwin-arm64 build-linux-amd64 fmt lint test

web-build:
	npm --prefix web run build

build:
	CGO_ENABLED=0 go build -o bin/skilldeck ./cmd/skilldeck

build-darwin-arm64:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o bin/skilldeck-darwin-arm64 ./cmd/skilldeck

build-linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/skilldeck-linux-amd64 ./cmd/skilldeck

fmt:
	golangci-lint fmt

lint:
	golangci-lint run ./...

test:
	go test -race -count=1 ./...
