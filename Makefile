.PHONY: test test-cover html-cover deps docs docs-install frontend-build run build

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

docs-install:
	go install github.com/swaggo/swag/cmd/swag@latest

docs: docs-install
	swag init -g cmd/server/main.go -o docs --parseDependency --parseInternal

sandbox-test:
	go run ./cmd/test_sandbox

frontend-build:
	cd frontend && pnpm install && pnpm build

run:
	go run ./cmd/server

build: frontend-build
	go build -o bin/server ./cmd/server
