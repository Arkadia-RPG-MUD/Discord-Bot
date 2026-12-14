OUTPUT ?= arkadiabot
.PHONY: build test
build:
	CGO_ENABLED=0 go build -trimpath -o "$(OUTPUT)" ./cmd/arkadiabot
test:
	go test -race ./...
