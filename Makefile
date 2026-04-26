.PHONY: test test-cover html-cover deps

test:
	go test ./...

test-cover:
	go test -coverprofile=coverage.out ./... || true
	go tool cover -func=coverage.out || true

html-cover: test-cover
	go tool cover -html=coverage.out || true

deps:
	go mod tidy
	go mod download
