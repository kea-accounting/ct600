.PHONY: test test-cover cover-html

test:
	go test -v ./...

test-cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

cover-html: test-cover
	go tool cover -html=coverage.out
