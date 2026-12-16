.PHONY: web-build build build-darwin-arm64 build-linux-amd64 fmt lint test

GO_PKGS := ./cmd/... ./internal/... ./web

web-build:
	npm --prefix web run build

build:
	CGO_ENABLED=0 go build -o bin/skilldeck ./cmd/skilldeck

build-darwin-arm64:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o bin/skilldeck-darwin-arm64 ./cmd/skilldeck

build-linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/skilldeck-linux-amd64 ./cmd/skilldeck

fmt:
	GOTOOLCHAIN=go1.26.5 golangci-lint fmt

lint:
	GOTOOLCHAIN=go1.26.5 golangci-lint run $(GO_PKGS)

test:
	go test -race -count=1 $(GO_PKGS)
