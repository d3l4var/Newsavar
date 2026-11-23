PROJECT := news-platform

.PHONY: fmt test build run check verify-incus

fmt:
	gofmt -w ./cmd ./internal ./tests

test:
	go test ./...

build:
	mkdir -p bin
	go build -o bin/$(PROJECT) ./cmd/server

run:
	go run ./cmd/server

check: fmt test build

verify-incus:
	./scripts/verify-incus.sh

e2e:
	NEWS_PLATFORM_TEST_DATABASE_URL="$${NEWS_PLATFORM_TEST_DATABASE_URL}" ./scripts/run-e2e.sh
